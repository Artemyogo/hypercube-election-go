// Leader election in a labeled hypercube (Flocchini and Mans, Section 3).
//
//	go run . -example                       the Q3 example, every message logged
//	go run . -dim 4 -seed 3                 random identities, random order
//	go run . -dim 3 -delay 300ms            slow enough to follow
//	go run . -ids 12,7,3,15,4,13,11,6 -init all -schedule schedules/q3-waiting.txt
//	go run . -table 14 -trials 50           message counts for N = 2 .. 16384
package main

import (
	"flag"
	"fmt"
	"math/bits"
	"math/rand"
	"os"
	"strconv"
	"strings"
)

func main() {
	dim := flag.Int("dim", 3, "dimension n of the hypercube")
	idList := flag.String("ids", "", "")
	seed := flag.Int64("seed", 1, "random seed for identities, initiators and the order of execution")
	initKind := flag.String("init", "random", "who starts spontaneously: all, one or random")
	orderKind := flag.String("order", "random", "order of execution: random or fifo")
	schedule := flag.String("schedule", "", "file with node identities: run the nodes in this order first")
	flag.DurationVar(&Delay, "delay", 0, "pause after every activation, e.g. 300ms")
	quiet := flag.Bool("quiet", false, "print only the summary")
	example := flag.Bool("example", false, "run the Q3 example from the slides")
	table := flag.Int("table", 0, "run experiments for dimensions 1..table")
	trials := flag.Int("trials", 50, "runs per dimension for -table")
	flag.Parse()

	if *example {
		*idList, *initKind, *orderKind = "12,7,3,15,4,13,11,6", "all", "fifo"
	}
	var err error
	if *table > 0 {
		err = runTable(*table, *trials, *seed, *initKind, *orderKind)
	} else {
		err = runOnce(*dim, *idList, *seed, *initKind, *orderKind, *schedule, *quiet)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// setup generates the network description: identities, initiators, order.
func setup(dim int, idList string, seed int64, initKind, orderKind, schedule string) (int, []int, []int, Order, error) {
	rng := rand.New(rand.NewSource(seed))

	var ids []int
	if idList != "" {
		for _, f := range strings.Split(idList, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil {
				return 0, nil, nil, nil, fmt.Errorf("-ids: %v", err)
			}
			ids = append(ids, id)
		}
		if bits.OnesCount(uint(len(ids))) != 1 {
			return 0, nil, nil, nil, fmt.Errorf("-ids: %d identities, need a power of two", len(ids))
		}
		dim = bits.TrailingZeros(uint(len(ids)))
	} else {
		if dim < 0 || dim > 20 {
			return 0, nil, nil, nil, fmt.Errorf("-dim %d out of range 0..20", dim)
		}
		ids = rng.Perm(1 << dim)
		for a := range ids {
			ids[a]++
		}
	}
	seen := map[int]bool{}
	for _, id := range ids {
		if seen[id] {
			return 0, nil, nil, nil, fmt.Errorf("identity %d occurs twice", id)
		}
		seen[id] = true
	}

	size := 1 << dim
	var initiators []int
	switch initKind {
	case "all":
		for a := 0; a < size; a++ {
			initiators = append(initiators, a)
		}
	case "one":
		initiators = []int{rng.Intn(size)}
	case "random":
		initiators = []int{rng.Intn(size)}
		for a := 0; a < size; a++ {
			if a != initiators[0] && rng.Intn(2) == 0 {
				initiators = append(initiators, a)
			}
		}
	default:
		return 0, nil, nil, nil, fmt.Errorf("-init %q: want all, one or random", initKind)
	}

	var order Order
	switch orderKind {
	case "random":
		order = &randomOrder{rng}
	case "fifo":
		order = &fifoOrder{}
	default:
		return 0, nil, nil, nil, fmt.Errorf("-order %q: want random or fifo", orderKind)
	}
	if schedule != "" {
		listed, err := readSchedule(schedule)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		order = &fileOrder{ids: listed, fallback: &randomOrder{rng}}
	}
	return dim, ids, initiators, order, nil
}

// readSchedule reads node identities from a file: numbers separated by
// spaces or newlines; everything after '#' on a line is a comment.
func readSchedule(name string) ([]int, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var listed []int
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		for _, f := range strings.Fields(line) {
			id, err := strconv.Atoi(f)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not a node identity", name, f)
			}
			listed = append(listed, id)
		}
	}
	return listed, nil
}

func runOnce(dim int, idList string, seed int64, initKind, orderKind, schedule string, quiet bool) error {
	dim, ids, initiators, order, err := setup(dim, idList, seed, initKind, orderKind, schedule)
	if err != nil {
		return err
	}
	net := NewNetwork(dim, ids)
	if !quiet {
		net.Log = os.Stdout
		fmt.Printf("hypercube Q%d, identities by address: %v\n", dim, ids)
		fmt.Printf("%d node(s) start spontaneously\n\n", len(initiators))
	}
	net.Run(initiators, order)
	net.Close()
	states, st := net.States(), net.Stats

	leader := 0
	for a, s := range states {
		if s.Role == Leader {
			leader = ids[a]
		}
	}
	fmt.Printf("\nsummary: Q%d, N = %d nodes\n", dim, 1<<dim)
	fmt.Printf("leader: %d\n", leader)
	fmt.Printf("messages sent: %d (%d ATTACK + %d LEADER), bound of Theorem 3.1: %d\n",
		st.Messages(), st.Attacks, st.Leaders, Bound(dim))
	fmt.Printf("node activations: %d\n", st.Activations)
	if dim > 0 {
		fmt.Println("\n step  attacks  links crossed: mean   max   bound F(step)")
		for lev := 0; lev < dim; lev++ {
			mean := float64(st.HopSum[lev]) / float64(max(st.Started[lev], 1))
			fmt.Printf(" %4d  %7d  %19.2f  %4d  %14d\n", lev+1, st.Started[lev], mean, st.HopMax[lev], F(lev+1))
		}
	}
	return Check(dim, ids, states, st)
}

// runTable repeats random elections for every dimension up to maxDim.
func runTable(maxDim, trials int, seed int64, initKind, orderKind string) error {
	fmt.Printf("order: %s, initiators: %s, %d runs per dimension\n\n", orderKind, initKind, trials)
	fmt.Println("  n        N    bound      min     mean      max  mean/N  max/bound")
	for d := 1; d <= maxDim; d++ {
		lo, hi, sum := 0, 0, 0
		for t := 0; t < trials; t++ {
			dim, ids, initiators, order, err := setup(d, "", seed+int64(1000*d+t), initKind, orderKind, "")
			if err != nil {
				return err
			}
			net := NewNetwork(dim, ids)
			net.Run(initiators, order)
			net.Close()
			if err := Check(dim, ids, net.States(), net.Stats); err != nil {
				return fmt.Errorf("dimension %d, run %d: %w", d, t, err)
			}
			m := net.Stats.Messages()
			if t == 0 || m < lo {
				lo = m
			}
			hi = max(hi, m)
			sum += m
		}
		mean := float64(sum) / float64(trials)
		fmt.Printf("%3d %8d %8d %8d %8.1f %8d %7.3f %10.3f\n",
			d, 1<<d, Bound(d), lo, mean, hi, mean/float64(int(1)<<d), float64(hi)/float64(Bound(d)))
	}
	return nil
}

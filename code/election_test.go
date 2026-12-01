package main

import (
	"bytes"
	"math/rand"
	"testing"
)

// The example of the slides: Q3, identities by address, leader 15.
var slideIDs = []int{12, 7, 3, 15, 4, 13, 11, 6}

func all(size int) []int {
	a := make([]int, size)
	for i := range a {
		a[i] = i
	}
	return a
}

// elect runs one election and checks the outcome.
func elect(t *testing.T, dim int, ids, initiators []int, order Order) ([]State, Stats) {
	t.Helper()
	net := NewNetwork(dim, ids)
	net.Run(initiators, order)
	net.Close()
	states, st := net.States(), net.Stats
	if err := Check(dim, ids, states, st); err != nil {
		t.Fatalf("dim %d, ids %v: %v", dim, ids, err)
	}
	return states, st
}

func TestPathHelpers(t *testing.T) {
	var p uint64
	for _, l := range []int{1, 2, 3, 1, 4, 2} { // the walk <1,2,3,1,4,2> compresses to <3,4>
		p ^= bit(l)
	}
	if path(p) != "<3,4>" || first(p) != 3 {
		t.Fatalf("got %s with first label %d, want <3,4> and 3", path(p), first(p))
	}
}

// Theorem 3.1 as a sum: attacks of step i times F(i), plus N-1 LEADER messages.
func TestBoundMatchesStepAnalysis(t *testing.T) {
	for dim := 1; dim <= 20; dim++ {
		sum := 1<<dim - 1
		for i := 1; i <= dim; i++ {
			sum += (1 << dim >> (i - 1)) * F(i)
		}
		if sum != Bound(dim) {
			t.Errorf("dim %d: step analysis gives %d, closed form %d", dim, sum, Bound(dim))
		}
	}
}

// With FIFO delivery the slide example needs exactly the 31 messages of
// Theorem 3.1, the attack of step 3 crosses 4 links, and Second 11 stores
// the path <1,2> to 13.
func TestSlideExample(t *testing.T) {
	states, st := elect(t, 3, slideIDs, all(8), &fifoOrder{})
	if st.Messages() != 31 || st.HopMax[2] != 4 {
		t.Fatalf("%d messages, longest attack of step 3 crossed %d links; want 31 and 4", st.Messages(), st.HopMax[2])
	}
	if s := states[6]; s.Role != Second || s.Level != 1 || path(s.NextDuellist) != "<1,2>" {
		t.Fatalf("node 11: %v with path %s; want Second(1) with path <1,2>", s, path(s.NextDuellist))
	}
	for seed := int64(0); seed < 100; seed++ {
		elect(t, 3, slideIDs, all(8), &randomOrder{rand.New(rand.NewSource(seed))})
	}
}

// Every arrangement of identities on 1, 2, 4 and 8 nodes. The worst case
// must be exactly the bound of Theorem 3.1.
func TestAllSmallCubes(t *testing.T) {
	for dim := 0; dim <= 3; dim++ {
		size, worst := 1<<dim, 0
		permute(all(size), func(perm []int) {
			ids := make([]int, size)
			for a, x := range perm {
				ids[a] = x + 1
			}
			_, st := elect(t, dim, ids, all(size), &fifoOrder{})
			worst = max(worst, st.Messages())
			elect(t, dim, ids, all(size), &randomOrder{rand.New(rand.NewSource(int64(ids[0])))})
		})
		if worst != Bound(dim) {
			t.Errorf("dim %d: worst case %d messages, bound %d", dim, worst, Bound(dim))
		}
	}
}

func permute(a []int, visit func([]int)) {
	var rec func(k int)
	rec = func(k int) {
		if k == len(a) {
			visit(a)
			return
		}
		for i := k; i < len(a); i++ {
			a[k], a[i] = a[i], a[k]
			rec(k + 1)
			a[k], a[i] = a[i], a[k]
		}
	}
	rec(0)
}

// Random identities, initiator sets and orders of execution.
func TestRandomElections(t *testing.T) {
	for dim := 0; dim <= 10; dim++ {
		for _, initKind := range []string{"all", "one", "random"} {
			for _, orderKind := range []string{"random", "fifo"} {
				runs := 30
				if dim > 7 {
					runs = 5
				}
				for seed := int64(0); seed < int64(runs); seed++ {
					d, ids, initiators, order, err := setup(dim, "", seed, initKind, orderKind, "")
					if err != nil {
						t.Fatal(err)
					}
					elect(t, d, ids, initiators, order)
				}
			}
		}
	}
}

// A schedule taken from a list: the listed nodes run first, in that order.
func TestListedOrder(t *testing.T) {
	order := &fileOrder{
		ids:      []int{15, 3, 15, 99, 12, 7, 12, 7, 15},
		fallback: &randomOrder{rand.New(rand.NewSource(1))},
	}
	elect(t, 3, slideIDs, all(8), order)
}

// The same seed must give the same run, message for message.
func TestDeterministic(t *testing.T) {
	var logs [2]bytes.Buffer
	for i := range logs {
		dim, ids, initiators, order, _ := setup(6, "", 42, "random", "random", "")
		net := NewNetwork(dim, ids)
		net.Log = &logs[i]
		net.Run(initiators, order)
		net.Close()
	}
	if logs[0].Len() == 0 || !bytes.Equal(logs[0].Bytes(), logs[1].Bytes()) {
		t.Fatal("two runs with the same seed produced different logs")
	}
}

package main

import (
	"fmt"
	"io"
	"math/rand"
	"sync"
	"time"
)

// The network: one goroutine per node, one unbuffered channel per directed
// link, and a scheduler that decides which node runs next.
//
// An asynchronous link may hold any number of messages, but an unbuffered
// channel holds none. So every node keeps an outbox per link: a message that
// has been sent waits there, in order, until the scheduler lets it cross the
// channel. The outbox plays the role of "the message is in transit".

// Delay is the pause after every activation of a node. Set it (flag -delay)
// to follow a run in real time.
var Delay time.Duration

// ---------- a node ----------

type cmdKind uint8

const (
	cmdWake     cmdKind = iota // start spontaneously
	cmdReceive                 // read one message from the given link and handle it
	cmdTransmit                // let the oldest message of an outbox cross its link
)

type command struct {
	kind cmdKind
	link int
}

// Sent is a message a node put on one of its links.
type Sent struct {
	Link int
	Msg  Message
}

// report is what a node tells the scheduler after each activation.
type report struct {
	addr     int
	sent     []Sent
	notes    []string
	newState string // set when the role or level changed
}

// Node is one processor: a goroutine, its links and its private state.
// The algorithm (election.go) uses only the exported methods below.
type Node struct {
	id     int
	in     []chan Message // in[l]: receiving end of link l (labels 1..n)
	out    []chan Message // out[l]: sending end of link l
	outbox [][]Message    // outbox[l]: sent on link l, not yet across
	state  State

	addr  int // position in the hypercube; never shown to the algorithm
	ctrl  chan command
	done  chan<- report
	link  int      // the link to read from in this activation
	sent  []Sent   // messages sent in this activation
	notes []string // remarks for the log made in this activation
}

// ID returns the node's own identity.
func (v *Node) ID() int { return v.id }

// Links returns the number of links; they are labelled 1..Links().
func (v *Node) Links() int { return len(v.out) - 1 }

// LoadState returns the node's private state.
func (v *Node) LoadState() State { return v.state }

// SaveState stores the node's private state.
func (v *Node) SaveState(s State) { v.state = s }

// Receive reads the next message and returns it with the label of the link
// it arrived on.
func (v *Node) Receive() (link int, m Message) {
	return v.link, <-v.in[v.link]
}

// Send puts a message on the link with the given label.
func (v *Node) Send(link int, m Message) {
	v.outbox[link] = append(v.outbox[link], m)
	v.sent = append(v.sent, Sent{link, m})
}

// Note adds a remark to the log, e.g. that a message was put aside.
func (v *Node) Note(format string, args ...any) {
	v.notes = append(v.notes, fmt.Sprintf(format, args...))
}

// run is the goroutine of one node.
func (v *Node) run(wg *sync.WaitGroup) {
	defer wg.Done()
	for c := range v.ctrl {
		role, level := v.state.Role, v.state.Level
		switch c.kind {
		case cmdWake:
			wakeUp(v)
		case cmdReceive:
			v.link = c.link
			handleMessage(v)
		case cmdTransmit:
			m := v.outbox[c.link][0]
			v.outbox[c.link] = v.outbox[c.link][1:]
			v.out[c.link] <- m // blocks until the neighbour reads it
		}
		r := report{addr: v.addr, sent: v.sent, notes: v.notes}
		if v.state.Role != role || v.state.Level != level {
			r.newState = v.state.String()
		}
		v.sent, v.notes = nil, nil
		v.done <- r
	}
}

// ---------- the network ----------

// Stats is what a run measured.
type Stats struct {
	Attacks     int // ATTACK messages sent (one per link crossed)
	Leaders     int // LEADER messages sent
	Activations int // times a node was run

	// Per level k (attacks of level k belong to step k+1):
	Started []int // attacks started
	HopSum  []int // links crossed by all of them together
	HopMax  []int // links crossed by the longest one
}

// Messages is the complexity measure of the paper: all messages sent.
func (s Stats) Messages() int { return s.Attacks + s.Leaders }

// Network is an n-dimensional hypercube of running nodes.
type Network struct {
	dim   int
	nodes []*Node
	done  chan report
	wg    sync.WaitGroup

	// pending[a] lists the links that hold an undelivered message for the
	// node at address a, oldest first. Link 0 stands for a spontaneous start.
	pending [][]int
	enabled []int // addresses with something pending
	pos     []int // position of an address in enabled, or -1

	hops  map[[2]int]int // (attacker, level) -> links crossed so far
	Stats Stats
	Log   io.Writer // if set, every message and state change is printed
}

// NewNetwork builds the hypercube with 2^dim nodes and starts their
// goroutines. ids[a] is the identity of the node at address a. The node at
// address a is joined by link l to the node at address a XOR 2^(l-1).
func NewNetwork(dim int, ids []int) *Network {
	size := 1 << dim
	n := &Network{
		dim:     dim,
		nodes:   make([]*Node, size),
		done:    make(chan report),
		pending: make([][]int, size),
		pos:     make([]int, size),
		hops:    make(map[[2]int]int),
		Stats: Stats{
			Started: make([]int, dim),
			HopSum:  make([]int, dim),
			HopMax:  make([]int, dim),
		},
	}
	for a := range n.nodes {
		n.pos[a] = -1
		n.nodes[a] = &Node{
			id: ids[a], addr: a,
			in:     make([]chan Message, dim+1),
			out:    make([]chan Message, dim+1),
			outbox: make([][]Message, dim+1),
			ctrl:   make(chan command),
			done:   n.done,
		}
	}
	for a, v := range n.nodes {
		for l := 1; l <= dim; l++ {
			link := make(chan Message) // unbuffered
			v.out[l] = link
			n.nodes[a^1<<(l-1)].in[l] = link
		}
	}
	for _, v := range n.nodes {
		n.wg.Add(1)
		go v.run(&n.wg)
	}
	return n
}

// Run starts the given nodes spontaneously and keeps activating nodes, one at
// a time and in the order chosen by the scheduler, until nothing is pending.
func (n *Network) Run(initiators []int, order Order) {
	for _, a := range initiators {
		n.push(a, 0, order)
	}
	for len(n.enabled) > 0 {
		a := order.next(n)
		link := n.pop(a)
		n.Stats.Activations++
		if link == 0 {
			n.nodes[a].ctrl <- command{kind: cmdWake}
			n.absorb(<-n.done, order)
		} else {
			// The sender releases its oldest message on this link and the
			// receiver handles it: one message crosses one channel.
			n.nodes[a^1<<(link-1)].ctrl <- command{cmdTransmit, link}
			n.nodes[a].ctrl <- command{cmdReceive, link}
			first, second := <-n.done, <-n.done
			n.absorb(first, order)
			n.absorb(second, order)
		}
		if Delay > 0 {
			time.Sleep(Delay)
		}
	}
}

// Close stops all goroutines and finishes the statistics.
func (n *Network) Close() {
	for _, v := range n.nodes {
		close(v.ctrl)
	}
	n.wg.Wait()
	for key, h := range n.hops {
		n.Stats.HopSum[key[1]] += h
		n.Stats.HopMax[key[1]] = max(n.Stats.HopMax[key[1]], h)
	}
}

// States returns the private state of every node, by address.
// Call it only when no node is running (after Run has returned).
func (n *Network) States() []State {
	states := make([]State, len(n.nodes))
	for a, v := range n.nodes {
		states[a] = v.state
	}
	return states
}

// absorb logs and counts what a node did in one activation, and records the
// messages it sent as pending for their receivers.
func (n *Network) absorb(r report, order Order) {
	from := n.nodes[r.addr]
	for _, note := range r.notes {
		n.logf("      %d %s\n", from.id, note)
	}
	if r.newState != "" {
		n.logf("      %d is now %s\n", from.id, r.newState)
	}
	for _, s := range r.sent {
		to := r.addr ^ 1<<(s.Link-1)
		n.logf("%d sent %s to %d (link %d)\n", from.id, s.Msg, n.nodes[to].id, s.Link)
		if s.Msg.Kind == LeaderMsg {
			n.Stats.Leaders++
		} else {
			n.Stats.Attacks++
			key := [2]int{s.Msg.ID, s.Msg.Lev}
			if n.hops[key] == 0 {
				n.Stats.Started[s.Msg.Lev]++
			}
			n.hops[key]++
		}
		n.push(to, s.Link, order)
	}
}

func (n *Network) logf(format string, args ...any) {
	if n.Log != nil {
		fmt.Fprintf(n.Log, format, args...)
	}
}

func (n *Network) push(a, link int, order Order) {
	n.pending[a] = append(n.pending[a], link)
	if n.pos[a] < 0 {
		n.pos[a] = len(n.enabled)
		n.enabled = append(n.enabled, a)
	}
	order.sent(a)
}

func (n *Network) pop(a int) int {
	link := n.pending[a][0]
	n.pending[a] = n.pending[a][1:]
	if len(n.pending[a]) == 0 {
		last := n.enabled[len(n.enabled)-1]
		n.enabled[n.pos[a]] = last
		n.pos[last] = n.pos[a]
		n.enabled = n.enabled[:len(n.enabled)-1]
		n.pos[a] = -1
	}
	return link
}

// ---------- the order of execution ----------

// Order decides which node runs next. The chosen node handles the oldest
// message addressed to it, so every link stays FIFO whatever the order.
type Order interface {
	sent(addr int)       // a message for the node at addr was just sent
	next(n *Network) int // address of the node to run; it must have something pending
}

// randomOrder runs a random node among those that have something to do.
type randomOrder struct{ rng *rand.Rand }

func (o *randomOrder) sent(int) {}
func (o *randomOrder) next(n *Network) int {
	return n.enabled[o.rng.Intn(len(n.enabled))]
}

// fifoOrder delivers messages in the order they were sent, as if every
// message took the same time.
type fifoOrder struct {
	queue []int
	head  int
}

func (o *fifoOrder) sent(addr int) { o.queue = append(o.queue, addr) }
func (o *fifoOrder) next(*Network) int {
	a := o.queue[o.head]
	o.head++
	return a
}

// fileOrder runs the nodes whose identities are listed, in that order, and
// then continues with the fallback order. A listed node with nothing to do
// is skipped.
type fileOrder struct {
	ids      []int
	fallback Order
}

func (o *fileOrder) sent(addr int) { o.fallback.sent(addr) }
func (o *fileOrder) next(n *Network) int {
	for len(o.ids) > 0 {
		id := o.ids[0]
		o.ids = o.ids[1:]
		for a, v := range n.nodes {
			if v.id == id && len(n.pending[a]) > 0 {
				return a
			}
		}
		n.logf("      (schedule: node %d has nothing to do, skipped)\n", id)
	}
	return o.fallback.next(n)
}

package main

import (
	"fmt"
	"math/bits"
	"strings"
)

// The election algorithm of Flocchini and Mans, "Optimal Elections in Labeled
// Hypercubes", Section 3 (matching model). This file is the code of one
// processor. It uses only what a processor has: its own identity, its links
// labelled 1..n, the message in front of it and its private state.

// ---------- messages ----------

type Kind uint8

const (
	Attack    Kind = iota // ATTACK(Id, lev, source, dest)
	LeaderMsg             // LEADER(LeaderId)
)

// Message is what travels over a link. A path is a bit vector: bit i-1 is set
// when label i still has to be crossed. Crossing a dimension twice cancels
// out, so adding and removing a label are both an XOR.
type Message struct {
	Kind   Kind
	ID     int    // Attack: the attacking Duellist. LeaderMsg: the leader.
	Lev    int    // Attack: level of the attacker when it attacked.
	Source uint64 // Attack: path from the attacker to the node holding the message.
	Dest   uint64 // Attack: rest of the stored path that is being followed.
}

func bit(label int) uint64  { return 1 << (label - 1) }
func first(path uint64) int { return bits.TrailingZeros64(path) + 1 }
func (m Message) String() string {
	if m.Kind == LeaderMsg {
		return fmt.Sprintf("LEADER(%d)", m.ID)
	}
	return fmt.Sprintf("ATTACK(id=%d, lev=%d, source=%s, dest=%s)", m.ID, m.Lev, path(m.Source), path(m.Dest))
}

// path prints a bit vector as the labels it contains, e.g. <1,2>.
func path(p uint64) string {
	var labels []string
	for ; p != 0; p &= p - 1 {
		labels = append(labels, fmt.Sprint(first(p)))
	}
	return "<" + strings.Join(labels, ",") + ">"
}

// ---------- state ----------

type Role uint8

const (
	Asleep   Role = iota // has not started yet
	Duellist             // still in the tournament
	Second               // lost a duel; only forwards attacks
	Leader               // won the last duel
)

// Held is an attack that cannot be handled yet, with the link it came from.
type Held struct {
	Link int
	Msg  Message
}

// State is the private state of one processor.
type State struct {
	Role         Role
	Level        int    // duels won; for a Second, the level at which it lost
	NextDuellist uint64 // Second only: path to the Duellist that beat it
	Delayed      []Held // "link X delivered message M, not handled yet" (at most one per level)
	LeaderKnown  bool   // the node has terminated
	LeaderID     int
}

func (s State) String() string {
	switch s.Role {
	case Duellist:
		return fmt.Sprintf("Duellist(%d)", s.Level)
	case Second:
		return fmt.Sprintf("Second(%d)", s.Level)
	case Leader:
		return "Leader"
	}
	return "Asleep"
}

// ---------- the code of one processor ----------

// wakeUp handles a spontaneous start.
func wakeUp(v *Node) {
	st := v.LoadState()
	start(v, &st)
	v.SaveState(st)
}

// handleMessage is the code for handling one message:
// load the state, read the message, compute, send, save the state.
func handleMessage(v *Node) {
	st := v.LoadState()
	link, m := v.Receive()

	start(v, &st) // rule (0): a sleeping node first wakes up
	switch {
	case m.Kind == LeaderMsg:
		onLeader(v, &st, link, m)
	case st.LeaderKnown:
		// A late attack: the election is over, its duel is already decided.
		v.Note("knows the leader, so it drops %v", m)
	case st.Role == Duellist:
		onAttack(v, &st, link, m)
	case st.Role == Second:
		forward(v, &st, link, m)
	}

	v.SaveState(st)
}

// start is rule (0): become a Duellist of level 0 and attack across dimension 1.
func start(v *Node, st *State) {
	if st.Role != Asleep {
		return
	}
	st.Role, st.Level = Duellist, 0
	if v.Links() == 0 { // a single processor has nobody to fight
		st.Role, st.LeaderKnown, st.LeaderID = Leader, true, v.ID()
		return
	}
	v.Send(1, Message{Kind: Attack, ID: v.ID(), Lev: 0})
}

// onAttack is rules (1) and (2), for a Duellist.
func onAttack(v *Node, st *State, link int, m Message) {
	if m.Lev > st.Level {
		// Rule (2): the attacker is ahead of this node. Keep the attack until
		// this node catches up or loses. This includes a node on somebody's
		// stored path (Dest not empty) that has been beaten but does not know yet.
		st.Delayed = append(st.Delayed, Held{link, m})
		v.Note("is still %v, so it delays %v", *st, m)
		return
	}
	if m.Lev < st.Level || m.Dest != 0 {
		panic("attack reached a Duellist it was not meant for (contradicts Lemma 3.1)")
	}

	// Rule (1): the opponent of this level. Both sides compare the same two
	// identities, so no reply is needed.
	if v.ID() < m.ID {
		// Lost: remember the way to the winner, then pass on what was waiting.
		st.Role = Second
		st.NextDuellist = m.Source ^ bit(link)
		waiting := st.Delayed
		st.Delayed = nil
		for _, h := range waiting {
			forward(v, st, h.Link, h.Msg)
		}
		return
	}
	if st.Level == v.Links()-1 {
		// Won the last duel: announce it on every link.
		st.Role, st.LeaderKnown, st.LeaderID = Leader, true, v.ID()
		for l := 1; l <= v.Links(); l++ {
			v.Send(l, Message{Kind: LeaderMsg, ID: v.ID()})
		}
		return
	}

	// Won: move up one level and attack across the next dimension.
	st.Level++
	v.Send(st.Level+1, Message{Kind: Attack, ID: v.ID(), Lev: st.Level})

	// The opponent of the new level may already be waiting here.
	for i, h := range st.Delayed {
		if h.Msg.Lev == st.Level {
			st.Delayed = append(st.Delayed[:i:i], st.Delayed[i+1:]...)
			onAttack(v, st, h.Link, h.Msg)
			return
		}
	}
}

// forward is rules (3) and (4), for a Second: send the attack one link
// further towards the Duellist that beat this node.
func forward(v *Node, st *State, link int, m Message) {
	m.Source ^= bit(link) // the way back to the attacker grows by the link just crossed
	if m.Dest == 0 {
		m.Dest = st.NextDuellist // rule (4): a stored path ended here, start the next one
	}
	l := first(m.Dest) // rule (3): next label of the path
	m.Dest ^= bit(l)
	v.Send(l, m)
}

// onLeader is rule (5), in every state: remember the leader, pass the message
// to all links with a smaller label, and stop. Sending only "downwards" makes
// the broadcast a spanning tree: every node receives LEADER exactly once.
func onLeader(v *Node, st *State, link int, m Message) {
	st.LeaderKnown, st.LeaderID = true, m.ID
	st.Delayed = nil
	for l := 1; l < link; l++ {
		v.Send(l, m)
	}
}

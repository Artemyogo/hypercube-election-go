package main

import "fmt"

// Bound is Theorem 3.1: at most 7N - (log N)^2 - 3 log N - 7 messages.
func Bound(dim int) int { return 7<<dim - dim*dim - 3*dim - 7 }

// F is the step analysis: an attack of step i crosses at most 1 + i(i-1)/2 links.
func F(step int) int { return 1 + step*(step-1)/2 }

// Check compares the outcome of a run with what the paper proves: exactly
// one leader, it holds the largest identity, every node knows it, and the
// message counts respect Theorem 3.1 and the step analysis.
func Check(dim int, ids []int, states []State, st Stats) error {
	size := 1 << dim
	best := ids[0]
	for _, id := range ids {
		best = max(best, id)
	}
	leaders := 0
	for a, s := range states {
		switch {
		case s.Role == Asleep:
			return fmt.Errorf("node %d never woke up", ids[a])
		case !s.LeaderKnown:
			return fmt.Errorf("node %d never learned the leader", ids[a])
		case s.LeaderID != best:
			return fmt.Errorf("node %d believes the leader is %d, want %d", ids[a], s.LeaderID, best)
		}
		if s.Role == Leader {
			leaders++
			if ids[a] != best {
				return fmt.Errorf("node %d became leader but the largest identity is %d", ids[a], best)
			}
		}
	}
	switch {
	case leaders != 1:
		return fmt.Errorf("%d leaders, want exactly 1", leaders)
	case st.Leaders != size-1:
		return fmt.Errorf("%d LEADER messages, want N-1 = %d", st.Leaders, size-1)
	case st.Messages() > Bound(dim):
		return fmt.Errorf("%d messages, above the bound %d of Theorem 3.1", st.Messages(), Bound(dim))
	}
	for lev := 0; lev < dim; lev++ {
		if st.Started[lev] != size>>lev {
			return fmt.Errorf("level %d: %d attacks started, want N/2^%d = %d", lev, st.Started[lev], lev, size>>lev)
		}
		if st.HopMax[lev] > F(lev+1) {
			return fmt.Errorf("level %d: an attack crossed %d links, above F(%d) = %d", lev, st.HopMax[lev], lev+1, F(lev+1))
		}
	}
	return nil
}

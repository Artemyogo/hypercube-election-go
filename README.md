# Leader election in a labeled hypercube

An implementation and write-up of Section 3 (the matching model) of P. Flocchini and B. Mans, *Optimal Elections in Labeled Hypercubes*: an asynchronous election that uses Θ(N) messages.

## The problem

**Leader election.** All processors start in the same state and run the same program. At the end exactly one processor is the leader, and every other processor knows the leader's identity.

The variant considered here:

| | |
|---|---|
| Topology | n-dimensional hypercube with N = 2^n processors; every processor has n = log N links |
| Timing | asynchronous: a message arrives after a finite but unbounded delay; links are error-free and FIFO |
| Identities | distinct and totally ordered; a processor knows only its own |
| Addresses | unknown to the processors |
| Link labels | matching sense of direction: each link is labeled with its dimension 1..n, and both ends use the same label |
| Start | any non-empty set of processors starts spontaneously; the rest start on their first message |
| Cost | number of messages in the worst case |

**Why it is interesting.** In an arbitrary network with e links, election needs Θ(e + N log N) messages. A hypercube has ½ N log N links, so O(N log N) is easy; the question is whether the labels allow fewer.

**The result.** They do. With matching labels the election takes at most 7N − (log N)² − 3 log N − 7 messages. Every processor must receive at least one message, so Θ(N) is optimal.

**The idea.** The election is a tournament. Every processor starts as the champion of a cube of size 1. In each step the champions of two neighboring cubes fight across the next dimension, and the larger identity becomes the champion of the merged cube. A loser only forwards later attacks towards the processor that beat it. After n steps one champion is left and announces itself.

## Contents

| Folder | Content |
|---|---|
| `code/` | the implementation in Go: one goroutine per node, one unbuffered channel per link |
| `report/` | the report (PDF and Markdown source): problem, idea and invariants, proofs, measurements, how to run |
| `slides/` | the presentation (PDF) |

## Run

Requires Go 1.21 or newer.

```
cd code
go run . -example                  # the Q3 example of the slides, every message logged
go run . -dim 4 -seed 3            # 16 nodes, random identities, random order
go run . -table 14 -trials 50      # message counts for N = 2 .. 16384
go test ./...
```

All flags are described in section 7 of the report.

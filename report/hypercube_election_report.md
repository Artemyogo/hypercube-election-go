# Leader election in a labeled hypercube with Θ(N) messages

Report on Section 3 (the matching model) of P. Flocchini and B. Mans, *Optimal Elections in Labeled Hypercubes*, with an implementation in Go.

Code: folder `code/`. Slides: `slides/hypercube_election.pdf`. Rule numbers (0)–(5) and Lemma/Theorem numbers are those of the slides and the paper.

---

## 1. The problem

**Leader election.** All processors start in the same state and run the same program. At the end exactly one processor is the *leader* and every other processor knows the leader's identity.

**The variant considered:**

| | |
|---|---|
| Topology | n-dimensional hypercube, N = 2^n processors. Two processors are joined when their n-bit addresses differ in exactly one bit, so every processor has n = log N links. |
| Timing | **Asynchronous.** A message arrives after a finite but unbounded delay. Each link is error-free and FIFO. |
| Identities | Distinct, from a totally ordered set. A processor knows only its own. |
| Addresses | **Unknown** to the processors. (Otherwise the processor with address 00…0 would simply be the leader.) |
| Link labels | **Matching sense of direction:** each link is labeled with its dimension 1..n, and both ends use the same label. |
| Start | Any non-empty set of processors starts spontaneously; the rest start on their first message. |
| Cost | Number of messages in the worst case. |

**What was known.** In an arbitrary network with e links, election needs Θ(e + N log N) messages. A hypercube has e = ½ N log N links, so O(N log N) is easy, and whether o(N log N) is possible was open.

**The result.** With matching labels the election takes at most 7N − (log N)² − 3 log N − 7 messages (Theorem 3.1), each of O(log M + log N) bits where M bounds the identities (Theorem 3.2). Every processor must receive at least one message, so Θ(N) is optimal.

---

## 2. The idea of the algorithm

### 2.1 A tournament of cubes

A *k-cube* is a set of 2^k nodes that agree on all address bits above k. Two k-cubes that differ only in bit k+1 form a (k+1)-cube. The labels let a node find the other half without knowing any address: it is "across link k+1".

- At the start every node is a **Duellist** of level 0. It is the only node of its 0-cube.
- In step k+1 every Duellist of level k fights the Duellist of the neighboring k-cube. The larger identity wins and becomes Duellist of level k+1. The smaller becomes a **Second** of level k and never fights again.
- After n steps a single Duellist is left. It is the leader and announces itself.

What the algorithm maintains is "one champion per cube", and what grows is the size of the cubes: 1, 2, 4, …, N.

### 2.2 How a duel works

A Duellist of level k sends `ATTACK(id, k, source, dest)` on link k+1. Both opponents send an attack and both receive one. Each compares the same two identities, so they agree on the winner **without any reply or acknowledgment**.

The difficulty is that the attack lands on *some* node of the other k-cube, usually not on its Duellist. Three mechanisms solve this:

1. **Seconds forward.** When a node loses, it stores the path to the node that beat it (`NextDuellist`). Later it sends every attack it receives along that path. The attack thus climbs a chain Second(j) → Second(j') → … with increasing levels until it reaches the current Duellist of the cube.
2. **Paths are bit vectors.** Crossing dimension i twice cancels out, so a path is stored as n bits: bit i says whether dimension i is crossed an odd number of times. Adding a label is an XOR. The attack carries `source`, the path back to its sender, and updates it at every hop; the loser stores `source ⊕ r`, where r is the last link. This is the set of bits in which loser and winner differ, hence a shortest path.
3. **Waiting instead of retrying.** If an attack of level s reaches a Duellist of a lower level, that node is still busy with earlier duels. It keeps the attack and handles it once it has either reached level s (then they fight) or lost (then it forwards it). Nothing is ever sent back.

### 2.3 The rules

| Rule | Situation | Action |
|---|---|---|
| (0) | asleep; spontaneous start or first message | become Duellist(0), send an attack of level 0 on link 1, then handle the message |
| (1) | Duellist, attack of its own level | larger identity: level + 1 and attack on link level + 1, or become leader after duel n − 1. Smaller identity: become Second, store `source ⊕ r`, forward everything that was waiting |
| (2) | Duellist, attack of a higher level | keep it for later |
| (3) | Second, `dest` not empty | cross the lowest label of `dest`, remove it, add the arrival link to `source` |
| (4) | Second, `dest` empty | set `dest := NextDuellist`, then as (3) |
| (5) | LEADER received on link r | forward on all links with a label below r; terminate |

### 2.4 Invariants

These are the statements the correctness proof keeps true. I1 and I2 are the core; the others support them.

- **I1 (one champion per cube).** A node of level k has the largest identity of its k-cube, and no other node of that cube ever reaches level k.
- **I2 (confinement).** An attack of level k uses link k+1 once and afterwards only links with labels ≤ k. It never leaves the (k+1)-cube of its sender.
- **I3 (source).** In every attack, `source` is the XOR of all labels crossed so far, i.e. the bits in which the current node differs from the attacker.
- **I4 (stored paths).** `NextDuellist` of a Second of level k is a shortest path, of length ≤ k+1, to the node that beat it.
- **I5 (chains go up).** Each stored path leads to a node of strictly higher level, so a forwarded attack reaches the champion of the cube after at most k hops of the chain.
- **I6 (waiting goes down).** A node only waits for an attack of a strictly lower level than the one it is holding, so chains of waiting cannot form a cycle.

---

## 3. Correctness: a map of the proof

The paper proves Theorem 3.3 (the algorithm terminates and elects a unique leader) through five lemmas. Lemmas 3.1 and 3.5 are proved together by induction on the level.

| Statement | Says | Idea of the proof |
|---|---|---|
| Lemma 3.1 (I2) | An attack never leaves its cube | Only Duellists create attacks: (0) on link 1, (1) on link level + 1. Seconds only follow stored paths. After the first hop the attack is in the opposite k-cube, where all stored paths were created by duels of levels < k and use labels ≤ k. |
| Lemma 3.2 (I3, I4) | A Second knows a shortest path to its winner | `source` is maintained by XOR at every hop. The loser stores `source ⊕ r` = the differing bits. Distance in a hypercube is the number of differing bits, and following the lowest set bit removes one per hop. |
| Lemma 3.3 (I6) | Waiting causes no deadlock | Only Duellists wait (rule 2). A Duellist of level k holding an attack of level s > k waits for an attack of level k. That attack can only be waiting at a node of level < k. Levels decrease along the chain, which ends at level 0, where a node attacks as soon as it wakes up. |
| Lemma 3.4 (I5) | Every attack reaches the opposing Duellist | The attack stays in the cube (3.1). If it meets a Second, it follows a shortest path to a node of higher level (3.2). If it meets a Duellist of lower level, it waits a finite time (3.3). Levels are bounded by k, so this ends at the Duellist of level k. |
| Lemma 3.5 (I1) | One Duellist per cube | Induction. A (k+1)-cube is two k-cubes, each with one Duellist of level k. Each attacks across link k+1; both attacks arrive (3.4) and stay inside (3.1). Both compare the same pair, so exactly one wins. |
| Theorem 3.3 | Unique leader, everyone learns it | I1 for k = n gives one Duellist of level n; it is the maximum identity. Rule (5) forwards LEADER only to lower labels, which is a spanning tree: each node receives it exactly once. |

### Three corrections to the printed pseudocode

They are small and all concern indexing; the slides list them too.

- **Last duel.** With levels counted from 0 the leader is the winner of the duel of level n − 1, not n.
- **Next link.** The winner must attack on link level + 1. The printed "r + 1" (r = arrival link) fails when the decisive attack was forwarded and arrived on a lower link.
- **LEADER at a Duellist.** Rule (5) is printed only for Seconds, but a Duellist can receive LEADER too (see below). It must forward it and stop.

### A subtlety that the implementation exposed

Lemma 3.5 says the other nodes of a cube "are Seconds". In an asynchronous run this is true only eventually. The winner of a duel moves on when it receives the loser's attack; the loser learns the outcome only when the winner's attack arrives, which may be much later. In between, the loser still behaves as a Duellist.

Two consequences:

- An attack that follows a stored path (non-empty `dest`) can pass through such a node. Rule (2) covers it, because it has no condition on `dest`: the node keeps the attack and forwards it once it learns that it lost. My first version of the code treated this case as impossible, and a random test on 64 nodes found it.
- A node can receive LEADER while it still believes it is a Duellist. Its pending duel is already lost, because the leader has the largest identity, so it just terminates.

The proof is not harmed: I1 speaks about which node *reaches* a level, not about what the others currently believe. This paragraph is my reading from the implementation, not the wording of the paper.

---

## 4. Complexity

### 4.1 Messages (Theorem 3.1)

Let F(i) be the largest number of links an attack of step i can cross. In the worst case it lands on a Second of level 0 and climbs the whole chain. The hop from the Duellist of level k − 1 to the one of level k has length at most k, because both lie in the same k-cube. So

> F(i) = 1 + (1 + 2 + … + (i − 1)) = 1 + i(i − 1)/2.

In step i there are N/2^(i−1) Duellists. The number of attack messages is therefore at most

> Σ_{i=1..log N} (N / 2^(i−1)) · (1 + i(i − 1)/2) = 6N − (log N)² − 3 log N − 6.

The paths grow quadratically but the number of attackers halves at every step, so the sum is dominated by the first steps: Σ i²/2^i converges to 6. Adding the N − 1 LEADER messages gives

> **7N − (log N)² − 3 log N − 7 messages.**

For N = 8 this is 31.

### 4.2 Message size (Theorem 3.2)

An attack carries the identity (log M bits), the level (log log N bits) and two paths as bit vectors (log N bits each): log M + log log N + 2 log N bits. Compression is essential: an attack can cross Θ(log² N) links, but its paths never need more than log N bits.

### 4.3 Lower bound

Every processor must receive at least one message to learn that the election happened, so Ω(N) messages are necessary and the algorithm is optimal up to the constant.

---

## 5. The code

### 5.1 Architecture

- **One node = one goroutine** (`Node.run` in `network.go`).
- **One directed link = one unbuffered channel** (`make(chan Message)`), built by `NewNetwork`: the node at address a is joined by link l to address a XOR 2^(l−1). Addresses exist only in the network; the algorithm never sees them.
- **The state of a node is a separate type**, `State` (in `election.go`): role, level, `NextDuellist`, the list `Delayed`, and the leader once known. `Delayed` is the record "link X delivered message M, which is not handled yet"; it holds the attacks kept by rule (2).
- **The code for one message is one function**, `handleMessage`. It loads the state, reads one message, computes, sends, and saves the state.
- **`main` generates the network**: identities are random from a seed, or given with `-ids`.

### 5.2 Asynchrony and the order of execution

An asynchronous link can hold many messages, but an unbuffered channel holds none. Each node therefore has an *outbox* per link. `Send` appends to the outbox; the message crosses the channel when the scheduler decides. The outbox is the "in transit" part of the link, and it keeps the link FIFO.

The scheduler (`Network.Run`) activates one node at a time. The chosen node handles the oldest message addressed to it: the sender's goroutine writes it to the channel and the receiver's goroutine reads it inside `handleMessage`. Which node runs next is decided by an `Order`:

| Order | Flag | Meaning |
|---|---|---|
| random | `-order random -seed S` (default) | a random node among those that have a message waiting; reproducible from the seed |
| fifo | `-order fifo` | messages are delivered in the order they were sent |
| from a file | `-schedule FILE` | the listed nodes run first, in that order; then random |

`-delay 300ms` pauses after every activation (global variable `Delay`), so a run can be followed in real time.

### 5.3 From the rules to the functions

| Rule | Function in `election.go` |
|---|---|
| (0) | `start`, called by `wakeUp` and at the top of `handleMessage` |
| (1), (2) | `onAttack` |
| (3), (4) | `forward` |
| (5) | `onLeader` |

`handleMessage` only dispatches: LEADER goes to `onLeader`; an attack is dropped if the leader is already known, and otherwise goes to `onAttack` for a Duellist or `forward` for a Second.

One design choice goes beyond the paper: *every* node that knows the leader drops late attacks, not only Duellists. It is safe, because such a duel is already decided, and it means each processor stops as soon as it has heard LEADER.

### 5.4 Logging and checking

Every message is logged as "X sent M to Y", together with every change of role or level and every time an attack is delayed. At the end a summary gives the leader, the number of messages by kind, and the longest attack of each step.

After every run `Check` (`check.go`) verifies: one leader; it has the largest identity; every node knows it; exactly N − 1 LEADER messages; the total is within Theorem 3.1; exactly N/2^k attacks of level k were started; no attack of step i crossed more than F(i) links.

---

## 6. Results

### 6.1 The example of the slides

Q3 with identities 12, 7, 3, 15, 4, 13, 11, 6 at addresses 0..7 (`go run . -example`):

- leader 15, with 24 ATTACK + 7 LEADER = **31 messages**, exactly the bound for N = 8;
- the attack of 15 in step 3 goes 15 → 6 → 11 → 6 → 13 (4 links = F(3)) and that of 13 goes 13 → 7 → 12 → 7 → 15;
- Second 11 stores the path ⟨1,2⟩ to 13.

With the order from `schedules/q3-waiting.txt` the same network shows rule (2) at work: 15 gets ahead, and its attacks are delayed at nodes 7 and 6, which are still Duellists of level 0. The result is the same leader and again 31 messages.

### 6.2 How the number of messages scales

40 runs per dimension, each with random identities, a random set of initiators and a random order of execution (`go run . -table 16 -trials 40`).

| n | N | Bound (Thm 3.1) | Min | Mean | Max | Mean / N | Max / bound |
|---|---|---|---|---|---|---|---|
| 1 | 2 | 3 | 3 | 3.0 | 3 | 1.50 | 1.000 |
| 2 | 4 | 11 | 9 | 9.8 | 11 | 2.44 | 1.000 |
| 3 | 8 | 31 | 21 | 25.4 | 31 | 3.18 | 1.000 |
| 4 | 16 | 77 | 51 | 58.9 | 67 | 3.68 | 0.870 |
| 5 | 32 | 177 | 113 | 127.1 | 143 | 3.97 | 0.808 |
| 6 | 64 | 387 | 244 | 269.9 | 299 | 4.22 | 0.773 |
| 7 | 128 | 819 | 518 | 550.6 | 573 | 4.30 | 0.700 |
| 8 | 256 | 1,697 | 1,055 | 1,122.7 | 1,183 | 4.39 | 0.697 |
| 9 | 512 | 3,469 | 2,187 | 2,266.8 | 2,325 | 4.43 | 0.670 |
| 10 | 1,024 | 7,031 | 4,437 | 4,552.2 | 4,671 | 4.45 | 0.664 |
| 11 | 2,048 | 14,175 | 8,951 | 9,161.1 | 9,391 | 4.47 | 0.663 |
| 12 | 4,096 | 28,485 | 18,143 | 18,385.0 | 18,629 | 4.49 | 0.654 |
| 13 | 8,192 | 57,129 | 36,301 | 36,843.2 | 37,234 | 4.50 | 0.652 |
| 14 | 16,384 | 114,443 | 73,345 | 73,662.2 | 74,051 | 4.50 | 0.647 |
| 15 | 32,768 | 229,099 | 146,465 | 147,278.3 | 148,299 | 4.50 | 0.647 |
| 16 | 65,536 | 458,441 | 293,478 | 294,874.0 | 295,863 | 4.50 | 0.645 |

- The number of messages is linear in N, and no run exceeded the bound.
- With random identities the mean settles at about **4.5 · N**. Of these, N − 1 are LEADER messages, so attacks cost about 3.5 · N on average against 6 · N in the worst case.
- The spread is small: for N = 65,536 minimum and maximum differ by less than 1%.

### 6.3 Why it is linear: the steps of one run

One run on Q10 (`go run . -dim 10 -seed 7 -quiet`): 4,507 messages.

| Step i | Attacks | Links crossed, mean | Links crossed, max | F(i) |
|---|---|---|---|---|
| 1 | 1,024 | 1.00 | 1 | 1 |
| 2 | 512 | 1.48 | 2 | 2 |
| 3 | 256 | 2.16 | 4 | 4 |
| 4 | 128 | 3.38 | 6 | 7 |
| 5 | 64 | 4.25 | 9 | 11 |
| 6 | 32 | 6.00 | 12 | 16 |
| 7 | 16 | 7.25 | 17 | 22 |
| 8 | 8 | 7.00 | 14 | 29 |
| 9 | 4 | 12.00 | 16 | 37 |
| 10 | 2 | 15.00 | 22 | 46 |

This is the proof of Theorem 3.1 in numbers: attackers halve at every step while the paths grow slowly, and no attack exceeds F(i).

### 6.4 Is the bound tight?

| N | Bound | Worst case found | Search |
|---|---|---|---|
| 2, 4, 8 | 3, 11, 31 | 3, 11, 31 | every arrangement of the identities (test `TestAllSmallCubes`) |
| 16 | 77 | 75 | 100,000 random arrangements, fifo order |
| 32 | 177 | 165 | 100,000 random arrangements, fifo order |

For N ≤ 8 the bound is attained exactly. For N = 16 and 32 the random search came close but did not reach it; this does not show that the bound cannot be attained there, since a random search covers a tiny part of all arrangements.

The count depends on where the identities are, and hardly on the order of execution. The order only matters when an attack is still travelling at the moment the election ends and is dropped.

---

## 7. How to run the code

Requires Go 1.21 or newer; no other dependencies.

```
cd code

go run . -example                  # the Q3 example of the slides, every message logged
go run . -dim 4 -seed 3            # 16 nodes, random identities, random order
go run . -dim 3 -delay 300ms       # slow enough to follow
go run . -ids 12,7,3,15,4,13,11,6 -init all -schedule schedules/q3-waiting.txt
go run . -dim 12 -quiet            # 4096 nodes, summary only
go run . -table 16 -trials 40      # the table of section 6.2 (about 2 minutes)
go test ./...                      # all tests (about 10 seconds)
```

| Flag | Meaning | Default |
|---|---|---|
| `-dim n` | dimension; the network has 2^n nodes | 3 |
| `-ids a,b,c,…` | identities by address (2^n distinct numbers) instead of random ones | random |
| `-seed S` | seed for identities, initiators and the random order | 1 |
| `-init all\|one\|random` | which nodes start spontaneously | random |
| `-order random\|fifo` | order of execution | random |
| `-schedule FILE` | node identities to run first, in that order | none |
| `-delay D` | pause after every activation, e.g. `300ms` | 0 |
| `-quiet` | print only the summary | off |

A run exits with an error if `Check` finds any violation.

| File | Content |
|---|---|
| `election.go` | the algorithm: `Message`, `State`, `handleMessage` and one function per rule |
| `network.go` | nodes as goroutines, links as channels, the scheduler and the orders, logging |
| `check.go` | the bound of Theorem 3.1, F(i), and the checker |
| `main.go` | command line; generates the network |
| `election_test.go` | tests |
| `schedules/q3-waiting.txt` | an order of execution that shows rule (2) |

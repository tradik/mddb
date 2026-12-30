package cluster

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// What can take a new leader's term away while it takes over, each driven
// step by step instead of by timing.

// overtaken is node a, due to stand, whose timer's election is overtaken:
// meanwhile runs after the timer fired and before that election takes a term.
func overtaken(t *testing.T, meanwhile func(*Node)) *Node {
	t.Helper()
	g := newGroup(t, []string{"a", "b", "c"}, true)
	for _, id := range []string{"b", "c"} {
		g.add(id, link{w: g.w, from: id}, g.logs[id].hooks())
	}
	hooks := g.logs["a"].hooks()
	var n *Node
	var once sync.Once
	hooks.Position = func() Position {
		// The election reads the log position first, outside the node's
		// lock; the nested call from meanwhile must not wait for once.
		var first bool
		once.Do(func() { first = true })
		if first {
			meanwhile(n)
		}
		return Position{}
	}
	n = g.add("a", link{w: g.w, from: "a"}, hooks)
	n.electionAt = n.now()
	if !n.dueToStand() {
		t.Fatal("the timer has not fired")
	}
	n.standIfDue(context.Background())
	return n
}

func TestTimerElectionDoesNotUnseatThePromotedNode(t *testing.T) {
	n := overtaken(t, func(n *Node) {
		if term, won := n.campaign(context.Background()); !won || term != 1 {
			t.Fatalf("the promotion's election: term %d won %v", term, won)
		}
	})
	if n.State() != Leader || n.Term() != 1 {
		t.Fatalf("%s in term %d, want the leader of term 1", n.State(), n.Term())
	}
}

func TestTimerElectionDoesNotFollowAVote(t *testing.T) {
	n := overtaken(t, func(n *Node) {
		if r := n.HandleVote(VoteRequest{Term: 1, Candidate: "b"}); !r.Granted {
			t.Fatalf("vote refused: %+v", r)
		}
	})
	if n.State() != Follower || n.Term() != 1 {
		t.Fatalf("%s in term %d, want a follower in the term it voted in", n.State(), n.Term())
	}
}

func TestTimerElectionStandsWhenStillDue(t *testing.T) {
	n := overtaken(t, func(*Node) {})
	if n.State() != Leader || n.Term() != 1 {
		t.Fatalf("%s in term %d", n.State(), n.Term())
	}
	// A promotion that finds its node elected by the timer keeps that term.
	if term, won := n.campaign(context.Background()); !won || term != 1 {
		t.Fatalf("standing while leading: term %d won %v", term, won)
	}
}

// slowVotes is a network on which every vote takes longer than a lease, by
// the candidate's clock.
type slowVotes struct {
	link
	clock *atomic.Int64
	delay time.Duration
}

func (s slowVotes) RequestVote(ctx context.Context, to Peer, req VoteRequest) (VoteReply, error) {
	r, err := s.link.RequestVote(ctx, to, req)
	s.clock.Add(int64(s.delay))
	return r, err
}

// electedWithoutALease is node a, elected by votes that came after the lease
// they carry had run out, and its clock.
func electedWithoutALease(t *testing.T) (*Node, *atomic.Int64) {
	t.Helper()
	g := newGroup(t, []string{"a", "b", "c"}, true)
	// c stays off the network: b's vote alone decides, so the clock moves once.
	g.add("b", link{w: g.w, from: "b"}, g.logs["b"].hooks())
	clock := &atomic.Int64{}
	clock.Store(time.Now().UnixNano())
	lease := g.cfgs["a"].Lease()
	n := g.add("a", slowVotes{link{w: g.w, from: "a"}, clock, lease + 1}, g.logs["a"].hooks())
	n.now = func() time.Time { return time.Unix(0, clock.Load()) }
	if _, won := n.campaign(context.Background()); !won {
		t.Fatal("not elected")
	}
	n.takeOver(n.Term())
	n.checkLease()
	if n.State() != Leader {
		t.Fatal("stepped down before its first heartbeat could be answered")
	}
	if err := n.CanWrite(); !errors.Is(err, ErrNoLeader) {
		t.Fatalf("takes writes without a lease: %v", err)
	}
	return n, clock
}

func TestLeaderElectedBySlowVotesKeepsItsTerm(t *testing.T) {
	n, _ := electedWithoutALease(t)
	n.onBeatReply("b", n.Term(), n.now(), HeartbeatReply{Term: n.Term(), OK: true}, nil)
	if err := n.CanWrite(); err != nil {
		t.Fatalf("after a majority answered: %v", err)
	}
}

func TestLeaderElectedBySlowVotesStepsDownUnanswered(t *testing.T) {
	n, clock := electedWithoutALease(t)
	clock.Add(int64(n.cfg.Lease()) + 1)
	n.checkLease()
	if n.State() != Follower {
		t.Fatal("leads on without a majority")
	}
}

package checker

import (
	"context"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// waiting returns the waiters of the slots.
func (s *slots) waiting() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, q := range s.queue {
		n += len(q)
	}
	return n
}

// While the slot is taken, a slot given back goes to the tenants in
// turn: tenant 2's one check before tenant 1's second, though it came
// after all of tenant 1's.
func TestSlotsRoundRobin(t *testing.T) {
	s := newSlots(1)
	if err := s.acquire(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var order []int64
	var wg sync.WaitGroup
	for i, tenant := range []int64{1, 1, 1, 2} {
		wg.Go(func() {
			if err := s.acquire(context.Background(), tenant); err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			order = append(order, tenant)
			mu.Unlock()
		})
		for s.waiting() != i+1 {
			time.Sleep(time.Millisecond)
		}
	}
	for i := range 4 {
		s.release()
		for {
			mu.Lock()
			n := len(order)
			mu.Unlock()
			if n == i+1 {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	wg.Wait()
	if want := []int64{1, 2, 1, 1}; len(order) != 4 || order[0] != want[0] || order[1] != want[1] || order[2] != want[2] || order[3] != want[3] {
		t.Errorf("order %v, want %v", order, want)
	}
	s.release()
	if s.inFlight() != 0 || len(s.turn) != 0 || len(s.queue) != 0 {
		t.Errorf("after all: %d held, turn %v, queue %v", s.inFlight(), s.turn, s.queue)
	}
}

// A waiter whose context ends leaves the queue; the slots stay counted
// right also when the end and a handover meet.
func TestSlotsCancel(t *testing.T) {
	s := newSlots(1)
	s.acquire(context.Background(), 0)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := s.acquire(ctx, 1); err == nil {
		t.Fatal("no error")
	}
	if s.waiting() != 0 || s.inFlight() != 1 {
		t.Errorf("%d waiting, %d held", s.waiting(), s.inFlight())
	}
	s.release()

	const n = 3
	s = newSlots(n)
	var running, peak atomic.Int64
	var wg sync.WaitGroup
	for i := range 400 {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(rand.IntN(3000))*time.Microsecond)
			defer cancel()
			if s.acquire(ctx, int64(i%5)) != nil {
				return
			}
			r := running.Add(1)
			for p := peak.Load(); r > p && !peak.CompareAndSwap(p, r); p = peak.Load() {
			}
			time.Sleep(time.Duration(rand.IntN(200)) * time.Microsecond)
			running.Add(-1)
			s.release()
		})
	}
	wg.Wait()
	if p := peak.Load(); p > n || p < 1 {
		t.Errorf("peak %d at once, want 1 to %d", p, n)
	}
	if s.inFlight() != 0 || s.waiting() != 0 || len(s.turn) != 0 {
		t.Errorf("after all: %d held, %d waiting, turn %v", s.inFlight(), s.waiting(), s.turn)
	}
}

package checker

import (
	"context"
	"sync"
)

// slots are the checks a LocalWorker runs at once, handed out fairly: a
// free slot goes at once to whoever asks, but while every slot is taken
// the waiters queue per tenant, and a slot given back goes to the tenants
// in turn (round robin), each tenant's waiters in the order they came. A
// tenant with many synchronous checks waiting thus delays another
// tenant's check by one check at most per slot, not by all of its own
// (the job runners claim fairly already; the sync checks did not, and
// a noisy tenant's sync checks took the slots from the quiet ones'
// checks and jobs).
type slots struct {
	mu    sync.Mutex
	n     int
	held  int
	queue map[int64][]chan struct{}
	turn  []int64 // the tenants with waiters, the next one first
}

func newSlots(n int) *slots {
	return &slots{n: max(n, 1), queue: map[int64][]chan struct{}{}}
}

// acquire waits for a slot for a check of tenant (0: none) until ctx is
// done.
func (s *slots) acquire(ctx context.Context, tenant int64) error {
	s.mu.Lock()
	if s.held < s.n && len(s.turn) == 0 {
		s.held++
		s.mu.Unlock()
		return nil
	}
	c := make(chan struct{}, 1)
	if len(s.queue[tenant]) == 0 {
		s.turn = append(s.turn, tenant)
	}
	s.queue[tenant] = append(s.queue[tenant], c)
	s.mu.Unlock()
	select {
	case <-c:
		return nil
	case <-ctx.Done():
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q := s.queue[tenant]
	for i, w := range q {
		if w == c {
			s.remove(tenant, i)
			return ctx.Err()
		}
	}
	// The slot was handed over meanwhile: pass it on.
	s.releaseLocked()
	return ctx.Err()
}

// remove takes the i-th waiter of tenant out of its queue.
func (s *slots) remove(tenant int64, i int) {
	q := s.queue[tenant]
	q = append(q[:i:i], q[i+1:]...)
	if len(q) > 0 {
		s.queue[tenant] = q
		return
	}
	delete(s.queue, tenant)
	for j, t := range s.turn {
		if t == tenant {
			s.turn = append(s.turn[:j:j], s.turn[j+1:]...)
			break
		}
	}
}

// release gives a slot back: to the first waiter of the tenant whose
// turn it is, or free.
func (s *slots) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.releaseLocked()
}

func (s *slots) releaseLocked() {
	if len(s.turn) == 0 {
		s.held--
		return
	}
	t := s.turn[0]
	q := s.queue[t]
	c := q[0]
	s.turn = s.turn[1:]
	if len(q) > 1 {
		s.queue[t] = q[1:]
		s.turn = append(s.turn, t) // its next waiter, after the others
	} else {
		delete(s.queue, t)
	}
	c <- struct{}{} // the slot stays held, by the waiter
}

// inFlight is the number of slots held.
func (s *slots) inFlight() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.held
}

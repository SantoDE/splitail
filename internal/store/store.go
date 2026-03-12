package store

import (
	"net"
	"sync"
)

// Record holds the DNS data associated with a hostname.
type Record struct {
	IPs    []net.IP
	CNames []string
}

// Store holds the set of hostnames discovered from Ingress and HTTPRoute
// resources, along with their DNS records.
type Store struct {
	mu    sync.RWMutex
	hosts map[string]Record
	subs  []chan struct{}
}

func New() *Store {
	return &Store{hosts: make(map[string]Record)}
}

// Subscribe returns a channel that receives a signal (empty struct) whenever
// the store is modified. The channel is buffered (size 1) so signals are
// never lost if the receiver is slow.
func (s *Store) Subscribe() <-chan struct{} {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.subs = append(s.subs, ch)
	s.mu.Unlock()
	return ch
}

func (s *Store) notify() {
	for _, ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Hostnames returns a snapshot of all currently known hostnames.
func (s *Store) Hostnames() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.hosts))
	for h := range s.hosts {
		out = append(out, h)
	}
	return out
}

// Records returns a snapshot of all hostname→Record entries.
func (s *Store) Records() map[string]Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]Record, len(s.hosts))
	for h, r := range s.hosts {
		out[h] = r
	}
	return out
}

func (s *Store) Add(hostname string, rec Record) {
	s.mu.Lock()
	s.hosts[hostname] = rec
	s.mu.Unlock()
	s.notify()
}

func (s *Store) Remove(hostname string) {
	s.mu.Lock()
	delete(s.hosts, hostname)
	s.mu.Unlock()
	s.notify()
}

func (s *Store) Lookup(hostname string) (Record, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.hosts[hostname]
	return rec, ok
}

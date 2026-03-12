package splitdns_test

import (
	"context"
	"net"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/santode/splitail/internal/splitdns"
	"github.com/santode/splitail/internal/store"
)

// mockTS records calls to SyncSplitDNS.
type mockTS struct {
	mu        sync.Mutex
	deviceIP  net.IP
	calls     []syncCall
}

type syncCall struct {
	nameserverIP net.IP
	hostnames    []string
}

func (m *mockTS) DeviceIP(_ context.Context, _ string) (net.IP, error) {
	return m.deviceIP, nil
}

func (m *mockTS) ResolveHostname(_ context.Context, _ string) (net.IP, error) {
	return nil, nil
}

func (m *mockTS) SyncSplitDNS(_ context.Context, ip net.IP, hostnames []string) error {
	sorted := make([]string, len(hostnames))
	copy(sorted, hostnames)
	sort.Strings(sorted)
	m.mu.Lock()
	m.calls = append(m.calls, syncCall{nameserverIP: ip, hostnames: sorted})
	m.mu.Unlock()
	return nil
}

func (m *mockTS) lastCall() (syncCall, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.calls) == 0 {
		return syncCall{}, false
	}
	return m.calls[len(m.calls)-1], true
}

func waitForCalls(m *mockTS, n int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		got := len(m.calls)
		m.mu.Unlock()
		if got >= n {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

func TestSyncer_SyncsOnStart(t *testing.T) {
	s := store.New()
	s.Add("api.example.com.", store.Record{IPs: []net.IP{net.ParseIP("100.64.0.99")}})

	ts := &mockTS{deviceIP: net.ParseIP("100.64.0.1")}
	syncer := splitdns.New(s, ts, "coredns")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go syncer.Run(ctx)

	if !waitForCalls(ts, 1, time.Second) {
		t.Fatal("expected at least one sync call on startup")
	}
	call, _ := ts.lastCall()
	if !call.nameserverIP.Equal(net.ParseIP("100.64.0.1")) {
		t.Errorf("nameserverIP = %v, want 100.64.0.1", call.nameserverIP)
	}
	if len(call.hostnames) != 1 || call.hostnames[0] != "api.example.com." {
		t.Errorf("hostnames = %v, want [api.example.com.]", call.hostnames)
	}
}

func TestSyncer_SyncsOnStoreChange(t *testing.T) {
	s := store.New()
	ts := &mockTS{deviceIP: net.ParseIP("100.64.0.2")}
	syncer := splitdns.New(s, ts, "coredns")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go syncer.Run(ctx)

	// Wait for initial sync.
	if !waitForCalls(ts, 1, time.Second) {
		t.Fatal("no initial sync")
	}

	s.Add("foo.example.com.", store.Record{IPs: []net.IP{net.ParseIP("100.64.0.99")}})
	s.Add("bar.example.com.", store.Record{IPs: []net.IP{net.ParseIP("100.64.0.99")}})

	// Wait until any sync call contains both foo and bar (coalescing may or may
	// not merge the two Adds into one notification, so we poll all calls).
	want := map[string]struct{}{"foo.example.com.": {}, "bar.example.com.": {}}
	deadline := time.Now().Add(time.Second)
	var found bool
	for time.Now().Before(deadline) {
		ts.mu.Lock()
		for _, c := range ts.calls {
			got := make(map[string]struct{}, len(c.hostnames))
			for _, h := range c.hostnames {
				got[h] = struct{}{}
			}
			match := true
			for w := range want {
				if _, ok := got[w]; !ok {
					match = false
					break
				}
			}
			if match {
				found = true
				break
			}
		}
		ts.mu.Unlock()
		if found {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !found {
		ts.mu.Lock()
		t.Errorf("no sync call contained both foo and bar; calls: %v", ts.calls)
		ts.mu.Unlock()
	}
}

func TestSyncer_SyncsOnRemove(t *testing.T) {
	s := store.New()
	s.Add("api.example.com.", store.Record{IPs: []net.IP{net.ParseIP("100.64.0.99")}})
	ts := &mockTS{deviceIP: net.ParseIP("100.64.0.3")}
	syncer := splitdns.New(s, ts, "coredns")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go syncer.Run(ctx)

	if !waitForCalls(ts, 1, time.Second) {
		t.Fatal("no initial sync")
	}

	s.Remove("api.example.com.")

	if !waitForCalls(ts, 2, time.Second) {
		t.Fatal("expected sync after remove")
	}
	call, _ := ts.lastCall()
	if len(call.hostnames) != 0 {
		t.Errorf("expected empty hostnames after remove, got %v", call.hostnames)
	}
}

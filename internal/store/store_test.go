package store

import (
	"net"
	"testing"
)

func TestAdd_Lookup(t *testing.T) {
	s := New()
	rec := Record{IPs: []net.IP{net.ParseIP("100.64.0.1")}}
	s.Add("api.example.com.", rec)

	got, ok := s.Lookup("api.example.com.")
	if !ok {
		t.Fatal("expected hostname to be found")
	}
	if len(got.IPs) != 1 || !got.IPs[0].Equal(rec.IPs[0]) {
		t.Errorf("got IPs %v, want %v", got.IPs, rec.IPs)
	}
}

func TestAdd_NoIPs(t *testing.T) {
	s := New()
	s.Add("api.example.com.", Record{})

	got, ok := s.Lookup("api.example.com.")
	if !ok {
		t.Fatal("expected hostname to be found")
	}
	if len(got.IPs) != 0 {
		t.Errorf("expected no IPs, got %v", got.IPs)
	}
}

func TestAdd_Overwrites(t *testing.T) {
	s := New()
	s.Add("api.example.com.", Record{IPs: []net.IP{net.ParseIP("100.64.0.1")}})
	s.Add("api.example.com.", Record{IPs: []net.IP{net.ParseIP("100.64.0.2")}})

	got, _ := s.Lookup("api.example.com.")
	if len(got.IPs) != 1 || !got.IPs[0].Equal(net.ParseIP("100.64.0.2")) {
		t.Errorf("expected overwritten IP, got %v", got.IPs)
	}
}

func TestAdd_CNames(t *testing.T) {
	s := New()
	s.Add("api.example.com.", Record{CNames: []string{"gateway.tailnet.ts.net."}})

	got, ok := s.Lookup("api.example.com.")
	if !ok {
		t.Fatal("expected hostname to be found")
	}
	if len(got.CNames) != 1 || got.CNames[0] != "gateway.tailnet.ts.net." {
		t.Errorf("got CNames %v, want [gateway.tailnet.ts.net.]", got.CNames)
	}
}

func TestRemove(t *testing.T) {
	s := New()
	s.Add("api.example.com.", Record{})
	s.Remove("api.example.com.")

	_, ok := s.Lookup("api.example.com.")
	if ok {
		t.Fatal("expected hostname to be absent after remove")
	}
}

func TestRemove_NonExistent(t *testing.T) {
	s := New()
	s.Remove("api.example.com.") // should not panic
}

func TestLookup_Missing(t *testing.T) {
	s := New()
	_, ok := s.Lookup("nope.example.com.")
	if ok {
		t.Fatal("expected hostname to be absent")
	}
}

func TestSubscribe_NotifiedOnAdd(t *testing.T) {
	s := New()
	ch := s.Subscribe()
	s.Add("api.example.com.", Record{})
	select {
	case <-ch:
	default:
		t.Fatal("expected notification on Add, got none")
	}
}

func TestSubscribe_NotifiedOnRemove(t *testing.T) {
	s := New()
	s.Add("api.example.com.", Record{})
	ch := s.Subscribe()
	s.Remove("api.example.com.")
	select {
	case <-ch:
	default:
		t.Fatal("expected notification on Remove, got none")
	}
}

func TestSubscribe_CoalescesRapidUpdates(t *testing.T) {
	s := New()
	ch := s.Subscribe()
	s.Add("a.example.com.", Record{})
	s.Add("b.example.com.", Record{})
	s.Add("c.example.com.", Record{})
	count := 0
	for {
		select {
		case <-ch:
			count++
		default:
			goto done
		}
	}
done:
	if count != 1 {
		t.Fatalf("expected 1 coalesced notification, got %d", count)
	}
}

func TestHostnames(t *testing.T) {
	s := New()
	s.Add("a.example.com.", Record{})
	s.Add("b.example.com.", Record{})

	got := s.Hostnames()
	if len(got) != 2 {
		t.Fatalf("expected 2 hostnames, got %d: %v", len(got), got)
	}
}

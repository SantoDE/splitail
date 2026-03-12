package dns

import (
	"context"
	"net"
	"testing"

	"github.com/coredns/coredns/pb"
	"github.com/miekg/dns"

	"github.com/santode/splitail/internal/store"
)

// fakeStore implements Store for testing.
type fakeStore struct {
	hosts map[string]store.Record
}

func (f *fakeStore) Lookup(hostname string) (store.Record, bool) {
	rec, ok := f.hosts[hostname]
	return rec, ok
}

func query(t *testing.T, srv *Server, name string, qtype uint16) *dns.Msg {
	t.Helper()
	q := new(dns.Msg)
	q.SetQuestion(name, qtype)
	packed, err := q.Pack()
	if err != nil {
		t.Fatalf("pack query: %v", err)
	}
	resp, err := srv.Query(context.Background(), &pb.DnsPacket{Msg: packed})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	reply := new(dns.Msg)
	if err := reply.Unpack(resp.Msg); err != nil {
		t.Fatalf("unpack reply: %v", err)
	}
	return reply
}

func TestQuery_NXDOMAIN(t *testing.T) {
	srv := New(&fakeStore{hosts: map[string]store.Record{}})
	reply := query(t, srv, "unknown.example.com.", dns.TypeA)
	if reply.Rcode != dns.RcodeNameError {
		t.Errorf("rcode = %d, want NXDOMAIN (%d)", reply.Rcode, dns.RcodeNameError)
	}
}

func TestQuery_KnownNoIPs(t *testing.T) {
	srv := New(&fakeStore{hosts: map[string]store.Record{
		"api.example.com.": {},
	}})
	reply := query(t, srv, "api.example.com.", dns.TypeA)
	if reply.Rcode != dns.RcodeSuccess {
		t.Errorf("rcode = %d, want NOERROR (%d)", reply.Rcode, dns.RcodeSuccess)
	}
	if len(reply.Answer) != 0 {
		t.Errorf("expected no answer records, got %d", len(reply.Answer))
	}
}

func TestQuery_ARecord(t *testing.T) {
	ip := net.ParseIP("100.64.0.1")
	srv := New(&fakeStore{hosts: map[string]store.Record{
		"api.example.com.": {IPs: []net.IP{ip}},
	}})
	reply := query(t, srv, "api.example.com.", dns.TypeA)
	if reply.Rcode != dns.RcodeSuccess {
		t.Fatalf("rcode = %d, want NOERROR", reply.Rcode)
	}
	if len(reply.Answer) != 1 {
		t.Fatalf("expected 1 answer, got %d", len(reply.Answer))
	}
	a, ok := reply.Answer[0].(*dns.A)
	if !ok {
		t.Fatalf("expected *dns.A, got %T", reply.Answer[0])
	}
	if !a.A.Equal(ip) {
		t.Errorf("A record = %v, want %v", a.A, ip)
	}
}

func TestQuery_AAAARecord(t *testing.T) {
	ip := net.ParseIP("fd7a:115c:a1e0::1")
	srv := New(&fakeStore{hosts: map[string]store.Record{
		"api.example.com.": {IPs: []net.IP{ip}},
	}})
	reply := query(t, srv, "api.example.com.", dns.TypeAAAA)
	if reply.Rcode != dns.RcodeSuccess {
		t.Fatalf("rcode = %d, want NOERROR", reply.Rcode)
	}
	if len(reply.Answer) != 1 {
		t.Fatalf("expected 1 answer, got %d", len(reply.Answer))
	}
	aaaa, ok := reply.Answer[0].(*dns.AAAA)
	if !ok {
		t.Fatalf("expected *dns.AAAA, got %T", reply.Answer[0])
	}
	if !aaaa.AAAA.Equal(ip) {
		t.Errorf("AAAA record = %v, want %v", aaaa.AAAA, ip)
	}
}

func TestQuery_WrongType(t *testing.T) {
	// IPv6-only host queried with A — NOERROR but no records.
	ip := net.ParseIP("fd7a:115c:a1e0::1")
	srv := New(&fakeStore{hosts: map[string]store.Record{
		"api.example.com.": {IPs: []net.IP{ip}},
	}})
	reply := query(t, srv, "api.example.com.", dns.TypeA)
	if reply.Rcode != dns.RcodeSuccess {
		t.Errorf("rcode = %d, want NOERROR", reply.Rcode)
	}
	if len(reply.Answer) != 0 {
		t.Errorf("expected no answer records, got %d", len(reply.Answer))
	}
}

func TestQuery_MixedIPs(t *testing.T) {
	ip4 := net.ParseIP("100.64.0.1")
	ip6 := net.ParseIP("fd7a:115c:a1e0::1")
	srv := New(&fakeStore{hosts: map[string]store.Record{
		"api.example.com.": {IPs: []net.IP{ip4, ip6}},
	}})

	replyA := query(t, srv, "api.example.com.", dns.TypeA)
	if len(replyA.Answer) != 1 {
		t.Errorf("A query: expected 1 answer, got %d", len(replyA.Answer))
	}

	replyAAAA := query(t, srv, "api.example.com.", dns.TypeAAAA)
	if len(replyAAAA.Answer) != 1 {
		t.Errorf("AAAA query: expected 1 answer, got %d", len(replyAAAA.Answer))
	}
}

func TestQuery_CNAME(t *testing.T) {
	srv := New(&fakeStore{hosts: map[string]store.Record{
		"api.example.com.": {CNames: []string{"gateway.tailnet.ts.net."}},
	}})
	// CNAME should be returned for any query type.
	for _, qtype := range []uint16{dns.TypeA, dns.TypeAAAA, dns.TypeCNAME} {
		reply := query(t, srv, "api.example.com.", qtype)
		if reply.Rcode != dns.RcodeSuccess {
			t.Errorf("qtype=%d: rcode = %d, want NOERROR", qtype, reply.Rcode)
		}
		if len(reply.Answer) != 1 {
			t.Fatalf("qtype=%d: expected 1 answer, got %d", qtype, len(reply.Answer))
		}
		cname, ok := reply.Answer[0].(*dns.CNAME)
		if !ok {
			t.Fatalf("qtype=%d: expected *dns.CNAME, got %T", qtype, reply.Answer[0])
		}
		if cname.Target != "gateway.tailnet.ts.net." {
			t.Errorf("qtype=%d: CNAME target = %q, want gateway.tailnet.ts.net.", qtype, cname.Target)
		}
	}
}

func TestQuery_CNameTakesPrecedenceOverIPs(t *testing.T) {
	ip := net.ParseIP("100.64.0.1")
	srv := New(&fakeStore{hosts: map[string]store.Record{
		"api.example.com.": {
			IPs:    []net.IP{ip},
			CNames: []string{"gateway.tailnet.ts.net."},
		},
	}})
	reply := query(t, srv, "api.example.com.", dns.TypeA)
	if len(reply.Answer) != 1 {
		t.Fatalf("expected 1 answer, got %d", len(reply.Answer))
	}
	if _, ok := reply.Answer[0].(*dns.CNAME); !ok {
		t.Errorf("expected CNAME, got %T", reply.Answer[0])
	}
}

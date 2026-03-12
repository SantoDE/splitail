package dns

import (
	"context"
	"log/slog"
	"strings"

	"github.com/coredns/coredns/pb"
	"github.com/miekg/dns"

	"github.com/santode/splitail/internal/store"
)

// Store is the interface the server depends on.
type Store interface {
	Lookup(hostname string) (store.Record, bool)
}

// Server implements the CoreDNS gRPC DnsService.
type Server struct {
	pb.UnimplementedDnsServiceServer
	store Store
}

func New(s Store) *Server {
	return &Server{store: s}
}

func (s *Server) Query(_ context.Context, req *pb.DnsPacket) (*pb.DnsPacket, error) {
	msg := new(dns.Msg)
	if err := msg.Unpack(req.Msg); err != nil {
		return nil, err
	}

	reply := new(dns.Msg)
	reply.SetReply(msg)

	if len(msg.Question) > 0 {
		q := msg.Question[0]
		name := strings.ToLower(q.Name) // already FQDN with trailing dot
		slog.Debug("dns query", "type", dns.TypeToString[q.Qtype], "name", name)
		if rec, ok := s.store.Lookup(name); ok {
			reply.Rcode = dns.RcodeSuccess
			// CNAME records take precedence — return them for any query type.
			for _, cname := range rec.CNames {
				reply.Answer = append(reply.Answer, &dns.CNAME{
					Hdr:    dns.RR_Header{Name: q.Name, Rrtype: dns.TypeCNAME, Class: dns.ClassINET, Ttl: 60},
					Target: cname,
				})
			}
			// A/AAAA records (only when no CNAMEs).
			if len(rec.CNames) == 0 {
				for _, ip := range rec.IPs {
					if ip4 := ip.To4(); ip4 != nil && q.Qtype == dns.TypeA {
						reply.Answer = append(reply.Answer, &dns.A{
							Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
							A:   ip4,
						})
					} else if ip.To4() == nil && q.Qtype == dns.TypeAAAA {
						reply.Answer = append(reply.Answer, &dns.AAAA{
							Hdr:  dns.RR_Header{Name: q.Name, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 60},
							AAAA: ip,
						})
					}
				}
			}
		} else {
			reply.Rcode = dns.RcodeNameError // NXDOMAIN
		}
		slog.Debug("dns reply", "type", dns.TypeToString[q.Qtype], "name", q.Name, "rcode", dns.RcodeToString[reply.Rcode], "answers", len(reply.Answer))
		for _, rr := range reply.Answer {
			slog.Debug("dns answer", "rr", rr.String())
		}
	}

	out, err := reply.Pack()
	if err != nil {
		return nil, err
	}
	return &pb.DnsPacket{Msg: out}, nil
}

// Ensure *store.Store satisfies Store at compile time.
var _ Store = (*store.Store)(nil)

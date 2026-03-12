package splitdns

import (
	"context"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/santode/splitail/internal/store"
)

const (
	deviceLookupRetries  = 10
	deviceLookupInterval = 5 * time.Second
)

// HostnameSource can return all currently known hostnames/records and notifies
// via a channel when the set changes.
type HostnameSource interface {
	Hostnames() []string
	Records() map[string]store.Record
	Add(hostname string, rec store.Record)
	Subscribe() <-chan struct{}
}

// TailscaleClient syncs split DNS state with the Tailscale API.
type TailscaleClient interface {
	DeviceIP(ctx context.Context, deviceName string) (net.IP, error)
	ResolveHostname(ctx context.Context, fqdn string) (net.IP, error)
	SyncSplitDNS(ctx context.Context, nameserverIP net.IP, hostnames []string) error
}

// Syncer watches a HostnameSource and keeps Tailscale split DNS in sync.
type Syncer struct {
	store      HostnameSource
	ts         TailscaleClient
	deviceName string
}

func New(store HostnameSource, ts TailscaleClient, deviceName string) *Syncer {
	return &Syncer{store: store, ts: ts, deviceName: deviceName}
}

// Run blocks until ctx is cancelled. It syncs immediately on start and then
// on every store change.
func (s *Syncer) Run(ctx context.Context) {
	ch := s.store.Subscribe()
	s.sync(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ch:
			s.sync(ctx)
		}
	}
}

func (s *Syncer) sync(ctx context.Context) {
	ip, err := s.resolveDeviceIP(ctx)
	if err != nil {
		slog.Error("splitdns: device not found after retries, giving up", "device", s.deviceName, "retries", deviceLookupRetries, "err", err)
		os.Exit(1)
	}

	s.resolveCNames(ctx)

	// Only sync hostnames that have something to answer with.
	var hostnames []string
	for h, rec := range s.store.Records() {
		if len(rec.IPs) > 0 || len(rec.CNames) > 0 {
			hostnames = append(hostnames, h)
		} else {
			slog.Debug("splitdns: skipping hostname — no IPs or CNames", "hostname", h)
		}
	}
	if err := s.ts.SyncSplitDNS(ctx, ip, hostnames); err != nil {
		slog.Warn("splitdns: sync failed", "err", err)
		return
	}
	slog.Debug("splitdns: synced", "hostnames", len(hostnames), "nameserver", ip)
}

// resolveCNames looks for store entries that only have CNames and tries to
// resolve them to IPs via the Tailscale device list, updating the store entry.
func (s *Syncer) resolveCNames(ctx context.Context) {
	for hostname, rec := range s.store.Records() {
		if len(rec.CNames) == 0 || len(rec.IPs) > 0 {
			continue
		}
		var ips []net.IP
		for _, cname := range rec.CNames {
			ip, err := s.ts.ResolveHostname(ctx, cname)
			if err != nil {
				slog.Warn("splitdns: resolve cname failed", "cname", cname, "hostname", hostname, "err", err)
				continue
			}
			slog.Debug("splitdns: resolved cname", "cname", cname, "ip", ip)
			ips = append(ips, ip)
		}
		if len(ips) > 0 {
			s.store.Add(hostname, store.Record{IPs: ips})
		}
	}
}

// resolveDeviceIP retries the device lookup up to deviceLookupRetries times,
// waiting deviceLookupInterval between attempts.
func (s *Syncer) resolveDeviceIP(ctx context.Context) (net.IP, error) {
	var err error
	for attempt := 1; attempt <= deviceLookupRetries; attempt++ {
		var ip net.IP
		ip, err = s.ts.DeviceIP(ctx, s.deviceName)
		if err == nil {
			return ip, nil
		}
		if attempt < deviceLookupRetries {
			slog.Warn("splitdns: device not found, retrying", "device", s.deviceName, "attempt", attempt, "max", deviceLookupRetries, "retry_in", deviceLookupInterval)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(deviceLookupInterval):
			}
		}
	}
	return nil, err
}

package tailscale

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strings"

	tsclient "github.com/tailscale/tailscale-client-go/v2"
)

// Client wraps the Tailscale API client with the operations splitail needs.
type Client struct {
	ts *tsclient.Client
}

// New creates a Client authenticated with the given API key.
func New(apiKey string) *Client {
	return &Client{
		ts: &tsclient.Client{
			Tailnet: "-",
			APIKey:  apiKey,
		},
	}
}

// NewOAuth creates a Client authenticated via OAuth client credentials.
// Token refresh is handled automatically.
func NewOAuth(clientID, clientSecret string) *Client {
	oauthHTTP := tsclient.OAuthConfig{
		ClientID:     clientID,
		ClientSecret: clientSecret,
	}.HTTPClient()
	return &Client{
		ts: &tsclient.Client{
			Tailnet: "-",
			HTTP:    oauthHTTP,
		},
	}
}

// DeviceIP returns the first Tailscale IP of the device whose name or hostname
// contains deviceName (case-insensitive substring match).
func (c *Client) DeviceIP(ctx context.Context, deviceName string) (net.IP, error) {
	devices, err := c.ts.Devices().List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	lower := strings.ToLower(deviceName)
	slog.Debug("tailscale: looking for device", "device", deviceName, "total", len(devices))
	for _, d := range devices {
		slog.Debug("tailscale: device", "name", d.Name, "hostname", d.Hostname, "addresses", d.Addresses)
		// Strip domain suffix from name (e.g. "coredns.tailXXX.ts.net" → "coredns")
		shortName := strings.ToLower(strings.SplitN(d.Name, ".", 2)[0])
		if shortName == lower || strings.ToLower(d.Hostname) == lower {
			for _, addr := range d.Addresses {
				if ip := net.ParseIP(addr); ip != nil {
					slog.Debug("tailscale: matched device", "name", d.Name, "ip", ip)
					return ip, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("device %q not found", deviceName)
}

// ResolveHostname returns the first Tailscale IP of the device matching the
// given FQDN (e.g. "internal-gateway.tailb380f.ts.net.").
func (c *Client) ResolveHostname(ctx context.Context, fqdn string) (net.IP, error) {
	devices, err := c.ts.Devices().List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	// Normalise: lowercase, strip trailing dot.
	target := strings.ToLower(strings.TrimSuffix(fqdn, "."))
	for _, d := range devices {
		if strings.ToLower(strings.TrimSuffix(d.Name, ".")) == target {
			for _, addr := range d.Addresses {
				if ip := net.ParseIP(addr); ip != nil {
					return ip, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("hostname %q not found", fqdn)
}

// SyncSplitDNS reads the current split DNS config and updates only the routes
// managed by splitail (identified as routes pointing solely to nameserverIP).
// Hostnames no longer in the provided set are removed; new ones are added.
func (c *Client) SyncSplitDNS(ctx context.Context, nameserverIP net.IP, hostnames []string) error {
	current, err := c.ts.DNS().SplitDNS(ctx)
	if err != nil {
		return fmt.Errorf("get split dns: %w", err)
	}

	nsAddr := nameserverIP.String()
	desired := make(map[string]struct{}, len(hostnames))
	for _, h := range hostnames {
		desired[strings.TrimSuffix(h, ".")] = struct{}{}
	}

	// Build the update: start from current, remove stale managed routes, add desired.
	update := make(tsclient.SplitDNSRequest, len(current))
	for k, v := range current {
		update[k] = v
	}

	// Remove routes we previously managed that are no longer desired.
	for route, resolvers := range current {
		if isManagedRoute(resolvers, nsAddr) {
			if _, keep := desired[route]; !keep {
				update[route] = nil // nil = delete in UpdateSplitDNS
			}
		}
	}

	// Add/update desired hostnames.
	for h := range desired {
		update[h] = []string{nsAddr}
	}

	if _, err := c.ts.DNS().UpdateSplitDNS(ctx, update); err != nil {
		return fmt.Errorf("update split dns: %w", err)
	}
	return nil
}

// isManagedRoute returns true when the resolver list is exactly one entry
// matching nameserverAddr — our marker for splitail-owned routes.
func isManagedRoute(resolvers []string, nameserverAddr string) bool {
	return len(resolvers) == 1 && resolvers[0] == nameserverAddr
}

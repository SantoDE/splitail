package k8s

import (
	"context"
	"log/slog"
	"net"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	networkingv1 "k8s.io/api/networking/v1"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	"github.com/santode/splitail/internal/store"
)

// HostnameStore is the interface watchers use to report discovered hostnames.
type HostnameStore interface {
	Add(hostname string, rec store.Record)
	Remove(hostname string)
}

// WatchIngresses watches all Ingress resources and notifies store of changes.
// Blocks until ctx is cancelled.
func WatchIngresses(ctx context.Context, client Client, s HostnameStore) {
	for {
		if ctx.Err() != nil {
			return
		}
		watcher, err := client.WatchIngresses(ctx, metav1.ListOptions{})
		if err != nil {
			slog.Warn("ingress watch error, retrying", "err", err)
			continue
		}
		slog.Debug("watching Ingress resources")
		processIngressEvents(ctx, watcher, s)
		slog.Debug("ingress watch channel closed, restarting")
	}
}

func processIngressEvents(ctx context.Context, watcher watch.Interface, s HostnameStore) {
	for {
		select {
		case <-ctx.Done():
			watcher.Stop()
			return
		case event, ok := <-watcher.ResultChan():
			if !ok {
				return
			}
			ing, ok := event.Object.(*networkingv1.Ingress)
			if !ok {
				continue
			}
			for _, rule := range ing.Spec.Rules {
				if rule.Host == "" {
					continue
				}
				h := fqdn(rule.Host)
				switch event.Type {
				case watch.Added, watch.Modified:
					s.Add(h, store.Record{})
					slog.Debug("ingress add", "hostname", h)
				case watch.Deleted:
					s.Remove(h)
					slog.Debug("ingress remove", "hostname", h)
				}
			}
		}
	}
}

// WatchHTTPRoutes watches all HTTPRoute resources and notifies store of changes.
// Blocks until ctx is cancelled.
func WatchHTTPRoutes(ctx context.Context, client Client, s HostnameStore) {
	for {
		if ctx.Err() != nil {
			return
		}
		watcher, err := client.WatchHTTPRoutes(ctx, metav1.ListOptions{})
		if err != nil {
			slog.Warn("httproute watch error, retrying", "err", err)
			continue
		}
		slog.Debug("watching HTTPRoute resources")
		processHTTPRouteEvents(ctx, client, watcher, s)
		slog.Debug("httproute watch channel closed, restarting")
	}
}

func processHTTPRouteEvents(ctx context.Context, client Client, watcher watch.Interface, s HostnameStore) {
	for {
		select {
		case <-ctx.Done():
			watcher.Stop()
			return
		case event, ok := <-watcher.ResultChan():
			if !ok {
				return
			}
			route, ok := event.Object.(*gatewayv1.HTTPRoute)
			if !ok {
				continue
			}
			for _, hostname := range route.Spec.Hostnames {
				h := fqdn(string(hostname))
				switch event.Type {
				case watch.Added, watch.Modified:
					rec := gatewayRecord(ctx, client, route)
					s.Add(h, rec)
					slog.Debug("httproute add", "hostname", h, "ips", rec.IPs, "cnames", rec.CNames)
				case watch.Deleted:
					s.Remove(h)
					slog.Debug("httproute remove", "hostname", h)
				}
			}
		}
	}
}

// gatewayRecord returns a store.Record from spec.addresses of the first
// resolvable parentRef Gateway. IP-type addresses become A/AAAA records;
// Hostname-type addresses become CNAME targets.
func gatewayRecord(ctx context.Context, client Client, route *gatewayv1.HTTPRoute) store.Record {
	for _, ref := range route.Spec.ParentRefs {
		if ref.Kind != nil && *ref.Kind != "Gateway" {
			continue
		}
		ns := route.Namespace
		if ref.Namespace != nil && *ref.Namespace != "" {
			ns = string(*ref.Namespace)
		}
		gw, err := client.GetGateway(ctx, ns, string(ref.Name))
		if err != nil {
			slog.Warn("httproute: get gateway failed", "route", route.Namespace+"/"+route.Name, "gateway", ns+"/"+string(ref.Name), "err", err)
			continue
		}
		var rec store.Record
		for _, addr := range gw.Spec.Addresses {
			switch {
			case addr.Type == nil || *addr.Type == gatewayv1.IPAddressType:
				if ip := net.ParseIP(addr.Value); ip != nil {
					rec.IPs = append(rec.IPs, ip)
				}
			case *addr.Type == gatewayv1.HostnameAddressType:
				rec.CNames = append(rec.CNames, fqdn(addr.Value))
			}
		}
		return rec
	}
	return store.Record{}
}

func fqdn(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if !strings.HasSuffix(h, ".") {
		h += "."
	}
	return h
}

package k8s

import (
	"context"
	"net"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	"github.com/santode/splitail/internal/store"
)

// fakeClient implements Client using pre-configured watchers.
type fakeClient struct {
	ingressWatcher   watch.Interface
	httpRouteWatcher watch.Interface
	ingressErr       error
	httpRouteErr     error
	gateways         map[string]*gatewayv1.Gateway
}

func (f *fakeClient) WatchIngresses(_ context.Context, _ metav1.ListOptions) (watch.Interface, error) {
	return f.ingressWatcher, f.ingressErr
}

func (f *fakeClient) WatchHTTPRoutes(_ context.Context, _ metav1.ListOptions) (watch.Interface, error) {
	return f.httpRouteWatcher, f.httpRouteErr
}

func (f *fakeClient) GetGateway(_ context.Context, namespace, name string) (*gatewayv1.Gateway, error) {
	key := namespace + "/" + name
	if gw, ok := f.gateways[key]; ok {
		return gw, nil
	}
	return &gatewayv1.Gateway{}, nil
}

// fakeStore records Add/Remove calls.
type fakeStore struct {
	added   []string
	removed []string
	recs    map[string]store.Record
}

func (s *fakeStore) Add(h string, rec store.Record) {
	s.added = append(s.added, h)
	if s.recs == nil {
		s.recs = make(map[string]store.Record)
	}
	s.recs[h] = rec
}
func (s *fakeStore) Remove(h string) { s.removed = append(s.removed, h) }

func TestWatchIngresses_AddedModifiedDeleted(t *testing.T) {
	ing := loadIngress(t, "testdata/ingress.yaml")

	fw := watch.NewFake()
	client := &fakeClient{ingressWatcher: fw}
	st := &fakeStore{}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		WatchIngresses(ctx, client, st)
	}()

	fw.Add(ing)
	fw.Modify(ing)
	fw.Delete(ing)

	time.Sleep(50 * time.Millisecond)
	cancel()
	fw.Stop()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("WatchIngresses did not return after ctx cancel")
	}

	for _, want := range []string{"foo.example.com.", "bar.example.com."} {
		if !contains(st.added, want) {
			t.Errorf("expected %q in added %v", want, st.added)
		}
	}
	for _, want := range []string{"foo.example.com.", "bar.example.com."} {
		if !contains(st.removed, want) {
			t.Errorf("expected %q in removed %v", want, st.removed)
		}
	}
}

func TestWatchIngresses_EmptyHostSkipped(t *testing.T) {
	ing := loadIngress(t, "testdata/ingress_empty_host.yaml")

	fw := watch.NewFake()
	client := &fakeClient{ingressWatcher: fw}
	st := &fakeStore{}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go WatchIngresses(ctx, client, st)

	fw.Add(ing)

	time.Sleep(50 * time.Millisecond)
	cancel()

	if len(st.added) != 0 {
		t.Errorf("expected no additions for empty host, got %v", st.added)
	}
}

func TestWatchHTTPRoutes_AddedDeleted(t *testing.T) {
	route := loadHTTPRoute(t, "testdata/httproute.yaml")

	fw := watch.NewFake()
	client := &fakeClient{httpRouteWatcher: fw}
	st := &fakeStore{}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		WatchHTTPRoutes(ctx, client, st)
	}()

	fw.Add(route)
	fw.Delete(route)

	time.Sleep(50 * time.Millisecond)
	cancel()
	fw.Stop()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("WatchHTTPRoutes did not return after ctx cancel")
	}

	for _, want := range []string{"api.example.com.", "www.example.com."} {
		if !contains(st.added, want) {
			t.Errorf("expected %q in added %v", want, st.added)
		}
	}
	for _, want := range []string{"api.example.com.", "www.example.com."} {
		if !contains(st.removed, want) {
			t.Errorf("expected %q in removed %v", want, st.removed)
		}
	}
}

func TestWatchHTTPRoutes_GatewayIPs(t *testing.T) {
	route := loadHTTPRoute(t, "testdata/httproute_with_gateway.yaml")
	gw := loadGateway(t, "testdata/gateway.yaml")

	fw := watch.NewFake()
	client := &fakeClient{
		httpRouteWatcher: fw,
		gateways:         map[string]*gatewayv1.Gateway{"default/test-gateway": gw},
	}
	st := &fakeStore{}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go WatchHTTPRoutes(ctx, client, st)

	fw.Add(route)

	time.Sleep(50 * time.Millisecond)
	cancel()

	rec := st.recs["api.example.com."]
	if len(rec.IPs) == 0 {
		t.Fatal("expected IPs for api.example.com., got none")
	}
	wantIP := net.ParseIP("100.64.0.1")
	found := false
	for _, ip := range rec.IPs {
		if ip.Equal(wantIP) {
			found = true
		}
	}
	if !found {
		t.Errorf("expected IP 100.64.0.1 in %v", rec.IPs)
	}
}

func TestWatchHTTPRoutes_GatewayCName(t *testing.T) {
	route := loadHTTPRoute(t, "testdata/httproute_with_gateway.yaml")
	gw := loadGateway(t, "testdata/gateway_hostname.yaml")

	fw := watch.NewFake()
	client := &fakeClient{
		httpRouteWatcher: fw,
		gateways:         map[string]*gatewayv1.Gateway{"default/test-gateway": gw},
	}
	st := &fakeStore{}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go WatchHTTPRoutes(ctx, client, st)

	fw.Add(route)

	time.Sleep(50 * time.Millisecond)
	cancel()

	rec := st.recs["api.example.com."]
	if len(rec.CNames) == 0 {
		t.Fatal("expected CNames for api.example.com., got none")
	}
	if rec.CNames[0] != "gateway.tailnet.ts.net." {
		t.Errorf("expected CName gateway.tailnet.ts.net., got %q", rec.CNames[0])
	}
	if len(rec.IPs) != 0 {
		t.Errorf("expected no IPs, got %v", rec.IPs)
	}
}

func TestFQDN(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"example.com", "example.com."},
		{"example.com.", "example.com."},
		{"EXAMPLE.COM", "example.com."},
		{"  example.com  ", "example.com."},
	}
	for _, c := range cases {
		if got := fqdn(c.in); got != c.want {
			t.Errorf("fqdn(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func contains(ss []string, s string) bool {
	for _, v := range ss {
		if v == s {
			return true
		}
	}
	return false
}

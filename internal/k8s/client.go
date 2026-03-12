package k8s

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
	gatewayclient "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"
)

// Client is the interface the watchers depend on. It can be replaced with a
// fake in tests.
type Client interface {
	WatchIngresses(ctx context.Context, opts metav1.ListOptions) (watch.Interface, error)
	WatchHTTPRoutes(ctx context.Context, opts metav1.ListOptions) (watch.Interface, error)
	GetGateway(ctx context.Context, namespace, name string) (*gatewayv1.Gateway, error)
}

type realClient struct {
	kc  kubernetes.Interface
	gwc gatewayclient.Interface
}

// NewClient returns a Client backed by real Kubernetes API clients.
func NewClient(kc kubernetes.Interface, gwc gatewayclient.Interface) Client {
	return &realClient{kc: kc, gwc: gwc}
}

func (c *realClient) WatchIngresses(ctx context.Context, opts metav1.ListOptions) (watch.Interface, error) {
	return c.kc.NetworkingV1().Ingresses("").Watch(ctx, opts)
}

func (c *realClient) WatchHTTPRoutes(ctx context.Context, opts metav1.ListOptions) (watch.Interface, error) {
	return c.gwc.GatewayV1().HTTPRoutes("").Watch(ctx, opts)
}

func (c *realClient) GetGateway(ctx context.Context, namespace, name string) (*gatewayv1.Gateway, error) {
	return c.gwc.GatewayV1().Gateways(namespace).Get(ctx, name, metav1.GetOptions{})
}

package k8s

import (
	"os"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	clientscheme "k8s.io/client-go/kubernetes/scheme"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
	gatewayscheme "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned/scheme"
)

var testScheme *runtime.Scheme
var testDecoder runtime.Decoder

func init() {
	testScheme = runtime.NewScheme()
	_ = clientscheme.AddToScheme(testScheme)
	_ = gatewayscheme.AddToScheme(testScheme)
	testDecoder = serializer.NewCodecFactory(testScheme).UniversalDeserializer()
}

func loadIngress(t *testing.T, path string) *networkingv1.Ingress {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	obj, _, err := testDecoder.Decode(data, nil, nil)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	ing, ok := obj.(*networkingv1.Ingress)
	if !ok {
		t.Fatalf("%s: expected Ingress, got %T", path, obj)
	}
	return ing
}

func loadHTTPRoute(t *testing.T, path string) *gatewayv1.HTTPRoute {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	obj, _, err := testDecoder.Decode(data, nil, nil)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	route, ok := obj.(*gatewayv1.HTTPRoute)
	if !ok {
		t.Fatalf("%s: expected HTTPRoute, got %T", path, obj)
	}
	return route
}

func loadGateway(t *testing.T, path string) *gatewayv1.Gateway {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	obj, _, err := testDecoder.Decode(data, nil, nil)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	gw, ok := obj.(*gatewayv1.Gateway)
	if !ok {
		t.Fatalf("%s: expected Gateway, got %T", path, obj)
	}
	return gw
}

package k8s

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// ReadOAuthSecret reads a Tailscale operator OAuth secret and returns the
// client_id and client_secret values.
func ReadOAuthSecret(ctx context.Context, kc kubernetes.Interface, namespace, name string) (clientID, clientSecret string, err error) {
	secret, err := kc.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", "", fmt.Errorf("get secret %s/%s: %w", namespace, name, err)
	}
	clientID = string(secret.Data["client_id"])
	clientSecret = string(secret.Data["client_secret"])
	if clientID == "" || clientSecret == "" {
		return "", "", fmt.Errorf("secret %s/%s missing client_id or client_secret", namespace, name)
	}
	return clientID, clientSecret, nil
}

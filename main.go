package main

import (
	"context"
	"flag"
	"log/slog"
	"net"
	"os"

	"github.com/coredns/coredns/pb"
	"google.golang.org/grpc"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	gatewayclient "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"

	dnsserver "github.com/santode/splitail/internal/dns"
	k8swatcher "github.com/santode/splitail/internal/k8s"
	"github.com/santode/splitail/internal/splitdns"
	hoststore "github.com/santode/splitail/internal/store"
	tsclient "github.com/santode/splitail/internal/tailscale"
)

var (
	listen    = flag.String("listen", ":5053", "gRPC listen address")
	tsDevice  = flag.String("coredns-device", "coredns", "Tailscale device name to use as split DNS nameserver")
	logLevel  = flag.String("log-level", "error", "Log level: debug, info, warn, error")

	// Explicit API key (optional — takes precedence over OAuth).
	tsAPIKey = flag.String("tailscale-api-key", "", "Tailscale API key (mutually exclusive with OAuth)")

	// OAuth via operator secret (used when --tailscale-api-key is not set).
	tsOAuthSecret   = flag.String("tailscale-oauth-secret", "operator-oauth", "Kubernetes secret name containing OAuth client_id and client_secret")
	tsOAuthSecretNS = flag.String("tailscale-oauth-secret-namespace", "tailscale", "Namespace of the OAuth secret")
)

func main() {
	flag.Parse()

	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(*logLevel)); err != nil {
		lvl = slog.LevelError
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})))

	cfg, err := rest.InClusterConfig()
	if err != nil {
		slog.Error("in-cluster config", "err", err)
		os.Exit(1)
	}

	kc, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		slog.Error("kubernetes client", "err", err)
		os.Exit(1)
	}

	gwc, err := gatewayclient.NewForConfig(cfg)
	if err != nil {
		slog.Error("gateway-api client", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()

	var ts *tsclient.Client
	if *tsAPIKey != "" {
		ts = tsclient.New(*tsAPIKey)
		slog.Debug("tailscale: using API key authentication")
	} else {
		clientID, clientSecret, err := k8swatcher.ReadOAuthSecret(ctx, kc, *tsOAuthSecretNS, *tsOAuthSecret)
		if err != nil {
			slog.Error("tailscale oauth secret", "err", err)
			os.Exit(1)
		}
		ts = tsclient.NewOAuth(clientID, clientSecret)
		slog.Debug("tailscale: using OAuth", "secret", *tsOAuthSecretNS+"/"+*tsOAuthSecret)
	}

	store := hoststore.New()
	client := k8swatcher.NewClient(kc, gwc)

	go k8swatcher.WatchIngresses(ctx, client, store)
	go k8swatcher.WatchHTTPRoutes(ctx, client, store)

	syncer := splitdns.New(store, ts, *tsDevice)
	go syncer.Run(ctx)

	lis, err := net.Listen("tcp", *listen)
	if err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}
	s := grpc.NewServer()
	pb.RegisterDnsServiceServer(s, dnsserver.New(store))
	slog.Debug("splitail gRPC server listening", "addr", *listen)
	if err := s.Serve(lis); err != nil {
		slog.Error("serve", "err", err)
		os.Exit(1)
	}
}

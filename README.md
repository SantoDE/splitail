# splitail

splitail bridges Kubernetes and Tailscale Split DNS. It watches your cluster for Ingress and HTTPRoute resources, collects their hostnames, and keeps Tailscale's Split DNS configuration in sync so those hostnames resolve correctly inside your tailnet without any manual DNS management.

## How it works

splitail runs as a sidecar next to CoreDNS in a single pod. CoreDNS handles DNS queries from Tailscale clients and forwards them to splitail over gRPC (using the CoreDNS `grpc` plugin). splitail answers those queries with records it has discovered from the cluster, and it also tells Tailscale which domains to route through this nameserver via the Split DNS API.

```
Tailscale client
      │  DNS query
      ▼
  CoreDNS (:53)
      │  gRPC
      ▼
  splitail (:5053)
```

When a Gateway has an IP address in `spec.addresses`, splitail returns A/AAAA records for the routes attached to it. When the address is a hostname, splitail resolves it to an IP via the Tailscale device list and stores that IP, so DNS queries always get an A/AAAA answer regardless of how the Gateway address was originally expressed. Ingress hostnames are registered in Split DNS but return no DNS answer (the assumption being something else handles those).

## Requirements

- Kubernetes cluster with in-cluster access
- Tailscale operator already installed (splitail reuses the `operator-oauth` secret by default)
- `gateway.networking.k8s.io` CRDs if you use HTTPRoute/Gateway resources
- The CoreDNS pod exposed on Tailscale (the Helm chart handles this via the `tailscale.com/expose` annotation)

## Install

```sh
helm install splitail ./helm/splitail
```

The default namespace is `tailscale`, which is where the operator secret lives. You can override values:

```sh
helm install splitail ./helm/splitail \
  --set tailscale.coreDNSDevice=coredns \
  --set splitail.image.tag=<your-tag>
```

### Auth

By default splitail reads OAuth credentials from the `operator-oauth` secret in the `tailscale` namespace, the same one the Tailscale operator uses. You can also pass an API key directly:

```sh
helm install splitail ./helm/splitail \
  --set tailscale.apiKey=tskey-api-...
```

## Build

Uses [ko](https://ko.build):

```sh
make build                          # build and push to docker.io/santode/splitail
KO_DOCKER_REPO=your-repo make build # push elsewhere
make test                           # run unit tests
```

## Known limitations / TODO

- Ingress resources are not fully handled yet. Hostnames are registered in Split DNS but no DNS records are returned for them, so resolution will fail.
- No metrics or health endpoint.

## Configuration

| Flag | Default | Description |
|------|---------|-------------|
| `--listen` | `:5053` | gRPC listen address |
| `--coredns-device` | `coredns` | Tailscale device name used as the Split DNS nameserver |
| `--tailscale-api-key` | | API key auth (takes precedence over OAuth) |
| `--tailscale-oauth-secret` | `operator-oauth` | Kubernetes secret with OAuth credentials |
| `--tailscale-oauth-secret-namespace` | `tailscale` | Namespace of the OAuth secret |
| `--log-level` | `error` | `debug`, `info`, `warn`, or `error` |

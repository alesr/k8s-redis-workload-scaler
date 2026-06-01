# k8s-redis-workload-scaler

Kubernetes operator that scales a Deployment from **Redis Stream consumer-group backlog** (pending + lag), using scaling logic in [`autoscaler-engine`](https://github.com/alesr/autoscaler-engine).

## What it does

- Watches `RedisStreamScaler` CRs and the target `Deployment`
- Reads backlog via Redis `XINFO GROUPS`
- Sets `Deployment.spec.replicas` with min/max, `tasksPerPod`, and scale-down cooldown after scale-up
- **Leader election** enabled by default (single active reconciler)

## Project layout

```
api/v1alpha1/          CRD types (+ kubebuilder markers)
internal/controller/   Reconciler and Redis/Deployment adapters
cmd/main.go            Manager entrypoint
config/                Kustomize (CRD, RBAC, manager, default bundle)
docs/deploy.md         Deploy to k3s (Raspberry Pi)
hack/boilerplate.go.txt  License header for make generate
```

## Development

```bash
make manifests generate   # after API marker changes
make test
make lint
```

## Deploy

```bash
export IMG=<registry>/k8s-redis-workload-scaler:<tag>
make docker-build-arm64 IMG=$IMG
make deploy IMG=$IMG
```

**Raspberry Pi without a registry:**

```bash
export KUBECONFIG=/path/to/kubeconfig.yaml
make deploy-pi-local
# Optional: PI_SSH_HOST=rbpi PI_SSH_KEY=$HOME/.../alesrpi
```

**Pi via GHCR:** `make deploy-pi-ghcr PI_IMG=ghcr.io/alesr/k8s-redis-workload-scaler:<tag>`

Run `make help` for all targets. Details: [docs/deploy.md](docs/deploy.md).

## RedisStreamScaler example

```yaml
spec:
  scaleTargetRef: worker-deployment
  redisAddr: redis.default.svc.cluster.local:6379
  streamName: events
  groupName: workers
  minReplicas: 1
  maxReplicas: 5
  tasksPerPod: 10
  cooldownPeriod: 30s
  pollInterval: 5s
```

Do **not** attach HPA to the same Deployment.

## CI

| Workflow | Purpose |
|----------|---------|
| `test.yml` | Unit tests |
| `lint.yml` | golangci-lint |
| `deploy.yaml` | `main` → arm64 + `make deploy` via Tailscale |

## License

Apache License 2.0. See [LICENSE](LICENSE).

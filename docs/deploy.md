# Deploy to k3s (Raspberry Pi)

The Pi runs **linux/arm64**. Deploy with Kustomize: `make deploy` applies `config/default`.

## Prerequisites

- `kubectl` and kubeconfig for the cluster
- Docker
- SSH to the Pi for local image import (`PI_SSH_HOST`, optional `PI_SSH_KEY`)

```bash
export KUBECONFIG=/path/to/kubeconfig.yaml   # e.g. alesrpi-lab-iac/kubeconfig.yaml
kubectl get nodes -o wide
```

Configure SSH (example `~/.ssh/config`):

```
Host rbpi
    HostName 192.168.1.67
    User alessandro
    IdentityFile /path/to/alesrpi-lab-iac/alesrpi
```

## Quick deploy (Makefile)

From the repo root:

```bash
export KUBECONFIG=/path/to/kubeconfig.yaml

# Build arm64, import into k3s via SSH, apply manifests (no registry)
make deploy-pi-local

# Or push to GHCR then deploy (needs docker login ghcr.io)
make deploy-pi-ghcr PI_IMG=ghcr.io/alesr/k8s-redis-workload-scaler:manual-$(date +%Y%m%d)
```

Override defaults:

| Variable | Default | Purpose |
|----------|---------|---------|
| `PI_IMG` | `k8s-redis-workload-scaler:manual-<timestamp>` | Image tag for Pi targets |
| `PI_SSH_HOST` | `rbpi` | SSH host (`ssh` config or `user@ip`) |
| `PI_SSH_KEY` | _(empty)_ | `-i` key path; omit if using `~/.ssh/config` |
| `DOCKER_PLATFORM` | `linux/arm64` | `docker build --platform` |

fish users run the same `make` commands.

After deploy, optionally revert the image pin in git:

```bash
git checkout -- config/manager/kustomization.yaml
```

## Step-by-step (equivalent to deploy-pi-local)

```bash
export KUBECONFIG=/path/to/kubeconfig.yaml
export IMG=k8s-redis-workload-scaler:manual-$(date +%Y%m%d)

make docker-build-arm64 IMG=$IMG
make pi-import-image IMG=$IMG PI_SSH_HOST=rbpi PI_SSH_KEY=$HOME/path/to/alesrpi
make deploy IMG=$IMG
make deploy-verify
```

## Undeploy

```bash
make undeploy
```

## Demo workload

Use **FQDN** for Redis when the operator runs in `k8s-redis-workload-scaler-system`:

```bash
kubectl apply -f config/samples/worker-deployment.yaml
kubectl apply -f config/samples/autoscaling_v1alpha1_redisstreamscaler.yaml
```

Load: `XADD` on stream `events` (group `workers`). Trim: `XTRIM events MAXLEN 0` to scale down after cooldown.

## GitHub Actions

On push to `main`: Tailscale → `make deploy` with `ghcr.io/<repo>:<sha>` (arm64). See [`.github/workflows/deploy.yaml`](../.github/workflows/deploy.yaml).

## Troubleshooting

| Symptom | Fix |
|---------|-----|
| `Degraded` / `no such host` for `redis` | `redis.<namespace>.svc.cluster.local:6379` |
| Manager `ImagePullBackOff` | arm64 image on Pi; GHCR pull secret if private |
| Worker `ImagePullBackOff` | Use a real image (sample: `busybox:1.36`) |
| SSH import fails | Check `PI_SSH_HOST` / `PI_SSH_KEY` or `~/.ssh/config` |

# nereida — local multi-cluster Kubernetes client

nereida is a Kubernetes desktop client that runs locally to troubleshoot
multiple clusters in one window.

See resources across clusters in unified tables, tail logs from every pod in
a workload at once, inspect crash history, open terminals, and diagnose
incidents with an optional read-only AI assistant. No accounts, telemetry, or
nereida-hosted backend.

![nereida demo](docs/demo.gif)

[Full-quality video](docs/demo.mp4)

![Pods across two clusters in one table](docs/pods-view.png)

Early-stage, but already usable. Open source (Apache-2.0) — if it's useful to
you, please star it.

## Features

- **One view across clusters.** Pick any set of kubeconfig contexts and see
  their resources in unified tables, with every row tagged by cluster.
- **One log stream for a workload.** Merge logs from every pod behind a
  Deployment, StatefulSet/DaemonSet, or label selector, with follow, tail/since,
  timestamps, and previous/init/ephemeral container support.
- **Crash context where you need it.** Recovered pods show their previous
  termination beside the restart count (for example, `3 · OOMKilled (5m
  ago)`), while nodes surface active memory, disk, and PID pressure.

Resource views cover Pods, Deployments, StatefulSets, DaemonSets, Jobs,
CronJobs, Services, Ingresses, ConfigMaps, PVCs, HPAs, Events, Nodes, and
Secrets. Secret values stay redacted until you hit Reveal, and AI tools only
return redacted values. Pod and node tables also show CPU and memory usage when
Metrics Server is available.

![Events merged across clusters](docs/events-view.png)

### Operations

- Native Keycloak SAML SSO login for AWS/EKS — discovers your accessible
  clusters and roles, then writes credentials and kubeconfig entries directly.
  No `saml2aws` or AWS CLI required.

  ![Connect AWS dialog](docs/aws-connect.png)

- Exec into a container with a real terminal; port-forward with a panel of
  open tunnels.
- Lifecycle actions — scale, rollout restart/pause/resume, rollback, delete,
  CronJob trigger/suspend/resume, node cordon/uncordon/drain. Each asks for
  confirmation, and actions on existing resources are pinned to the resource
  UID, so a name reuse between refresh and click can't hit the wrong object.
- Per-resource detail view with cleaned-up YAML; edit/apply and
  create-from-skeleton, both behind a confirmation diff.
- View, contexts, and namespace selections survive restarts.

![Pod detail view](docs/pod-detail.png)

### AI

- Optional AI assistant for diagnosing clusters, plus a standalone read-only
  [MCP server](cmd/nereida-mcp/README.md). Bring your own engine: Anthropic
  API key, your existing Claude Code or Codex CLI login, or any
  OpenAI-compatible endpoint, including local models via Ollama/vLLM/LM
  Studio. The assistant and MCP server are read-only by construction: they
  only expose fetch/list tools, so they can't scale, delete, drain, edit, or
  otherwise trigger any of the lifecycle actions above.

  ![AI assistant panel](docs/ai-assistant.png)

## Privacy

nereida has no hosted backend. It uses
[client-go](https://github.com/kubernetes/client-go) (the same library kubectl
uses) with your existing kubeconfig, credentials, and RBAC. No telemetry, no
accounts, no servers in between. Secret values are redacted in the YAML view.

The one exception is the optional AI features. The in-app assistant sends that
turn's prompt and whatever its read-only tools fetch (resource lists, redacted
YAML, events, log excerpts) to the model endpoint you configured; point it at a
local model and nothing leaves your machine. The MCP server returns the same
read-only data to whatever MCP client you connect, and that client decides
where it goes from there. Either way, nothing is sent unless you use them. More
in [`SECURITY.md`](SECURITY.md).

## Install

Prebuilt macOS (Apple Silicon and Intel) and Linux (x86-64) builds are
attached to each
[release](https://github.com/cyb3rKn1ght/nereida/releases). The macOS builds are
unsigned, so on first launch macOS will refuse to open them as "from an
unidentified developer." Fix it with:

```sh
xattr -cr /path/to/nereida.app
```

(The old right-click-the-app → Open bypass no longer works — Apple removed
it starting with macOS Sequoia (15). If you'd rather not use Terminal: open
the app once to trigger the block, then go to **System Settings → Privacy &
Security**, scroll to where it says `"nereida" was blocked...`, and click
**Open Anyway** — you have about an hour before that option disappears, and
it'll ask for your password to confirm on the next launch.)

To build from source instead (needed for Windows, or for the standalone
[`nereida-mcp`](cmd/nereida-mcp/README.md) server), prerequisites:

- Go 1.26+
- Node.js 20.19+ or 22.12+ (as required by Vite)
- [Wails CLI](https://wails.io/docs/gettingstarted/installation)

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.12.0
wails build   # app bundle ends up in build/bin/
```

Built and run on macOS (Apple Silicon and Intel, macOS 11+) and Linux
(x86-64). Windows currently compiles but isn't packaged yet.

You'll also want a working kubeconfig (`~/.kube/config`) with at least one
reachable context, and
[Metrics Server](https://github.com/kubernetes-sigs/metrics-server) in the
cluster if you want the metrics columns (without it they degrade to a hint).

## Why nereida?

I'm a backend dev who does on-call, and nereida exists because I got tired of
juggling `kubectl` contexts across clusters mid-incident, trying to find which
pod was actually broken, and re-running `saml2aws` every time an AWS session
expired. I wanted one window that shows all my clusters, streams logs, gives
me a shell, and logs into AWS without a separate CLI dance — minimal, without
memorizing shortcuts. I built it for myself, but maybe it helps you too.

(Nereids are sea nymphs from Greek mythology who protected sailors and calmed storms.
Since Kubernetes means “helmsman” in Greek, the name felt fitting.)

## Developing

```sh
wails dev          # live reload: Vite HMR for the frontend, Go rebuilds
make test-go       # Go tests (raw `go test ./...` also descends into frontend/node_modules)
make test-frontend # frontend unit tests (Vitest); Playwright e2e lives under frontend/
```

Built with [Wails v2](https://wails.io). The Go `core/` package is UI-agnostic
plain Go talking to Kubernetes and returning plain DTOs; `app.go` and
`app_streams.go` are a thin Wails adapter over it, and the Svelte 5 frontend
sits on top. `internal/mcpserver` is a second adapter over the same core.

## License

Apache-2.0, see [`LICENSE.md`](LICENSE.md). Security details and how to report
a vulnerability: [`SECURITY.md`](SECURITY.md).

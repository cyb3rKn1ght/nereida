# Real-data e2e tests

These Playwright tests drive the **real** Svelte UI through the live `wails dev`
frontdoor against a **real Kubernetes cluster** — unlike the mocked suites in
`frontend/e2e/` (Wails API faked) and `frontend/src/lib/*.test.js` (Vitest +
mocks). Their job is to catch what mocks can't: the Go↔JS Wails bridge,
client-go behaviour, and real log/exec/port-forward streams.

## Prerequisites

- **Docker** installed and running (the minikube driver).
- **minikube** installed.
- **kubectl** installed.
- A desktop session — `wails dev` opens a native window, so this cannot run
  headless / over plain SSH.

## What it does to your machine

The suite is self-provisioning and **creates its own throwaway cluster** so it
never touches your real clusters:

1. `global-setup.js` runs `minikube start -p nereida-e2e`, **creating a
   dedicated test cluster** (≈1–2 min the first time), switches your
   current-context to it, and seeds a `nereida-e2e` namespace with one of every
   core resource (Deployment + httpd, StatefulSet, DaemonSet, Job, CronJob, PVC,
   Service, ConfigMap, Secret, HPA, Ingress).
2. The specs run against that cluster.
3. `global-teardown.js` **restores your previous context and deletes the
   `nereida-e2e` cluster** (`minikube delete -p nereida-e2e`), leaving no
   residue.

If minikube/Docker isn't available, setup records the failure and every spec
`test.skip`s with the reason — the run goes green without testing anything.

## Running

```sh
make test-ui-realdata          # or: cd frontend && npm run test:e2e:realdata
```

## Env knobs

| Variable                       | Effect                                                                              |
| ------------------------------ | ----------------------------------------------------------------------------------- |
| `NEREIDA_E2E_PROFILE`          | Override the profile/context name (default `nereida-e2e`).                          |
| `NEREIDA_E2E_KEEP=1`           | Teardown keeps the cluster running (fast local iteration).                          |
| `NEREIDA_E2E_NO_CREATE=1`      | Never run `minikube start`; skip the suite unless the profile is already up.        |
| `NEREIDA_E2E_NO_KILL_SERVER=1` | Don't stop the `wails dev` server on teardown (use if you pre-started it to reuse). |

# Security

nereida is a local-first desktop app. This document describes what it
accesses, what it never does, and how data flows when you use the optional
AI features.

## What nereida accesses

- **Your kubeconfig** (`~/.kube/config`): nereida connects to clusters with
  [client-go](https://github.com/kubernetes/client-go), the same library
  kubectl uses. It uses your existing contexts, credentials, and RBAC
  permissions as-is. It has no auth system of its own and never copies or
  stores credentials elsewhere.
- **Your clusters' API servers**: only the contexts you select in the UI.
  Reads (lists, YAML, events, logs, metrics) happen as you browse. Writes
  (scale, restart, delete, apply, cordon, …) happen only after you confirm
  them in a dialog, and are pinned to the resource UID so a name reuse
  between refresh and click can't target the wrong object.
- **Your disk**: workspace state (selected view/contexts/namespaces) is
  stored locally. Log downloads are written only where you choose, with
  `0600` permissions.

## What nereida never does

- **No telemetry, analytics, or crash reporting.** Nothing is phoned home.
- **No accounts, no nereida servers.** There is no backend; traffic goes
  from your machine to your clusters, full stop — with the single opt-in
  exception below.
- **Secret values are redacted by default** in the YAML and detail views, and
  redacted YAML is all the AI assistant and MCP server ever see. A human can
  Reveal a Secret and edit it — the GUI then loads the unredacted manifest so
  a real-valued apply works — but applying YAML that still contains the
  `<redacted>` placeholder is rejected, so a live value is never silently
  overwritten with the placeholder.

## The AI assistant and MCP server (optional)

Both are **read-only by construction**: they register only listing, reading,
and log-streaming tools. There are no mutating, exec, or port-forward tools,
so a confused or misbehaving model cannot change anything in your clusters.

If you use the in-app assistant, then **for that turn only**, your message
and whatever the read-only tools fetch (resource lists, redacted YAML,
events, log excerpts) are sent to the engine you configured:

- **Anthropic API key** — sent to Anthropic. The key you enter is held in
  memory for the current app run only; it is never written to disk.
  `ANTHROPIC_API_KEY` from your environment is used as a fallback.
- **Claude Code CLI / Codex CLI** — uses your existing CLI login; data goes
  to the respective provider under your own account and their terms.
- **OpenAI-compatible endpoint** — sent to whatever URL you configure. Point
  it at a local model (Ollama, vLLM, LM Studio) and nothing leaves your
  machine.

Nothing is ever sent unless you actually send a message in the panel.

The standalone MCP server (`nereida-mcp`) runs over stdio, is started by
you, and exposes the same read-only tool surface to the MCP client you wire
it to — the same data-flow caveat applies to whatever model that client uses.

## Reporting a vulnerability

Please use GitHub's private vulnerability reporting (**Security → Report a
vulnerability** on this repository) rather than a public issue. Reports are
appreciated and will get a response as quickly as a one-person project
allows.

# nereida-mcp

`nereida-mcp` is the optional Model Context Protocol (MCP) server for nereida. It
exposes your Kubernetes clusters to an AI assistant (Claude, etc.) over the same
UI-agnostic `core` logic the desktop app uses — listing resources, reading logs
and YAML, and streaming logs.

## Security model

- **Read-only.** The server registers only listing, reading, and log-streaming
  tools. It has no mutating, exec, or port-forward tools — there is nothing it
  can do to change cluster state.
- It uses your kubeconfig credentials and RBAC, exactly like the desktop app and
  `kubectl`. It can only read what the selected context allows.

## Build

```sh
go build -o nereida-mcp ./cmd/nereida-mcp
```

## Run

It speaks MCP over stdin/stdout, so it's launched by an MCP client rather than
run interactively. Example client configuration (e.g. Claude Desktop's
`mcpServers`):

```json
{
  "mcpServers": {
    "nereida": {
      "command": "/absolute/path/to/nereida-mcp"
    }
  }
}
```

Logs go to stderr; stdout is reserved for the MCP transport.

## Tools

All tools are read-only: `list_contexts`, `get_default_namespace`, `list_pods`,
`list_deployments`, `list_statefulsets`, `list_daemonsets`, `list_jobs`,
`list_cronjobs`, `list_pvcs`, `list_ingresses`, `list_hpas`, `list_secrets`
(metadata only — values are never returned), `list_services`, `list_configmaps`,
`list_event_feed`, `list_nodes`, `list_pod_metrics`, `list_node_metrics`,
`list_namespaces`, `get_pod_containers`, `get_pod_ports`, `get_pod_resources`,
`get_deployment_revisions`, `get_events`, `get_service_endpoints`, `get_yaml`
(secret values are redacted),
`read_pod_logs`, `read_aggregated_logs`, `get_workload_pod_selector`,
`start_pod_log_stream`, `start_aggregated_log_stream`, `read_stream`,
`stop_stream`.

Returned output is bounded (`maxBytes`, capped at 16MiB), the log-read tools
accept a `timeoutSeconds` (default 15s, capped at 600) for slow clusters or
large tails plus `sinceSeconds`/`timestamps` for time-windowed, correlatable
reads, stream sessions are capped and idle-reaped, and aggregated-log
selectors require a namespace — see the package source for the exact bounds.

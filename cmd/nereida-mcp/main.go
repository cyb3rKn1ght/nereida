// The nereida-mcp command runs the nereida Model Context Protocol server.
//
// It exposes only read and log-streaming tools.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"nereida/internal/mcpserver"
	"nereida/internal/userenv"
)

func main() {
	log.SetOutput(os.Stderr) // keep stdout clean for the MCP stdio transport

	// Repair PATH / import auth env vars.
	userenv.Ensure()

	// Cancel the server (tearing down in-flight streams) on SIGINT/SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)

	err := mcpserver.Run(ctx)
	stop()
	if err != nil {
		log.Fatalf("nereida-mcp exited with error: %v", err)
	}
}

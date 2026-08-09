// The nereida application is a desktop Kubernetes client with an embedded read-only MCP server.
package main

import (
	"context"
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"nereida/internal/mcpserver"
	"nereida/internal/userenv"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Repair PATH and import auth-relevant env vars from the login shell.
	userenv.Ensure()

	// Hidden mode: serve the read-only MCP tools over stdio instead of opening the GUI.
	if len(os.Args) > 1 && os.Args[1] == "--mcp-serve" {
		if err := mcpserver.Run(context.Background()); err != nil {
			log.Fatalf("mcp server exited with error: %v", err)
		}
		return
	}
	app := NewApp()
	if err := wails.Run(&options.App{
		Title: "nereida",
		// Width/Height are the "restored" (un-maximised) size.
		Width:     1200,
		Height:    700,
		MinWidth:  800,
		MinHeight: 500,
		// Match the app's background (#09090b).
		BackgroundColour: options.NewRGB(9, 9, 11),
		// Wails only enables the green zoom traffic-light button.
		Mac: &mac.Options{},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: app.startup,
		Bind:      []any{app},
	}); err != nil {
		log.Fatalf("nereida exited with error: %v", err)
	}
}

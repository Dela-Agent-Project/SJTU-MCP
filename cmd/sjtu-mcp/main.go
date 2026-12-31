package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/cli"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/gui"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/mcpserver"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

func isPipe(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	mode := info.Mode()
	return mode&os.ModeNamedPipe != 0 || mode&os.ModeSocket != 0
}

func main() {
	store := core.DefaultStore()
	svc := services.NewClient(store)
	args := os.Args[1:]

	// Mode 1: Explicit stdio MCP or no-arg piped invocation (AI Agent clients).
	if (len(args) > 0 && args[0] == "mcp") || (len(args) == 0 && (isPipe(os.Stdin) || isPipe(os.Stdout))) {
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			_, _ = fmt.Fprintln(os.Stdout, cli.MCPHelp)
			return
		}
		var allowed map[string]bool
		if len(args) > 1 {
			var err error
			allowed, err = cli.MCPToolNames(args[1:])
			if err != nil {
				_, _ = fmt.Fprintln(os.Stderr, core.SafeFailure(err).Message, "请用 sjtu-mcp tools 查看可选服务。")
				os.Exit(1)
			}
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := mcpserver.ServeStdio(ctx, svc, allowed); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, core.SafeFailure(err).Message)
			os.Exit(1)
		}
		return
	}

	// Mode 2: Desktop GUI (no args on terminal/Explorer, `gui`, or `install`).
	if len(args) == 0 || (len(args) == 1 && (args[0] == "gui" || args[0] == "install")) {
		tab := "services"
		if len(args) == 1 && args[0] == "install" {
			tab = "agents"
		}
		if err := gui.Run(svc, tab); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, core.SafeFailure(err).Message)
			os.Exit(1)
		}
		return
	}

	// Mode 3: Pure CLI subcommands.
	store.InstallLocal()
	if store.InstallWarning != "" {
		_, _ = fmt.Fprintln(os.Stderr, store.InstallWarning)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	os.Exit(cli.Run(ctx, svc, args, nil))
}

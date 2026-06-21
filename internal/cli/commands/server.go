package commands

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Elsayed91/yara/internal/logging"
	"github.com/Elsayed91/yara/internal/server"
	"github.com/Elsayed91/yara/web"
)

// RunServer starts the yara dashboard server.
func RunServer(port int) error {
	if port == 0 {
		if p := os.Getenv("YARA_SERVER_PORT"); p != "" {
			_, _ = fmt.Sscanf(p, "%d", &port)
		}
	}
	if port == 0 {
		port = 9876
	}

	logging.Init()
	defer logging.Close()

	addr := fmt.Sprintf(":%d", port)
	srv := server.New(addr)

	// Embed the React frontend assets.
	distFS, err := fs.Sub(web.Assets, "dist")
	if err != nil {
		return fmt.Errorf("load web assets: %w", err)
	}
	srv.SetWebAssets(distFS)

	// Graceful shutdown on SIGINT/SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		slog.Info("shutting down yara server")
		_ = srv.Shutdown(context.Background())
	}()

	fmt.Printf("Yara dashboard: http://localhost%s\n", addr)
	return srv.Start()
}

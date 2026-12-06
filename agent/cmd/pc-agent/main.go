package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/api"
	"github.com/gravity-ds/hass-pc-service/agent/internal/collect"
	"github.com/gravity-ds/hass-pc-service/agent/internal/config"
	"github.com/gravity-ds/hass-pc-service/agent/internal/events"
	"github.com/gravity-ds/hass-pc-service/agent/internal/pairing"
	"github.com/gravity-ds/hass-pc-service/agent/internal/ui"
)

var version = "0.1.0"

func main() {
	var configPath string
	var showVersion bool
	var startPairing bool
	flag.StringVar(&configPath, "config", "", "path to config file")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.BoolVar(&startPairing, "pair", false, "generate a pairing code on startup")
	flag.Parse()

	if showVersion {
		fmt.Println(version)
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	store, err := config.LoadOrCreate(configPath)
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}
	cfg := store.Snapshot()

	bus := events.NewBus()
	collector := collect.New(
		logger,
		cfg.MicrophoneEnabled,
		cfg.WindowAppEnabled,
		cfg.WindowTitleEnabled,
		bus,
	)
	collector.Refresh()

	pairingManager := pairing.NewManager()
	if len(cfg.Tokens) == 0 || startPairing {
		code, expires := pairingManager.Start()
		logger.Info("pairing code", "code", code, "expires", expires.Format(time.RFC3339))
		fmt.Printf("\n  Pairing code: %s\n  Open the local UI to pair: http://127.0.0.1:%d\n\n", code, cfg.UIPort)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go collector.Run(ctx, time.Second)

	bus.Publish("logged_in", map[string]any{"user": os.Getenv("USER")})
	apiServer := api.New(store, collector, pairingManager, bus, version, logger)
	uiServer := ui.New(store, pairingManager, collector, version, logger)

	apiAddr := net.JoinHostPort(cfg.BindAddress, strconv.Itoa(cfg.APIPort))
	uiAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.UIPort))

	go serve(ctx, "api", apiAddr, apiServer.Handler(), logger)
	go serve(ctx, "ui", uiAddr, uiServer.Handler(), logger)

	logger.Info("PC Agent started",
		"device", cfg.DeviceName,
		"device_id", cfg.DeviceID,
		"api", apiAddr,
		"ui", "http://"+uiAddr,
		"version", version,
	)
	if len(cfg.Tokens) > 0 {
		logger.Info("paired clients", "count", len(cfg.Tokens))
	}

	<-ctx.Done()
	bus.Publish("logged_out", map[string]any{"user": os.Getenv("USER")})
	logger.Info("shutting down")
}

func serve(ctx context.Context, name, addr string, handler http.Handler, logger *slog.Logger) {
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	logger.Info("listening", "server", name, "addr", addr)
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		logger.Error("listen failed", "server", name, "addr", addr, "error", err)
		return
	}
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "server", name, "error", err)
	}
}

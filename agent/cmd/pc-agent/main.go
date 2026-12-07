package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gravity-ds/hass-pc-service/agent/internal/api"
	"github.com/gravity-ds/hass-pc-service/agent/internal/collect"
	"github.com/gravity-ds/hass-pc-service/agent/internal/config"
	"github.com/gravity-ds/hass-pc-service/agent/internal/events"
	"github.com/gravity-ds/hass-pc-service/agent/internal/pairing"
	"github.com/gravity-ds/hass-pc-service/agent/internal/service"
	"github.com/gravity-ds/hass-pc-service/agent/internal/session"
	"github.com/gravity-ds/hass-pc-service/agent/internal/ui"
)

var version = "0.3.0"

const defaultHelperAddress = "127.0.0.1:8767"

func main() {
	var configPath string
	var mode string
	var helperListen string
	var hostAddress string
	var tokenFile string
	var showVersion bool
	var startPairing bool
	var installService bool
	var uninstallService bool
	var installSession bool
	var uninstallSession bool
	flag.StringVar(&configPath, "config", "", "path to config file")
	flag.StringVar(&mode, "mode", "standalone", "standalone, host, service or session")
	flag.StringVar(&helperListen, "helper-listen", defaultHelperAddress, "address helpers connect to (host mode)")
	flag.StringVar(&hostAddress, "host-addr", defaultHelperAddress, "host address (session mode)")
	flag.StringVar(&tokenFile, "token-file", "", "helper token file (default: next to the config)")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.BoolVar(&startPairing, "pair", false, "generate a pairing code on startup")
	flag.BoolVar(&installService, "install-service", false, "install and start the Windows service (administrator)")
	flag.BoolVar(&uninstallService, "uninstall-service", false, "stop and remove the Windows service (administrator)")
	flag.BoolVar(&installSession, "install-session", false, "start the session helper at logon (current user)")
	flag.BoolVar(&uninstallSession, "uninstall-session", false, "remove the logon helper task (current user)")
	flag.Parse()

	if showVersion {
		fmt.Println(version)
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	if installService || uninstallService || installSession || uninstallSession {
		if err := runInstaller(installService, uninstallService, installSession, uninstallSession); err != nil {
			logger.Error("installer", "error", err)
			os.Exit(1)
		}
		return
	}

	var err error
	switch mode {
	case "session":
		err = runSession(logger, hostAddress, tokenFile)
	case "host", "service":
		err = runHostMode(logger, mode, configPath, helperListen, tokenFile, startPairing)
	case "standalone":
		err = runStandalone(logger, configPath, startPairing)
	default:
		err = fmt.Errorf("unknown mode %q (use standalone, host, service or session)", mode)
	}
	if err != nil {
		logger.Error("PC Agent stopped", "mode", mode, "error", err)
		os.Exit(1)
	}
}

func currentUser() string {
	if user := os.Getenv("USER"); user != "" {
		return user
	}
	return os.Getenv("USERNAME")
}

func runInstaller(installService, uninstallService, installSession, uninstallSession bool) error {
	executable, err := service.Executable()
	if err != nil {
		return err
	}
	switch {
	case installService:
		if err := service.Install(executable); err != nil {
			return err
		}
		fmt.Println("Service installed. Run the same command with -install-session as each interactive user.")
		return nil
	case uninstallService:
		return service.Uninstall()
	case installSession:
		if err := service.InstallSession(executable); err != nil {
			return err
		}
		fmt.Println("Session helper installed for the current user.")
		return nil
	default:
		return service.UninstallSession()
	}
}

func runStandalone(logger *slog.Logger, configPath string, startPairing bool) error {
	store, err := config.LoadOrCreate(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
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

	bus.Publish("logged_in", map[string]any{"user": currentUser()})
	apiServer := api.New(store, collector, pairingManager, bus, version, logger, nil)
	uiServer := ui.New(store, pairingManager, collector, version, logger, nil)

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
	bus.Publish("logged_out", map[string]any{"user": currentUser()})
	logger.Info("shutting down")
	return nil
}

// runHostMode runs the always-on host. In service mode the SCM starts it at
// boot as LocalSystem; session-bound data arrives from helpers at logon.
func runHostMode(baseLogger *slog.Logger, mode, configPath, helperListen, tokenFile string, startPairing bool) error {
	if configPath == "" {
		path, err := config.DefaultServicePath()
		if err != nil {
			return err
		}
		configPath = path
	}
	store, err := config.LoadOrCreate(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger, closeLog := serviceLogger(baseLogger, store.Path(), mode)
	defer closeLog()

	run := func(ctx context.Context) error {
		return runHost(ctx, store, logger, helperListen, tokenFile, startPairing)
	}
	if mode == "service" {
		return service.Run(run)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx)
}

func runHost(ctx context.Context, store *config.Store, logger *slog.Logger, helperListen, tokenFile string, startPairing bool) error {
	cfg := store.Snapshot()

	bus := events.NewBus()
	collector := collect.NewHostCollector(logger, bus)
	collector.Refresh()

	pairingManager := pairing.NewManager()
	if len(cfg.Tokens) == 0 || startPairing {
		code, expires := pairingManager.Start()
		logger.Info("pairing code", "code", code, "expires", expires.Format(time.RFC3339))
	}

	if tokenFile == "" {
		tokenFile = config.TokenPath(store.Path())
	}
	if cfg.SessionToken == "" {
		return errors.New("session token is missing from the config file")
	}
	if err := os.MkdirAll(filepath.Dir(tokenFile), 0o700); err != nil {
		return fmt.Errorf("create token directory: %w", err)
	}
	if err := os.WriteFile(tokenFile, []byte(cfg.SessionToken+"\n"), 0o644); err != nil {
		return fmt.Errorf("write helper token: %w", err)
	}
	logger.Info("helper token file", "path", tokenFile)

	host := session.NewHost(cfg.SessionToken, bus, logger)
	if err := host.Listen(helperListen); err != nil {
		return err
	}
	host.UpdateSettings(session.Settings{
		WindowApp:   cfg.WindowAppEnabled,
		WindowTitle: cfg.WindowTitleEnabled,
		Microphone:  cfg.MicrophoneEnabled,
	})
	go host.Serve(ctx)
	logger.Info("waiting for session helpers", "address", host.Addr())

	go collector.Run(ctx, time.Second)

	apiServer := api.New(store, collector, pairingManager, bus, version, logger, host)
	uiServer := ui.New(store, pairingManager, collector, version, logger, host)

	apiAddr := net.JoinHostPort(cfg.BindAddress, strconv.Itoa(cfg.APIPort))
	uiAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.UIPort))
	go serve(ctx, "api", apiAddr, apiServer.Handler(), logger)
	go serve(ctx, "ui", uiAddr, uiServer.Handler(), logger)

	logger.Info("PC Agent host started",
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
	logger.Info("shutting down")
	return nil
}

// runSession runs the helper inside a logged-in desktop session.
func runSession(logger *slog.Logger, hostAddress, tokenFile string) error {
	if tokenFile == "" {
		path, err := config.DefaultTokenPath()
		if err != nil {
			return err
		}
		tokenFile = path
	}
	raw, err := os.ReadFile(tokenFile)
	if err != nil {
		return fmt.Errorf("read helper token %s (is the service installed?): %w", tokenFile, err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return fmt.Errorf("helper token %s is empty", tokenFile)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	bus := events.NewBus()
	collector := collect.New(logger, false, false, false, bus)
	collector.Refresh()
	go collector.Run(ctx, time.Second)

	helper := session.NewHelper(logger, hostAddress, token, version, collector, bus)
	logger.Info("session helper started", "host", hostAddress, "session", session.CurrentSessionID())
	helper.Run(ctx)
	logger.Info("session helper stopped")
	return nil
}

func serviceLogger(base *slog.Logger, configPath, mode string) (*slog.Logger, func()) {
	if mode != "service" {
		return base, func() {}
	}
	logPath := filepath.Join(filepath.Dir(configPath), "agent.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() > 5<<20 {
		_ = os.Rename(logPath, logPath+".1")
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return base, func() {}
	}
	writer := io.MultiWriter(os.Stdout, file)
	logger := slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo}))
	return logger, func() { file.Close() }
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

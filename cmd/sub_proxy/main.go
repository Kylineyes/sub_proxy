// Command sub_proxy 启动订阅聚合服务。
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
	"syscall"
	"time"

	"jmsproxy/internal/adapter"
	"jmsproxy/internal/adapter/builtin"
	"jmsproxy/internal/config"
	"jmsproxy/internal/geo"
	"jmsproxy/internal/logger"
	"jmsproxy/internal/plugin"
	"jmsproxy/internal/plugin/channels"
	"jmsproxy/internal/plugin/iptranslate"
	"jmsproxy/internal/poller"
	"jmsproxy/internal/server"
	"jmsproxy/internal/state"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "config.yaml", "配置文件路径")
	showVersion := flag.Bool("version", false, "输出版本号")
	flag.Parse()
	if *showVersion {
		fmt.Println("sub_proxy 0.5.0")
		return nil
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	logSet, err := logger.Init(cfg.Log)
	if err != nil {
		return err
	}
	defer logSet.Close()
	baseLog := logSet.Logger("default")

	registry := adapter.NewRegistry()
	if err := builtin.RegisterAll(registry); err != nil {
		return err
	}
	adapters := make(map[string]adapter.Adapter, len(cfg.Adapters))
	for _, a := range cfg.Adapters {
		item, err := registry.Build(a)
		if err != nil {
			return err
		}
		adapters[a.Name] = item
	}

	pluginRegistry := plugin.NewRegistry()
	pluginRegistry.Register("ip_translate", iptranslate.New)
	pluginRegistry.Register("channels", channels.New)
	builtPlugins, err := pluginRegistry.Build(cfg.Plugins)
	if err != nil {
		return err
	}
	plugins := make(map[string]plugin.Plugin, len(builtPlugins))
	for _, p := range builtPlugins {
		plugins[p.Name()] = p
	}

	store := state.NewStore(cfg)
	annotator := geo.New(cfg.GeoIP, baseLog)
	manager := poller.New(cfg, adapters, store, annotator, baseLog)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)
	defer manager.Stop()

	handler := server.New(cfg, store, plugins, baseLog)
	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port)),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
	}()

	baseLog.Info("服务已启动", slog.String("addr", srv.Addr))

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		return err
	case <-stop:
		baseLog.Info("收到退出信号")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	cancel()
	manager.Stop()
	return srv.Shutdown(shutdownCtx)
}

package main

import (
	"dbproxy/internal/config"
	"dbproxy/internal/observer"
	"dbproxy/internal/policy"
	"dbproxy/internal/proxy"
	"flag"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	configPath := flag.String("config", "config.yaml", "Path to config file")
	flag.Parse()

	observer.InitLogger()

	cfg, err := config.Load(*configPath)
	if err != nil {
		observer.Log.Error("Failed to load config", "error", err)
		os.Exit(1)
	}

	policy.StartEngine()

	srv := proxy.NewServer(cfg)
	srv.Start()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	observer.Log.Info("Shutting down completely")
}

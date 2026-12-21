package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
)

func main() {
	configPath := flag.String("config", "/etc/s9s-agent/config.toml", "config file path")
	listenOverride := flag.String("listen", "", "override the configured listen address")
	flag.Parse()

	cfg, err := LoadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	if *listenOverride != "" {
		cfg.Agent.ListenAddr = *listenOverride
	}

	// Ensure log directory exists
	if err := ensureLogDirectory(); err != nil {
		log.Printf("warning: could not create log directory: %v", err)
	}

	lis, err := net.Listen("tcp", cfg.Agent.ListenAddr)
	if err != nil {
		log.Fatalf("listen %s: %v", cfg.Agent.ListenAddr, err)
	}

	srv := NewServer(cfg)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		log.Println("shutting down (closing log streams)")
		srv.Shutdown(5 * time.Second)
	}()

	log.Printf("s9s-agent %s listening on %s", agentVersion, lis.Addr())
	if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		log.Fatalf("serve: %v", err)
	}
	log.Println("stopped")
}

// ensureLogDirectory creates /var/log/s9s if it doesn't exist
func ensureLogDirectory() error {
	logDir := "/var/log/s9s"
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return err
		}
		log.Printf("created log directory: %s", logDir)
	}
	return nil
}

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

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP listen address")
	dir := flag.String("data", ".civic-data", "server-owned save directory")
	benchmark := flag.Int("benchmark", 0, "benchmark this many monthly updates instead of serving")
	flag.Parse()
	if *benchmark > 0 {
		runBenchmark(*benchmark)
		return
	}
	engine, err := NewEngine(*dir)
	if err != nil {
		log.Fatal(err)
	}
	defer engine.Close()
	server := &http.Server{Addr: *addr, Handler: engine.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	fmt.Printf("Civic Frontier · Go simulation · http://%s · saves %s · instance=%s\n", *addr, *dir, engine.instance)
	if err = server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	if ctx.Err() != nil {
		<-shutdownDone
	}
}

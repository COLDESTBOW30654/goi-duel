package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	noOpen := flag.Bool("no-open", false, "do not launch browser window automatically")
	portFlag := flag.Int("port", 18432, "preferred localhost port")
	dataFlag := flag.String("data", "", "override data directory (default: <exe>/data)")
	flag.Parse()

	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	dataDir := *dataFlag
	if dataDir == "" {
		dataDir = filepath.Join(filepath.Dir(exePath), "data")
	}

	store, err := NewStore(dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *portFlag))
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatalf("listen: %v", err)
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)

	stopCh := make(chan struct{}, 1)
	triggerStop := func() {
		select {
		case stopCh <- struct{}{}:
		default:
		}
	}

	srv := &Server{store: store, port: port, shutdown: triggerStop}
	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	fmt.Printf("jp-word-battle v%s listening on %s (data=%s)\n", AppVersion, url, dataDir)
	if !*noOpen {
		go func() {
			time.Sleep(150 * time.Millisecond)
			openAppWindow(url)
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case <-stopCh:
	case <-sigCh:
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}

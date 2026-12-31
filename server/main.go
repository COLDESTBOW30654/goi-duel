package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func isSamePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if absA, err := filepath.Abs(ca); err == nil {
		ca = absA
	}
	if absB, err := filepath.Abs(cb); err == nil {
		cb = absB
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func probeExistingInstance(port int, dataDir string) bool {
	client := &http.Client{Timeout: 600 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var h struct {
		OK      bool   `json:"ok"`
		DataDir string `json:"dataDir"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return false
	}
	return h.OK && h.DataDir != "" && isSamePath(h.DataDir, dataDir)
}

func main() {
	noOpen := flag.Bool("no-open", false, "do not launch browser window automatically")
	portFlag := flag.Int("port", 18432, "preferred localhost port")
	dataFlag := flag.String("data", "", "override data directory (default: <exe>/data)")
	applyUpdateFlag := flag.String("apply-update", "", "internal: apply staged update from plan JSON")
	flag.Parse()

	if *applyUpdateFlag != "" {
		if err := runApplyUpdateHelper(*applyUpdateFlag); err != nil {
			fmt.Fprintf(os.Stderr, "apply-update failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	go cleanupFinishedUpdateFiles(exePath)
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
		if probeExistingInstance(*portFlag, dataDir) {
			url := fmt.Sprintf("http://127.0.0.1:%d/", *portFlag)
			fmt.Printf("jp-word-battle is already running on %s (data=%s)\n", url, dataDir)
			if !*noOpen {
				openAppWindow(url)
			}
			return
		}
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

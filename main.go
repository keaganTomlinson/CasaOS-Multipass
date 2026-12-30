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

	"github.com/ReCasaOS/CasaOS-Common/external"
	"github.com/ReCasaOS/CasaOS-Common/model"
	"github.com/coreos/go-systemd/daemon"
	"github.com/keaganTomlinson/CasaOS-Multipass/route"
)

const (
	apiPath     = "/v2/multipass"
	versionText = "0.2.0"
)

func main() {
	runtimePath := flag.String("runtime", "/var/run/casaos", "directory with the gateway's management.url")
	versionFlag := flag.Bool("v", false, "version")
	flag.Parse()
	if *versionFlag {
		fmt.Printf("v%s\n", versionText)
		os.Exit(0)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*runtimePath, 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(*runtimePath, "multipass.url"), []byte("http://"+listener.Addr().String()), 0o644); err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	server := &http.Server{
		Handler:           route.New(route.Options{RuntimePath: *runtimePath}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	// ready once listening: the gateway may come later, and `casaos module install` waits for
	// the route by itself
	if _, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
		log.Printf("systemd was not told the service is ready: %v", err)
	}
	go func() {
		err := register(ctx, registerRoute(*runtimePath, listener.Addr().String()), sleep, func(err error, attempt int) {
			log.Printf("the route could not be registered with the gateway, trying again (attempt %d): %v", attempt, err)
		})
		if err == nil {
			log.Printf("multipass module is registered with the gateway at %s", listener.Addr())
		}
	}()
	log.Printf("multipass module listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// registerRoute asks the gateway to send /v2/multipass to address. Finding the
// gateway is part of it: at boot it may not have written its address yet.
func registerRoute(runtimePath, address string) func() error {
	return func() error {
		gateway, err := external.NewManagementService(runtimePath)
		if err != nil {
			return err
		}
		return gateway.CreateRoute(&model.Route{Path: apiPath, Target: "http://" + address})
	}
}

// register calls try until it succeeds, waiting 1, 2, 4, 8 then 10 seconds between tries,
// for as long as ctx lasts: a gateway that is late is waited for, and the service never
// exits for it. wait returns false when ctx ended during the wait.
func register(ctx context.Context, try func() error, wait func(context.Context, time.Duration) bool, failed func(error, int)) error {
	delay := time.Second
	for attempt := 1; ; attempt++ {
		err := try()
		if err == nil {
			return nil
		}
		failed(err, attempt)
		if !wait(ctx, delay) {
			return ctx.Err()
		}
		delay = min(2*delay, 10*time.Second)
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

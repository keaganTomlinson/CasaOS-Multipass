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
	register(*runtimePath, listener.Addr().String())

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
	if _, err := daemon.SdNotify(false, daemon.SdNotifyReady); err != nil {
		log.Printf("systemd was not told the service is ready: %v", err)
	}
	log.Printf("multipass module listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// register tells the gateway where this service is. Without a gateway (a hand
// start on a machine that is not a CasaOS box) the process still listens.
func register(runtimePath, address string) {
	management := filepath.Join(runtimePath, "management.url")
	if _, err := os.Stat(management); err != nil {
		log.Printf("gateway management address is not there; %s was not registered", apiPath)
		return
	}
	gateway, err := external.NewManagementService(runtimePath)
	if err != nil {
		log.Fatalf("gateway: %v", err)
	}
	if err := gateway.CreateRoute(&model.Route{Path: apiPath, Target: "http://" + address}); err != nil {
		log.Fatalf("register %s: %v", apiPath, err)
	}
}

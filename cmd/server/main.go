package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/appthrust/appserver-go/appserver/platformenv"
	"github.com/appthrust/skill-hub/cmd/server/internal/api"
)

func main() {
	listen := flag.String("listen", ":8080", "HTTP listen address")
	staticDefault := os.Getenv("SKILL_HUB_STATIC_DIR")
	if staticDefault == "" {
		staticDefault = "/srv/skill-hub"
	}
	static := flag.String("static-dir", staticDefault, "static SPA directory")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("usage: skill-hub-server [--listen :8080] [--static-dir /srv/skill-hub]")
	}
	platform, err := platformenv.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	if err := platformenv.ValidateIdentityListen(*listen, platform.OIDCIssuer); err != nil {
		log.Fatal(err)
	}
	hub, closeHub, err := hubHandler(platform.APIURL, platform.ProjectID)
	if err != nil {
		log.Fatal(err)
	}
	defer closeHub()
	handler, err := newHandler(*static, platform.APIURL, platform.ProjectID, hub, hub.Ready)
	if err != nil {
		log.Fatal(err)
	}
	server := newServer(*listen, handler)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()
	log.Printf("skill-hub-server listening on %s", *listen)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: api.Logged(handler, nil), ReadHeaderTimeout: 10 * time.Second}
}

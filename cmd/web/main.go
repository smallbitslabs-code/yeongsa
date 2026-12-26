// Command web serves the media library read-only.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"yeongsa/internal/library"
	"yeongsa/internal/server"
	"yeongsa/web"
)

const maxConnections = 128

func main() {
	listen := flag.String("listen", cmp.Or(os.Getenv("LISTEN"), ":8080"), "address to listen on")
	media := flag.String("media", cmp.Or(os.Getenv("MEDIA_DIR"), "/media"), "media folder")
	healthcheck := flag.Bool("healthcheck", false, "check a running server and exit")
	flag.Parse()

	var err error
	if *healthcheck {
		err = check(*listen)
	} else {
		err = run(*listen, *media)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func run(listen, media string) error {
	root, err := os.OpenRoot(media)
	if err != nil {
		return fmt.Errorf("open media folder: %w", err)
	}
	defer root.Close()

	lib := library.Build(root.FS())
	for _, s := range lib.Skipped {
		log.Printf("skipped %s", s)
	}
	log.Printf("library: %d movies, %d shows", len(lib.Catalog.Movies), len(lib.Catalog.Shows))
	if len(lib.Catalog.Movies)+len(lib.Catalog.Shows) == 0 {
		log.Printf("nothing found: expected %s/movies and %s/tv, readable by user %d", media, media, os.Getuid())
	}

	handler, err := server.New(lib, root.FS(), web.Static())
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	srv := server.NewHTTPServer(handler)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			srv.Close()
		}
	}()

	log.Printf("listening on %s", l.Addr())
	if err := srv.Serve(server.LimitListener(l, maxConnections)); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// check asks the local server for /healthz. The image has no shell or curl.
func check(listen string) error {
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: %s", res.Status)
	}
	return nil
}

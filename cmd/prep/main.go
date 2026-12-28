// Command prep makes a media folder ready for the web server.
package main

import (
	"cmp"
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // so that TZ works in the log

	"yeongsa/internal/prep"
	"yeongsa/internal/tmdb"
)

func main() {
	media := flag.String("media", cmp.Or(os.Getenv("MEDIA_DIR"), "/media"), "media folder")
	flag.Parse()

	// The web server runs as another user and must be able to read the output.
	syscall.Umask(0o022)

	cfg := prep.Config{Media: *media, Log: log.Default()}
	if token := os.Getenv("TMDB_TOKEN"); token != "" {
		cfg.TMDB = tmdb.New(token)
	} else {
		log.Print("TMDB_TOKEN is not set: no posters or episode titles will be downloaded")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := prep.Run(ctx, cfg); err != nil {
		log.Fatal(err)
	}
}

package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"gitdaily/api/internal/app"
	"gitdaily/api/internal/config"
)

func main() {
	once := flag.Bool("sync-once", false, "synchronize GitHub metadata once and exit")
	starOnce := flag.Bool("sync-stars-once", false, "synchronize GitHub star history once and exit")
	trendingOnce := flag.Bool("sync-trending-once", false, "refresh GitHub Trending website top fifteen and exit")
	top100Once := flag.Bool("sync-top100-once", false, "refresh and publish GitHub global Star Top100 once and exit")
	renderOnce := flag.Bool("render-readmes-once", false, "render saved README snapshots to sanitized HTML without upstream requests and exit")
	readmeOnce := flag.Bool("sync-readmes-once", false, "check one due README batch and exit")
	readmeInitial := flag.Bool("initialize-readmes", false, "drain initial README checks, with a 30 minute deadline; safe to rerun")
	flag.Parse()
	if err := run(*once, *starOnce, *trendingOnce, *renderOnce, *top100Once, *readmeOnce, *readmeInitial); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run(once, starOnce, trendingOnce, renderOnce, top100Once, readmeOnce, readmeInitial bool) error {
	modes := 0
	for _, enabled := range []bool{once, starOnce, trendingOnce, renderOnce, top100Once, readmeOnce, readmeInitial} {
		if enabled {
			modes++
		}
	}
	if modes > 1 {
		return fmt.Errorf("choose one synchronization mode")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return app.Run(ctx, cfg, app.Mode{
		SyncProjects:      once,
		SyncStars:         starOnce,
		SyncTrending:      trendingOnce,
		RenderReadmes:     renderOnce,
		SyncTop100:        top100Once,
		SyncReadmes:       readmeOnce,
		InitializeReadmes: readmeInitial,
	})
}

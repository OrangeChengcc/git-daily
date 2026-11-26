package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	app "gitdaily/api/internal/bootstrap"
	"gitdaily/api/internal/config"
)

func main() {
	once := flag.Bool("sync-once", false, "synchronize GitHub metadata once and exit")
	trendingOnce := flag.Bool("sync-trending-once", false, "refresh GitHub Trending website top fifteen and exit")
	top100Once := flag.Bool("sync-top100-once", false, "refresh and publish GitHub global Star Top100 once and exit")
	renderOnce := flag.Bool("render-readmes-once", false, "render saved README snapshots to sanitized HTML without upstream requests and exit")
	readmeOnce := flag.Bool("sync-readmes-once", false, "check one due README batch and exit")
	readmeInitial := flag.Bool("initialize-readmes", false, "drain initial README checks, with a 30 minute deadline; safe to rerun")
	dailyOnce := flag.Bool("generate-daily-once", false, "publish today's daily recommendations if missing and exit")
	descriptionOnce := flag.Bool("generate-descriptions-once", false, "generate one batch of missing project descriptions and exit")
	flag.Parse()
	if err := run(*once, *trendingOnce, *renderOnce, *top100Once, *readmeOnce, *readmeInitial, *dailyOnce, *descriptionOnce); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run(once, trendingOnce, renderOnce, top100Once, readmeOnce, readmeInitial, dailyOnce, descriptionOnce bool) error {
	modes := 0
	for _, enabled := range []bool{once, trendingOnce, renderOnce, top100Once, readmeOnce, readmeInitial, dailyOnce, descriptionOnce} {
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
		SyncProjects:         once,
		SyncTrending:         trendingOnce,
		RenderReadmes:        renderOnce,
		SyncTop100:           top100Once,
		SyncReadmes:          readmeOnce,
		InitializeReadmes:    readmeInitial,
		GenerateDaily:        dailyOnce,
		GenerateDescriptions: descriptionOnce,
	})
}

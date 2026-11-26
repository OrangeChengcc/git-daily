// project-tasks is the unified operational entry point. No HTTP/admin route is
// exposed; it runs with the same local backend configuration as the existing CLI.
package main

import (
	"context"
	"flag"
	"fmt"
	projecttasksdb "gitdaily/api/internal/process/projecttasks/adapters/postgres"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	app "gitdaily/api/internal/bootstrap"
	"gitdaily/api/internal/config"
	"gitdaily/api/internal/platform/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("project task command failed", "error", err)
		os.Exit(1)
	}
}
func run() error {
	kindArg := flag.String("type", "", "metadata, readme, description or search")
	project := flag.String("project", "", "stable owner/repository ID (list and request)")
	flag.Parse()
	if flag.NArg() > 1 {
		return fmt.Errorf("put flags before the command: [--type TYPE] [--project ID] list|request|run")
	}
	command := flag.Arg(0)
	if command == "" {
		command = "list"
	}
	if command != "list" && command != "request" && command != "run" {
		return fmt.Errorf("use [--type TYPE] [--project ID] list|request|run")
	}
	kind := projecttasksapp.Kind(*kindArg)
	if (command != "list" || kind != "") && !projecttasksapp.ValidKind(kind) {
		return fmt.Errorf("--type must be metadata, readme, description or search")
	}
	if command == "request" && *project == "" {
		return fmt.Errorf("request requires --project")
	}
	if command == "run" && *project != "" {
		return fmt.Errorf("run processes one due batch; use --project with request to enqueue a project first")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if command == "run" {
		mode := app.Mode{}
		switch kind {
		case projecttasksapp.Metadata:
			mode.SyncProjects = true
		case projecttasksapp.Readme:
			mode.SyncReadmes = true
		case projecttasksapp.Description:
			mode.GenerateDescriptions = true
		case projecttasksapp.Search:
			mode.IndexSearch = true
		}
		return app.Run(ctx, cfg, mode)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer postgres.Close(db)
	repo := projecttasksdb.NewRepository(db)
	if command == "request" {
		if err := repo.Request(ctx, *project, kind); err != nil {
			return err
		}
		fmt.Printf("Requested %s for %s (existing descriptions are preserved)\n", kind, *project)
		return nil
	}
	rows, err := repo.List(ctx, *project)
	if err != nil {
		return err
	}
	out := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(out, "PROJECT\tTYPE\tSTATUS\tFAILURES\tLAST SUCCESS\tNEXT RUN\tOUTCOME\tERROR")
	for _, v := range rows {
		if kind != "" && v.Kind != kind {
			continue
		}
		fmt.Fprintf(out, "%s\t%s\t%s\t%d\t%s\t%s\t%s\t%s\n", v.ProjectID, v.Kind, v.Status, v.FailureCount, stamp(v.LastSucceededAt), stamp(v.NextRunAt), v.LastResult, v.LastError)
	}
	return out.Flush()
}
func stamp(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.Format(time.RFC3339)
}

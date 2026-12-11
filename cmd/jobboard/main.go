// Command jobboard runs the Job Boards API: a local-only service that searches
// public job boards for US-eligible, remote-friendly tech jobs.
//
// This is the composition root: the only place that constructs real adapters
// and wires them into the use cases.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/protometheus/job-board-backend/internal/adapter/boards"
	"github.com/protometheus/job-board-backend/internal/adapter/httpapi"
	"github.com/protometheus/job-board-backend/internal/adapter/ollama"
	"github.com/protometheus/job-board-backend/internal/adapter/resumetext"
	"github.com/protometheus/job-board-backend/internal/adapter/storage/sqlite"
	"github.com/protometheus/job-board-backend/internal/config"
	"github.com/protometheus/job-board-backend/internal/usecase"
)

const historyRetention = 180 * 24 * time.Hour

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	startedAt := time.Now()
	cfg := config.Load(os.Getenv)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sqlite.Open(cfg.DBPath(), time.Now)
	if err != nil {
		return err
	}
	defer db.Close()

	cache, history, resumes := db.Cache(), db.History(), db.Resumes()
	// Every run starts with an empty cache so results are never stale after a restart.
	cleared, err := cache.Clear(ctx)
	if err != nil {
		return err
	}
	log.Info("cache reset on startup", "entries", cleared)
	// The resume is personal data and lives only until the next restart.
	removed, err := resumes.Delete(ctx)
	if err != nil {
		return err
	}
	log.Info("resume reset on startup", "removed", removed)
	// The posting history persists (it's how reposts are detected); only old rows go.
	if _, err := history.PurgeOlderThan(ctx, time.Now().Add(-historyRetention)); err != nil {
		return err
	}

	search := usecase.NewBoardSearch(usecase.BoardSearchDeps{
		Sources:  boards.All(boards.NewClient(15 * time.Second)),
		Cache:    cache,
		History:  history,
		Resumes:  resumes,
		Now:      time.Now,
		PageSize: cfg.PageSize,
		Log:      log,
	})

	resume := usecase.NewResumeService(usecase.ResumeDeps{Store: resumes, Extract: resumetext.Extractor{}, Now: time.Now, Log: log})

	review := usecase.NewReviewService(reviewer(cfg, log))

	status := usecase.NewStatusService(usecase.StatusDeps{Search: search, Storage: db, Now: time.Now,
		StartedAt: startedAt, Version: version(), Log: log})

	srv := &http.Server{
		Addr: cfg.Addr(),
		Handler: httpapi.NewHandler(httpapi.Deps{Search: search, Status: status, Resumes: resume, Reviews: review,
			AllowedHosts: cfg.AllowedHosts(), AllowedOrigins: cfg.AllowedOrigins, Log: log}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      90 * time.Second, // a cold search fans out to 15 boards
		IdleTimeout:       60 * time.Second,
	}

	go purgeExpiredHourly(ctx, cache, log)

	errCh := make(chan error, 1)
	go func() {
		log.Info("Job Boards API listening", "addr", "http://"+cfg.Addr())
		if !cfg.IsLocalOnly() {
			log.Warn("not bound to localhost: job data is reachable from the network")
		}
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func purgeExpiredHourly(ctx context.Context, cache usecase.Cache, log *slog.Logger) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := cache.PurgeExpired(ctx); err != nil {
				log.Warn("purging expired cache entries failed", "err", err)
			}
		}
	}
}

// version identifies the running build: the Go version plus the VCS revision
// when the binary was built from a git checkout (go build stamps it).
func version() string {
	v := runtime.Version()
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return v
	}
	rev, dirty := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if rev == "" {
		return v
	}
	if dirty {
		rev += "-dirty"
	}
	return v + " · " + rev
}

// reviewer picks the resume reviewer: the rules, or a local model with the
// rules as its fallback when REVIEW_MODE=llm.
func reviewer(cfg config.Config, log *slog.Logger) usecase.Reviewer {
	if !cfg.ReviewWithLLM {
		return usecase.RuleReviewer{}
	}
	log.Info("resume review by local model", "model", cfg.OllamaModel, "url", cfg.OllamaURL)
	return usecase.FallbackReviewer{Primary: ollama.New(cfg.OllamaURL, cfg.OllamaModel),
		Fallback: usecase.RuleReviewer{}, Log: log}
}

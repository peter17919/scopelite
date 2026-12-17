package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"scopelite/internal/api"
	"scopelite/internal/engine"
	"scopelite/internal/seed"
	"scopelite/internal/store"
)

//go:embed all:web/dist
var embeddedFS embed.FS

// version is overridable with -ldflags "-X main.version=...".
var version = "0.1.0"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func main() {
	addr := flag.String("addr", env("SCOPELITE_ADDR", "127.0.0.1:8787"), "HTTP listen address")
	dataDir := flag.String("data", env("SCOPELITE_DATA", "data"), "data directory (uploaded dictionaries, temp files)")
	dbDSN := flag.String("db", env("SCOPELITE_DATABASE_URL", ""), "database URL: postgres://... (production) or a SQLite file path (local fallback)")
	migrateFrom := flag.String("migrate-from", "", "import a legacy SQLite database into the target -db database, then exit")
	parallel := flag.Int("parallel", envInt("SCOPELITE_MAX_PARALLEL", 2), "maximum concurrent scan tasks")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatalf("create data dir: %v", err)
	}
	dbTarget := *dbDSN
	if dbTarget == "" {
		dbTarget = filepath.Join(*dataDir, "scopelite.db")
	}
	st, err := store.Open(dbTarget)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	if *migrateFrom != "" {
		report, err := st.MigrateFromSQLite(*migrateFrom)
		if err != nil {
			log.Fatalf("migrate from SQLite: %v", err)
		}
		log.Printf("SQLite → %s 迁移完成：%v", st.Backend(), report.Tables)
		_ = st.Close()
		return
	}
	st.SetDataDir(*dataDir)
	if err := st.EnsureDictDir(); err != nil {
		log.Printf("warn: create dictionary dir: %v", err)
	}
	defer st.Close()

	if err := seed.Run(st); err != nil {
		log.Fatalf("seed database: %v", err)
	}
	// Upgrade legacy dictionary values ("small"/"common") written by older builds.
	if err := engine.CanonicalizeLegacyDicts(st); err != nil {
		log.Printf("warn: canonicalize legacy dictionaries: %v", err)
	}
	// Tasks that were mid-flight when the previous process stopped cannot resume.
	if err := st.InterruptStaleTasks(); err != nil {
		log.Printf("warn: mark stale tasks: %v", err)
	}

	dist, err := fs.Sub(embeddedFS, "web/dist")
	if err != nil {
		log.Fatalf("embedded frontend missing: %v", err)
	}
	mgr := engine.NewManager(st, *parallel)
	srv, err := api.New(st, mgr, dist, version)
	if err != nil {
		log.Fatalf("init api: %v", err)
	}
	srv.StartScheduler()

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("ScopeLite %s listening on %s  (database: %s, data: %s, max parallel tasks: %d)", version, *addr, st.Backend(), *dataDir, *parallel)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}

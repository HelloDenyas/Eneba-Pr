package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/auth"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/cart"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/catalog"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/health"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/homepage"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/orders"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}

	var assets fs.FS
	var index []byte
	if cfg.staticDir != "" {
		assets = os.DirFS(cfg.staticDir)
		index, err = fs.ReadFile(assets, "index.html")
		if err != nil || len(index) == 0 {
			return errors.New("could not load the compiled storefront index")
		}
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg.pool)
	if err != nil {
		return errors.New("could not initialize the database pool")
	}
	defer pool.Close()

	authService, err := auth.New(pool, cfg.origin, cfg.cookieSecure, cfg.render)
	if err != nil {
		return err
	}

	router := chi.NewRouter()
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpjson.Error(w, http.StatusNotFound, "endpoint not found")
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		httpjson.Error(w, http.StatusMethodNotAllowed, "method not allowed")
	})
	router.Route("/api", func(api chi.Router) {
		api.Get("/health", health.Check(pool))
		catalog.Mount(api, pool)
		cart.Mount(api, pool)
		homepage.Mount(api, pool)
		authService.Mount(api)
		orders.Mount(api, pool, authService)
	})

	server := &http.Server{
		Addr: cfg.addr, Handler: webHandler(router, assets, index, cfg.production),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second,
		IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		// Application logging omits arbitrary panic values and request metadata.
		ErrorLog: log.New(io.Discard, "", 0),
	}
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("server listening address=%s storefront=%t production=%t", cfg.addr, assets != nil, cfg.production)
		serverErrors <- server.ListenAndServe()
	}()
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return errors.New("could not serve HTTP")
		}
		return nil
	case <-ctx.Done():
		stop()
		log.Print("server draining")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return errors.New("server shutdown exceeded its deadline")
		}
		log.Print("server stopped")
		return nil
	}
}

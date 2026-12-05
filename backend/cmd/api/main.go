package main

import (
	"context"
	"errors"
	"fmt"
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

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()

	authService, err := auth.New(pool, os.Getenv("AUTH_ORIGIN"), os.Getenv("AUTH_COOKIE_SECURE"))
	if err != nil {
		return err
	}

	router := chi.NewRouter()
	router.Route("/api", func(api chi.Router) {
		api.Get("/health", health.Check(pool))
		catalog.Mount(api, pool)
		cart.Mount(api, pool)
		homepage.Mount(api, pool)
		authService.Mount(api)
		orders.Mount(api, pool, authService)
	})

	server := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("API listening on %s", addr)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		return fmt.Errorf("serve API: %w", err)
	case <-ctx.Done():
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("shut down API: %w", err)
		}
		return nil
	}
}

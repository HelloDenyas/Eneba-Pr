package main

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type config struct {
	addr, origin, cookieSecure, staticDir string
	production, render                    bool
	pool                                  *pgxpool.Config
}

func loadConfig(getenv func(string) string) (config, error) {
	c := config{addr: getenv("API_ADDR"), origin: getenv("AUTH_ORIGIN"),
		cookieSecure: getenv("AUTH_COOKIE_SECURE"), staticDir: getenv("STATIC_DIR")}
	switch getenv("APP_ENV") {
	case "", "development":
	case "production":
		c.production = true
	case "render":
		c.production, c.render = true, true
		if getenv("RENDER") != "true" || getenv("RENDER_SERVICE_TYPE") != "web" {
			return config{}, errors.New("APP_ENV=render requires a Render web service")
		}
	default:
		return config{}, errors.New("APP_ENV must be development, production or render")
	}

	if c.addr == "" {
		c.addr = "127.0.0.1:8080"
	}
	if port := getenv("PORT"); port != "" || c.production {
		if port == "" {
			port = "10000"
		}
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 || strconv.FormatUint(number, 10) != port {
			return config{}, errors.New("PORT must be a valid TCP port")
		}
		c.addr = net.JoinHostPort("0.0.0.0", port)
	}

	databaseURL := getenv("DATABASE_URL")
	if databaseURL == "" {
		return config{}, errors.New("DATABASE_URL is required")
	}
	if c.production {
		origin, err := url.Parse(c.origin)
		if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
			c.origin != "https://"+origin.Host {
			return config{}, errors.New("production AUTH_ORIGIN must be an HTTPS origin without a path")
		}
		if c.cookieSecure != "true" {
			return config{}, errors.New("production AUTH_COOKIE_SECURE must be true")
		}
		if c.staticDir == "" {
			return config{}, errors.New("production STATIC_DIR is required")
		}
		if c.render {
			hostname := getenv("RENDER_EXTERNAL_HOSTNAME")
			if !strings.HasSuffix(hostname, ".onrender.com") || c.origin != "https://"+hostname {
				return config{}, errors.New("Render AUTH_ORIGIN must match the service's public onrender.com URL")
			}
		}
		parsed, err := url.Parse(databaseURL)
		if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") ||
			parsed.Hostname() == "" || parsed.Query().Get("sslmode") != "verify-full" {
			return config{}, errors.New("production DATABASE_URL must be a PostgreSQL URL with sslmode=verify-full")
		}
	}

	pool, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return config{}, errors.New("invalid database configuration")
	}
	if c.production {
		// Reject plaintext fallbacks even if other pgx connection options are supplied.
		if pool.ConnConfig.TLSConfig == nil || pool.ConnConfig.TLSConfig.InsecureSkipVerify {
			return config{}, errors.New("production PostgreSQL must verify the server certificate and hostname")
		}
		for _, fallback := range pool.ConnConfig.Fallbacks {
			if fallback.TLSConfig == nil || fallback.TLSConfig.InsecureSkipVerify {
				return config{}, errors.New("production PostgreSQL fallbacks must verify TLS")
			}
		}
	}
	pool.MaxConns = 5
	pool.MinConns = 0
	pool.MinIdleConns = 0
	pool.MaxConnIdleTime = time.Minute
	pool.MaxConnLifetime = 30 * time.Minute
	pool.ConnConfig.ConnectTimeout = 5 * time.Second
	c.pool = pool
	return c, nil
}

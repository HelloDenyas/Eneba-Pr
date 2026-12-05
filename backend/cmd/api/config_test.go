package main

import (
	"strings"
	"testing"
	"time"
)

func TestConfiguration(t *testing.T) {
	base := map[string]string{
		"APP_ENV": "production", "PORT": "9123", "AUTH_ORIGIN": "https://shop.example",
		"AUTH_COOKIE_SECURE": "true", "STATIC_DIR": "/test/public",
		"DATABASE_URL": "postgres://buyer:secret-value@database.example/demo?sslmode=verify-full&pool_max_conns=90&pool_min_conns=20",
	}
	load := func(overrides map[string]string) (config, error) {
		return loadConfig(func(k string) string {
			if value, ok := overrides[k]; ok {
				return value
			}
			return base[k]
		})
	}
	c, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.addr != "0.0.0.0:9123" || c.pool.MaxConns != 5 || c.pool.MinConns != 0 || c.pool.MinIdleConns != 0 || c.pool.ConnConfig.ConnectTimeout != 5*time.Second || !c.production || c.render {
		t.Fatal("wrong production defaults or pool limits")
	}
	for _, tc := range []map[string]string{
		{"APP_ENV": "typo"}, {"APP_ENV": "render"},
		{"AUTH_ORIGIN": ""}, {"AUTH_ORIGIN": "http://shop.example"}, {"AUTH_ORIGIN": "https://shop.example/search"},
		{"AUTH_ORIGIN": "https://secret-value@shop.example"}, {"AUTH_COOKIE_SECURE": ""}, {"AUTH_COOKIE_SECURE": "false"},
		{"STATIC_DIR": ""}, {"PORT": "65536"}, {"PORT": "0"},
		{"DATABASE_URL": ""}, {"DATABASE_URL": "postgres://buyer:secret-value@database.example/demo?sslmode=disable"},
		{"DATABASE_URL": "postgres://buyer:secret-value@database.example/demo?sslmode=require"},
		{"DATABASE_URL": "%%%secret-value"},
	} {
		_, err := load(tc)
		if err == nil || strings.Contains(err.Error(), "secret-value") {
			t.Fatal("expected a sanitized configuration failure")
		}
	}
	render, err := load(map[string]string{"APP_ENV": "render", "RENDER": "true", "RENDER_SERVICE_TYPE": "web",
		"RENDER_EXTERNAL_HOSTNAME": "keyframe.onrender.com", "AUTH_ORIGIN": "https://keyframe.onrender.com", "PORT": ""})
	if err != nil || !render.render || render.addr != "0.0.0.0:10000" {
		t.Fatal("Render defaults failed")
	}
	dev, err := load(map[string]string{"APP_ENV": "", "PORT": "", "STATIC_DIR": "", "AUTH_ORIGIN": "", "AUTH_COOKIE_SECURE": "false",
		"DATABASE_URL": "postgres://buyer:example@localhost/demo?sslmode=disable"})
	if err != nil || dev.addr != "127.0.0.1:8080" || dev.production {
		t.Fatal("development defaults failed")
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestImportFromMockIGDB(t *testing.T) {
	plan := []gamePlan{{
		slug: "example", cents: 1099, variants: []variantPlan{{6, "GLOBAL"}, {130, "EU"}}, banner: "Example demo",
	}}
	var requests atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if r.Method != http.MethodPost || r.URL.RawQuery != "" ||
				r.FormValue("client_id") != "mock-id" || r.FormValue("client_secret") != "mock-secret" ||
				r.FormValue("grant_type") != "client_credentials" {
				t.Error("unexpected OAuth request")
			}
			io.WriteString(w, `{"access_token":"mock-token"}`)
		case "/games":
			raw, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer mock-token" ||
				r.Header.Get("Client-ID") != "mock-id" || !strings.Contains(string(raw), `where slug = ("example")`) {
				t.Error("unexpected IGDB request")
			}
			if requests.Add(1) == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_ = json.NewEncoder(w).Encode([]igdbGame{{
				Slug: "example", Name: "Traveler's Tale", Summary: "A trail.\nA detour.",
				Cover: igdbImage{ImageID: "co123"}, Platforms: []int{6, 130},
				Artworks: []igdbImage{{ImageID: "portrait", Width: 700, Height: 1000}, {ImageID: "wideLogo", Width: 1920, Height: 1080}},
				Screenshots: []igdbImage{
					{ImageID: "scbeta", Width: 1280, Height: 720},
					{ImageID: "scalpha", Width: 1280, Height: 720},
				},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mock.Close()

	client := igdbClient{http: mock.Client(), tokenURL: mock.URL + "/token", gamesURL: mock.URL + "/games"}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	games, err := client.fetchGames(ctx, "mock-id", "mock-secret", plan)
	if err != nil {
		t.Fatal(err)
	}
	output, err := renderSeed(plan, games)
	if err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Fatal("expected one retry after HTTP 429")
	}
	for _, want := range []string{
		"'Traveler''s Tale'", "'A trail. A detour.'", "example-pc-global", "example-nintendo-switch-eu",
		"/t_cover_big_2x/co123.jpg", "/t_screenshot_huge/scalpha.jpg", "DEMO-FAKE-",
	} {
		if !bytes.Contains(output, []byte(want)) {
			t.Errorf("missing expected SQL content %q", want)
		}
	}
	for _, secret := range []string{"mock-id", "mock-secret", "mock-token"} {
		if bytes.Contains(output, []byte(secret)) {
			t.Error("credentials appeared in output")
		}
	}
}

func TestImportRejectsIncompleteMetadata(t *testing.T) {
	plan := []gamePlan{{slug: "example", variants: []variantPlan{{6, "GLOBAL"}}, banner: "Featured"}}
	complete := igdbGame{
		Slug: "example", Name: "Example", Summary: "A summary", Cover: igdbImage{ImageID: "cover"},
		Platforms: []int{6}, Artworks: []igdbImage{{ImageID: "art", Width: 1920, Height: 1080}},
	}
	for _, test := range []struct {
		name   string
		change func(*igdbGame)
		want   string
	}{
		{"missing game", func(game *igdbGame) { game.Slug = "other" }, "game is missing"},
		{"blank summary", func(game *igdbGame) { game.Summary = " " }, "name, summary or cover"},
		{"unsafe image ID", func(game *igdbGame) { game.Cover.ImageID = "../not-image" }, "name, summary or cover"},
		{"unsupported platform", func(game *igdbGame) { game.Platforms = []int{130} }, "platform 6"},
		{"missing landscape", func(game *igdbGame) { game.Artworks = nil }, "no suitable landscape"},
	} {
		t.Run(test.name, func(t *testing.T) {
			game := complete
			test.change(&game)
			data, err := renderSeed(plan, []igdbGame{game})
			if err == nil || !strings.Contains(err.Error(), test.want) || data != nil {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}

func TestPublicCatalogPlanRendersDeterministically(t *testing.T) {
	games := make([]igdbGame, 0, len(catalogPlan))
	var variants, banners int
	for _, entry := range catalogPlan {
		variants += len(entry.variants)
		game := igdbGame{Slug: entry.slug, Name: entry.slug, Summary: "Mock summary", Cover: igdbImage{ImageID: "cover"}}
		if entry.banner != "" {
			banners++
			game.Artworks = []igdbImage{{ImageID: "art", Width: 1280, Height: 720}}
		}
		for _, variant := range entry.variants {
			game.Platforms = append(game.Platforms, variant.platformID)
		}
		games = append(games, game)
	}
	if len(games) != 15 || variants != 40 || banners != 3 {
		t.Fatalf("plan contains %d games, %d variants, %d banners", len(games), variants, banners)
	}
	first, err := renderSeed(catalogPlan, games)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range catalogPlan {
		if entry.banner != "" && (!bytes.Contains(first, []byte(imageURL("screenshot_huge", entry.bannerImageID))) || !bytes.Contains(first, []byte(strings.ReplaceAll(entry.bannerSubtitle, "'", "''")))) {
			t.Fatalf("missing curated banner image or subtitle for %s", entry.slug)
		}
	}
	slices.Reverse(games)
	second, err := renderSeed(catalogPlan, games)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("output changed with IGDB response order")
	}
}

func TestHTTPFailuresDoNotDiscloseBodiesOrCredentials(t *testing.T) {
	for _, test := range []struct {
		name, expected string
		handle         http.HandlerFunc
	}{
		{"auth rejected", "HTTP 401", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, "mock-secret")
		}},
		{"invalid JSON", "valid JSON", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "mock-secret")
		}},
		{"long rate-limit delay", "longer retry delay", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "180")
			w.WriteHeader(http.StatusTooManyRequests)
		}},
		{"timeout", "timed out", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(120 * time.Millisecond)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			mock := httptest.NewServer(test.handle)
			defer mock.Close()
			httpClient := mock.Client()
			httpClient.Timeout = 80 * time.Millisecond
			client := igdbClient{http: httpClient, tokenURL: mock.URL}
			_, err := client.fetchGames(context.Background(), "mock-id", "mock-secret", catalogPlan)
			if err == nil || !strings.Contains(err.Error(), test.expected) || strings.Contains(err.Error(), "mock-") {
				t.Fatalf("unexpected HTTP error: %v", err)
			}
		})
	}
}

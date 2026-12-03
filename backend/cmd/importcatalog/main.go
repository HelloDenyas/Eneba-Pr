// Command importcatalog regenerates the development-only catalog seed from IGDB.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	output := flag.String("out", "seeds/demo_catalog.sql", "path for the generated SQL seed")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()

	if err := run(ctx, *output); err != nil {
		fmt.Fprintln(os.Stderr, "importcatalog:", err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "Wrote demo catalog to", *output)
}

func run(ctx context.Context, output string) error {
	clientID := strings.TrimSpace(os.Getenv("TWITCH_CLIENT_ID"))
	clientSecret := strings.TrimSpace(os.Getenv("TWITCH_CLIENT_SECRET"))
	if clientID == "" || clientSecret == "" {
		return errors.New("set TWITCH_CLIENT_ID and TWITCH_CLIENT_SECRET in the command environment")
	}

	client := igdbClient{
		http: &http.Client{
			Timeout: 12 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		tokenURL: "https://id.twitch.tv/oauth2/token",
		gamesURL: "https://api.igdb.com/v4/games",
	}
	games, err := client.fetchGames(ctx, clientID, clientSecret, catalogPlan)
	if err != nil {
		return err
	}
	seed, err := renderSeed(catalogPlan, games)
	if err != nil {
		return err
	}
	return writeSeedFile(output, seed)
}

func writeSeedFile(output string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(output), ".demo-catalog-*.sql")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), output)
}

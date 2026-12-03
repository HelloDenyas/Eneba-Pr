package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type igdbClient struct {
	http     *http.Client
	tokenURL string
	gamesURL string
}

type igdbImage struct {
	ImageID string `json:"image_id"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

type igdbGame struct {
	Slug        string      `json:"slug"`
	Name        string      `json:"name"`
	Summary     string      `json:"summary"`
	Platforms   []int       `json:"platforms"`
	Cover       igdbImage   `json:"cover"`
	Artworks    []igdbImage `json:"artworks"`
	Screenshots []igdbImage `json:"screenshots"`
}

func (c igdbClient) fetchGames(ctx context.Context, id, secret string, plan []gamePlan) ([]igdbGame, error) {
	form := url.Values{
		"client_id": {id}, "client_secret": {secret}, "grant_type": {"client_credentials"},
	}
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := c.postJSON(ctx, "Twitch authentication", c.tokenURL, form.Encode(), http.Header{
		"Content-Type": {"application/x-www-form-urlencoded"},
	}, &token); err != nil {
		return nil, err
	}
	if strings.TrimSpace(token.AccessToken) == "" {
		return nil, errors.New("Twitch authentication: access token missing")
	}

	slugs := make([]string, 0, len(plan))
	for _, game := range plan {
		slugs = append(slugs, strconv.Quote(game.slug))
	}
	query := "fields slug,name,summary,platforms,cover.image_id,artworks.image_id,artworks.width,artworks.height," +
		"screenshots.image_id,screenshots.width,screenshots.height; where slug = (" +
		strings.Join(slugs, ",") + "); limit " + strconv.Itoa(len(plan)) + ";"

	var games []igdbGame
	err := c.postJSON(ctx, "IGDB games", c.gamesURL, query, http.Header{
		"Content-Type":  {"text/plain"},
		"Client-Id":     {id},
		"Authorization": {"Bearer " + token.AccessToken},
	}, &games)
	return games, err
}

func (c igdbClient) postJSON(ctx context.Context, stage, endpoint, body string, headers http.Header, result any) error {
	const attempts = 3
	const maxResponse = 2 << 20

	for attempt := 0; attempt < attempts; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
		if err != nil {
			return fmt.Errorf("%s: could not create request", stage)
		}
		request.Header = headers.Clone()
		request.Header.Set("Accept", "application/json")

		response, err := c.http.Do(request)
		if err != nil {
			var networkError net.Error
			if errors.As(err, &networkError) && networkError.Timeout() || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("%s: request timed out", stage)
			}
			if ctx.Err() != nil {
				return fmt.Errorf("%s: request canceled", stage)
			}
			return fmt.Errorf("%s: HTTP request failed", stage)
		}

		if response.StatusCode == http.StatusOK {
			raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
			response.Body.Close()
			if err != nil || len(raw) > maxResponse || json.Unmarshal(raw, result) != nil {
				return fmt.Errorf("%s: could not read a valid JSON response", stage)
			}
			return nil
		}

		status := response.StatusCode
		retryAfter := response.Header.Get("Retry-After")
		response.Body.Close()
		if attempt == attempts-1 || (status != http.StatusTooManyRequests && status < 500) {
			return fmt.Errorf("%s: HTTP %d", stage, status)
		}
		delay := max(time.Second<<attempt, retryDelay(retryAfter, time.Now()))
		if delay > 15*time.Second {
			return fmt.Errorf("%s: HTTP %d, server requested a longer retry delay", stage, status)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%s: retry interrupted: %w", stage, ctx.Err())
		case <-timer.C:
		}
	}
	return fmt.Errorf("%s: attempts exhausted", stage)
}

func retryDelay(value string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		return time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil {
		return max(0, date.Sub(now))
	}
	return 0
}

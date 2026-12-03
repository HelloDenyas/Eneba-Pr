package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"text/template"
)

type variantPlan struct {
	platformID int
	region     string
}

type gamePlan struct {
	slug           string
	cents          int
	variants       []variantPlan
	banner         string
	bannerSubtitle string
	bannerImageID  string
}

type seedVariant struct {
	Slug, Name, Summary, Cover, Platform, Region string
	Price, Rank                                  int
}

type seedBanner struct {
	Slug, Title, Subtitle, Target, Image string
	Position                             int
}

type seedData struct {
	Variants []seedVariant
	Banners  []seedBanner
}

var platformNames = map[int]string{
	6: "pc", 48: "playstation-4", 49: "xbox-one", 130: "nintendo-switch",
	167: "playstation-5", 169: "xbox-series",
}

var imageIDPattern = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

//go:embed seed.sql.tmpl
var seedSQL string

var seedTemplate = template.Must(template.New("seed").Funcs(template.FuncMap{
	"sql": func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" },
}).Parse(seedSQL))

func renderSeed(plan []gamePlan, games []igdbGame) ([]byte, error) {
	bySlug := make(map[string]igdbGame, len(games))
	for _, game := range games {
		if _, exists := bySlug[game.Slug]; exists {
			return nil, fmt.Errorf("IGDB returned a duplicate game slug")
		}
		bySlug[game.Slug] = game
	}

	var data seedData
	for _, entry := range plan {
		game, found := bySlug[entry.slug]
		if !found {
			return nil, fmt.Errorf("%s: IGDB game is missing", entry.slug)
		}
		name := strings.Join(strings.Fields(game.Name), " ")
		summary := strings.Join(strings.Fields(game.Summary), " ")
		if name == "" || summary == "" || strings.ContainsRune(name+summary, 0) || !imageIDPattern.MatchString(game.Cover.ImageID) {
			return nil, fmt.Errorf("%s: IGDB name, summary or cover is missing or invalid", entry.slug)
		}

		for _, variant := range entry.variants {
			platform, known := platformNames[variant.platformID]
			if !known || !slices.Contains(game.Platforms, variant.platformID) {
				return nil, fmt.Errorf("%s: IGDB does not list platform %d", entry.slug, variant.platformID)
			}
			data.Variants = append(data.Variants, seedVariant{
				Slug: entry.slug + "-" + platform + "-" + strings.ToLower(variant.region),
				Name: name, Summary: summary, Cover: imageURL("cover_big_2x", game.Cover.ImageID),
				Platform: platform, Region: variant.region, Price: entry.cents,
				Rank: len(data.Variants) + 1,
			})
		}
		if entry.banner != "" {
			art := entry.bannerImageID
			if art != "" && !imageIDPattern.MatchString(art) {
				return nil, fmt.Errorf("%s: invalid curated banner image ID", entry.slug)
			}
			if art == "" {
				art = landscapeImage(game.Screenshots)
			}
			if art == "" {
				art = landscapeImage(game.Artworks)
			}
			if art == "" {
				return nil, fmt.Errorf("%s: IGDB has no suitable landscape artwork or screenshot", entry.slug)
			}
			data.Banners = append(data.Banners, seedBanner{
				Slug: "demo-" + entry.slug, Title: entry.banner, Subtitle: entry.bannerSubtitle, Image: imageURL("screenshot_huge", art),
				Target: data.Variants[len(data.Variants)-len(entry.variants)].Slug, Position: len(data.Banners) + 1,
			})
		}
	}

	var output bytes.Buffer
	if err := seedTemplate.Execute(&output, data); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func landscapeImage(images []igdbImage) string {
	var best igdbImage
	var bestArea int64
	for _, image := range images {
		if !imageIDPattern.MatchString(image.ImageID) || image.Width < 640 || image.Height < 360 ||
			int64(image.Width)*2 < int64(image.Height)*3 {
			continue
		}
		area := int64(image.Width) * int64(image.Height)
		if area > bestArea || (area == bestArea && image.ImageID < best.ImageID) {
			best, bestArea = image, area
		}
	}
	return best.ImageID
}

func imageURL(size, id string) string {
	return "https://images.igdb.com/igdb/image/upload/t_" + size + "/" + id + ".jpg"
}

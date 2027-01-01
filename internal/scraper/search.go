package scraper

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	"watchit/internal/model"
)

type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*f = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	*f = flexString(string(b))
	return nil
}

type rawSearchHit struct {
	PostID    flexString `json:"post_id"`
	Title     flexString `json:"title"`
	TitleFA   flexString `json:"title_fa"`
	URL       flexString `json:"url"`
	Image     flexString `json:"image"`
	Rating    flexString `json:"rating"`
	Year      flexString `json:"year"`
	Type      flexString `json:"type"`
	MetaData  flexString `json:"meta_data"`
	IsDubbed  bool       `json:"is_dubbled"`
	IsHardsub bool       `json:"is_hardsub"`
}

// Search queries /quick-search?q=<query>&sort=modified_at%3Adesc and merges unique results
// from the embedded secondary archive (using IMDb posters for archive-only items).
func (c *Client) Search(ctx context.Context, query string) ([]model.SearchItem, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	pathAndQuery := fmt.Sprintf("/quick-search?q=%s&sort=modified_at%%3Adesc", url.QueryEscape(query))
	body, _, err := c.fetchSiteWithFailover(ctx, pathAndQuery, 2*time.Minute, "application/json, text/plain, */*", isValidSearchJSON)
	if err != nil {
		if archOnly := mergeSearchWithArchive(nil, query); len(archOnly) > 0 {
			return archOnly, nil
		}
		return nil, err
	}
	f2mItems, parseErr := c.ParseSearchJSON(body)
	if parseErr != nil {
		if archOnly := mergeSearchWithArchive(nil, query); len(archOnly) > 0 {
			return archOnly, nil
		}
		return nil, parseErr
	}
	return mergeSearchWithArchive(f2mItems, query), nil
}

func isValidSearchJSON(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return true
	}
	if trimmed[0] != '[' {
		return false
	}
	var hits []rawSearchHit
	return json.Unmarshal(trimmed, &hits) == nil
}

// ParseSearchJSON decodes the Meilisearch-backed quick-search JSON array.
func (c *Client) ParseSearchJSON(data []byte) ([]model.SearchItem, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, nil
	}
	var hits []rawSearchHit
	if err := json.Unmarshal(trimmed, &hits); err != nil {
		return nil, fmt.Errorf("parse search json: %w", err)
	}
	out := make([]model.SearchItem, 0, len(hits))
	for _, h := range hits {
		if isSearchPersonOrNonMedia(h) {
			continue
		}
		itemType := "movie"
		if strings.EqualFold(string(h.Type), "series") || strings.Contains(string(h.URL), "/series/") {
			itemType = "series"
		}
		rating := strings.TrimSpace(string(h.Rating))
		if rating == "0" {
			rating = ""
		}
		year := strings.TrimSpace(string(h.Year))
		if year == "0" {
			year = ""
		}
		out = append(out, model.SearchItem{
			ID:        string(h.PostID),
			Title:     cleanText(string(h.Title)),
			TitleFA:   cleanText(string(h.TitleFA)),
			URL:       c.ResolvePageURL(string(h.URL)),
			PosterURL: c.ResolveImageURL(string(h.Image)),
			Rating:    rating,
			Year:      year,
			Type:      itemType,
			MetaData:  cleanText(string(h.MetaData)),
			IsDubbed:  h.IsDubbed,
			IsHardsub: h.IsHardsub,
		})
	}
	return out, nil
}

func isSearchPersonOrNonMedia(h rawSearchHit) bool {
	u := strings.ToLower(strings.TrimSpace(string(h.URL)))
	if u == "" {
		return true
	}
	for _, seg := range []string{
		"/actors/", "/actor/",
		"/directors/", "/director/",
		"/persons/", "/person/",
		"/writers/", "/stars/",
		"/genres/", "/collection/",
	} {
		if strings.Contains(u, seg) {
			return true
		}
	}
	typ := strings.ToLower(strings.TrimSpace(string(h.Type)))
	if typ != "" && typ != "post" && typ != "movie" && typ != "series" {
		return true
	}
	if typ == "" {
		meta := cleanText(string(h.MetaData))
		if meta == "بازیگر" || meta == "کارگردان" || meta == "نویسنده" {
			return true
		}
	}
	return false
}

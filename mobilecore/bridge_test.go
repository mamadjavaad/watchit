package mobilecore

import (
	"encoding/json"
	"strings"
	"testing"
	"watchit/internal/history"
	"watchit/internal/model"
)

func TestInitHistoryAndSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WATCHIT_DATA_DIR", dir)
	Init(dir)

	if ua := GetUserAgent(); !strings.Contains(ua, "Mozilla") {
		t.Fatalf("unexpected User-Agent: %q", ua)
	}

	if err := SaveSettingsJSON("netflix_red", "vivid"); err != nil {
		t.Fatalf("SaveSettingsJSON: %v", err)
	}
	sJSON := GetSettingsJSON()
	if !strings.Contains(sJSON, "netflix_red") || !strings.Contains(sJSON, "vivid") {
		t.Fatalf("unexpected GetSettingsJSON: %s", sJSON)
	}

	e := history.Entry{
		Key:          "series-test",
		PageURL:      "https://www.myf2mi.top/series/test/",
		Title:        "Test Show",
		ImageURL:     "https://cdn/banner.jpg",
		IsSeries:     true,
		SeasonTitle:  "فصل اول",
		EpisodeLabel: "قسمت 01",
		Quality:      "1080p",
		StreamURL:    "https://cdn/s01e01.mkv",
		Position:     120,
		Duration:     2400,
		UpdatedAt:    1000,
	}
	b, _ := json.Marshal(e)
	listJSON := UpsertHistoryJSON(string(b))
	if !strings.Contains(listJSON, "series-test") {
		t.Fatalf("expected entry in UpsertHistoryJSON: %s", listJSON)
	}

	gotJSON := GetHistoryJSON()
	if !strings.Contains(gotJSON, "قسمت 01") {
		t.Fatalf("expected persisted history: %s", gotJSON)
	}

	afterRm := RemoveHistory("series-test")
	if strings.Contains(afterRm, "series-test") {
		t.Fatalf("expected series-test removed: %s", afterRm)
	}
}

func TestBuildMobileDetailQualityTiers(t *testing.T) {
	det := &model.MediaDetail{
		URL:      "https://www.myf2mi.top/series/tulsa-king/",
		Title:    "Tulsa King",
		IsSeries: true,
		Seasons: []model.SeasonBlock{
			{
				Title: "فصل اول",
				Groups: []model.DownloadGroup{
					{
						Title: "زیرنویس فارسی",
						Kind:  "hardsub",
						Items: []model.DownloadItem{
							{Label: "قسمت 01", Quality: "WEB-DL 1080p", Encoder: "PSA", URL: "https://cdn/e01-1080.mkv", AudioKind: "hardsub"},
							{Label: "قسمت 01", Quality: "WEB-DL 720p", Encoder: "Film2Media", URL: "https://cdn/e01-720.mkv", AudioKind: "hardsub"},
						},
					},
				},
			},
		},
	}

	md := buildMobileDetail(det)
	if len(md.Seasons) != 1 || len(md.Seasons[0].Groups) != 1 {
		t.Fatalf("unexpected seasons/groups: %+v", md.Seasons)
	}
	tiers := md.Seasons[0].Groups[0].Tiers
	if len(tiers) != 2 || tiers[0].Resolution != 1080 || tiers[1].Resolution != 720 {
		t.Fatalf("unexpected tiers: %+v", tiers)
	}
}

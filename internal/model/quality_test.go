package model

import (
	"strings"
	"testing"
)

func TestCollectQualityOptionsMovie(t *testing.T) {
	detail := &MediaDetail{
		Title: "The Batman",
		MovieGroups: []DownloadGroup{
			{
				Title: "دوبله فارسی",
				Kind:  "dubbed",
				Items: []DownloadItem{
					{Label: "WEB-DL 720p", Quality: "WEB-DL 720p", Encoder: "PSA", URL: "https://cdn/bat-dub-720-psa.mkv", AudioKind: "dubbed"},
					{Label: "BluRay 1080p", Quality: "BluRay 1080p", Encoder: "Tigole", URL: "https://cdn/bat-dub-1080-tig.mkv", AudioKind: "dubbed"},
					{Label: "BluRay 1080p", Quality: "BluRay 1080p", Encoder: "YIFY", URL: "https://cdn/bat-dub-1080-yify.mkv", AudioKind: "dubbed"},
				},
			},
			{
				Title: "زیرنویس چسبیده",
				Kind:  "hardsub",
				Items: []DownloadItem{
					{Label: "WEB-DL 480p", Quality: "WEB-DL 480p", URL: "https://cdn/bat-sub-480.mkv", AudioKind: "hardsub"},
					{Label: "BluRay 1080p", Quality: "BluRay 1080p", URL: "https://cdn/bat-sub-1080.mkv", AudioKind: "hardsub"},
				},
			},
		},
	}

	cur := detail.MovieGroups[0].Items[0] // 720p dubbed
	opts, active := CollectQualityOptions(detail, nil, cur)
	if len(opts) != 5 {
		t.Fatalf("expected 5 quality options, got %d: %+v", len(opts), opts)
	}
	if opts[active].Item.URL != cur.URL {
		t.Fatalf("expected active URL %s, got %s", cur.URL, opts[active].Item.URL)
	}
	if opts[0].Resolution != 1080 || opts[len(opts)-1].Resolution != 480 {
		t.Fatalf("expected descending resolution sort, got first=%d last=%d", opts[0].Resolution, opts[len(opts)-1].Resolution)
	}
	// Same resolution + audio kind should be disambiguated by encoder
	seenLabels := make(map[string]bool)
	for _, o := range opts {
		if seenLabels[o.Label] {
			t.Fatalf("duplicate option label found: %q", o.Label)
		}
		seenLabels[o.Label] = true
	}
}

func TestCollectQualityOptionsModernSeries(t *testing.T) {
	detail := &MediaDetail{
		Title:    "Tulsa King",
		IsSeries: true,
		Seasons: []SeasonBlock{
			{
				Title: "فصل اول",
				Groups: []DownloadGroup{
					{
						Title: "زیرنویس فارسی",
						Kind:  "hardsub",
						Items: []DownloadItem{
							{Label: "قسمت 01", Quality: "WEB-DL 1080p", Encoder: "PSA", URL: "https://cdn/s01e01-1080.mkv", AudioKind: "hardsub"},
							{Label: "قسمت 02", Quality: "WEB-DL 1080p", Encoder: "PSA", URL: "https://cdn/s01e02-1080.mkv", AudioKind: "hardsub"},
							{Label: "قسمت 01", Quality: "WEB-DL 720p", Encoder: "PSA", URL: "https://cdn/s01e01-720.mkv", AudioKind: "hardsub"},
							{Label: "قسمت 02", Quality: "WEB-DL 720p", Encoder: "PSA", URL: "https://cdn/s01e02-720.mkv", AudioKind: "hardsub"},
						},
					},
					{
						Title: "دوبله فارسی",
						Kind:  "dubbed",
						Items: []DownloadItem{
							{Label: "قسمت 2", Quality: "WEB-DL 480p", URL: "https://cdn/s01e02-dub-480.mkv", AudioKind: "dubbed"},
						},
					},
				},
			},
			{
				Title: "فصل دوم",
				Groups: []DownloadGroup{
					{
						Title: "زیرنویس فارسی",
						Kind:  "hardsub",
						Items: []DownloadItem{
							{Label: "قسمت 02", Quality: "WEB-DL 1080p", URL: "https://cdn/s02e02-1080.mkv", AudioKind: "hardsub"},
						},
					},
				},
			},
		},
	}

	cur := detail.Seasons[0].Groups[0].Items[3] // S01E02 720p
	opts, active := CollectQualityOptions(detail, nil, cur)
	if len(opts) != 3 {
		t.Fatalf("expected 3 options for S01E02, got %d: %+v", len(opts), opts)
	}
	if opts[active].Item.URL != cur.URL {
		t.Fatalf("expected active %s, got %s", cur.URL, opts[active].Item.URL)
	}
	if opts[0].Resolution != 1080 || opts[1].Resolution != 720 || opts[2].Resolution != 480 {
		t.Fatalf("unexpected resolution order: %+v", opts)
	}
	// Verify each tier carries only its own tier's episode playlist
	if len(opts[0].Playlist) != 2 || opts[0].PlaylistIdx != 1 {
		t.Fatalf("expected 1080p playlist len=2 idx=1, got len=%d idx=%d", len(opts[0].Playlist), opts[0].PlaylistIdx)
	}
	if !strings.Contains(opts[2].Label, "دوبله") {
		t.Fatalf("expected dubbed tag on multi-audio option, got %q", opts[2].Label)
	}
}

func TestCollectQualityOptionsLegacyFolders(t *testing.T) {
	detail := &MediaDetail{
		Title:    "The Batman",
		IsSeries: true,
		Seasons: []SeasonBlock{
			{
				Title: "فصل اول",
				FolderLinks: []DownloadItem{
					{Label: "فصل 1 - کیفیت 1080p", URL: "https://cdn/S01/1080p/", IsFolder: true},
					{Label: "فصل 1 - کیفیت 720p", URL: "https://cdn/S01/720p/", IsFolder: true},
				},
			},
		},
	}
	folders := map[string][]DownloadItem{
		"https://cdn/S01/1080p/": {
			{Label: "The.Batman.S01E01.1080p.mkv", URL: "https://cdn/S01/1080p/S01E01.mkv"},
			{Label: "The.Batman.S01E02.1080p.mkv", URL: "https://cdn/S01/1080p/S01E02.mkv"},
		},
		"https://cdn/S01/720p/": {
			{Label: "The.Batman.S01E01.720p.mkv", URL: "https://cdn/S01/720p/S01E01.mkv"},
			{Label: "The.Batman.S01E02.720p.mkv", URL: "https://cdn/S01/720p/S01E02.mkv"},
		},
	}

	cur := folders["https://cdn/S01/720p/"][1]
	opts, active := CollectQualityOptions(detail, folders, cur)
	if len(opts) != 2 {
		t.Fatalf("expected 2 folder quality options for S01E02, got %d: %+v", len(opts), opts)
	}
	if opts[active].Item.URL != cur.URL {
		t.Fatalf("expected active URL %s, got %s", cur.URL, opts[active].Item.URL)
	}
	if opts[0].Resolution != 1080 || opts[1].Resolution != 720 {
		t.Fatalf("unexpected resolutions: %d, %d", opts[0].Resolution, opts[1].Resolution)
	}
}

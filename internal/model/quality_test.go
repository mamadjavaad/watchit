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

func TestGroupItemsByQualityTierCommunityFolder(t *testing.T) {
	// Realistic Community S01 directory with interleaved 480p and 720p x265 (and -Y2J_2 rename mid-season).
	raw := []DownloadItem{
		{Label: "Community.S01E01.480p.mkv", URL: "https://cdn/Community/S01/Community.S01E01.480p.mkv"},
		{Label: "Community.S01E01.Pilot.720p.WEB-DL.x265.HEVC-Y2..>", URL: "https://cdn/Community/S01/Community.S01E01.Pilot.720p.WEB-DL.x265.HEVC-Y2J.mp4"},
		{Label: "Community.S01E02.480p.mkv", URL: "https://cdn/Community/S01/Community.S01E02.480p.mkv"},
		{Label: "Community.S01E02.Spanish.720p.WEB-DL.x265.HEVC-..>", URL: "https://cdn/Community/S01/Community.S01E02.Spanish.720p.WEB-DL.x265.HEVC-Y2J.mp4"},
		{Label: "Community.S01E09.480p.mkv", URL: "https://cdn/Community/S01/Community.S01E09.480p.mkv"},
		{Label: "Community.S01E09.Debate.720p.WEB-DL.x265.HEVC-Y..>", URL: "https://cdn/Community/S01/Community.S01E09.Debate.720p.WEB-DL.x265.HEVC-Y2J_2.mp4"},
		{Label: "Community.S01E10.480p.mkv", URL: "https://cdn/Community/S01/Community.S01E10.480p.mkv"},
		{Label: "Community.S01E10.Environmental.Science.720p.WEB..>", URL: "https://cdn/Community/S01/Community.S01E10.Environmental.Science.720p.WEB-DL.x265.HEVC-Y2J_2.mp4"},
	}

	tiers := GroupItemsByQualityTier(raw, "دانلود فصل 1", "")
	if len(tiers) != 2 {
		t.Fatalf("expected 2 quality tiers (720p x265 & 480p), got %d: %+v", len(tiers), tiers)
	}
	if tiers[0].ShortLabel != "720p x265" || len(tiers[0].Items) != 4 {
		t.Fatalf("unexpected tier 0: %+v", tiers[0])
	}
	if tiers[1].ShortLabel != "480p" || len(tiers[1].Items) != 4 {
		t.Fatalf("unexpected tier 1: %+v", tiers[1])
	}
	if tiers[0].Items[0].Label != "قسمت 01" || tiers[0].Items[1].Label != "قسمت 02" || tiers[0].Items[2].Label != "قسمت 09" {
		t.Fatalf("unexpected cleaned episode labels: %+v", tiers[0].Items)
	}

	detail := &MediaDetail{
		Title:    "Community",
		IsSeries: true,
		Seasons: []SeasonBlock{
			{
				Title: "فصل اول تا ششم",
				FolderLinks: []DownloadItem{
					{Label: "دانلود فصل 1", URL: "https://cdn/Community/S01/", IsFolder: true},
				},
			},
		},
	}
	folders := map[string][]DownloadItem{
		"https://cdn/Community/S01/": raw,
	}

	// Start E01 in 480p and verify Next Episode goes to E02 in 480p, NOT E01 in 720p.
	cur := tiers[1].Items[0]
	opts, active := CollectQualityOptions(detail, folders, cur)
	if len(opts) != 2 {
		t.Fatalf("expected 2 quality options for E01, got %d: %+v", len(opts), opts)
	}
	if opts[active].Item.URL != cur.URL {
		t.Fatalf("expected active URL %s, got %s", cur.URL, opts[active].Item.URL)
	}
	pl := opts[active].Playlist
	pIdx := opts[active].PlaylistIdx
	if len(pl) != 4 || pIdx != 0 || pl[pIdx+1].URL != tiers[1].Items[1].URL {
		t.Fatalf("expected Next Episode to stay in 480p tier (E02), got idx=%d len=%d next=%+v", pIdx, len(pl), pl[pIdx+1])
	}
}

func TestGroupItemsByQualityTierCollisionSplit(t *testing.T) {
	raw := []DownloadItem{
		{Label: "Show.S01E01.720p.PSA.mkv", URL: "https://cdn/S01E01-PSA.mkv"},
		{Label: "Show.S01E01.720p.RMTeam.mkv", URL: "https://cdn/S01E01-RMTeam.mkv"},
		{Label: "Show.S01E02.720p.PSA.mkv", URL: "https://cdn/S01E02-PSA.mkv"},
	}

	tiers := GroupItemsByQualityTier(raw, "", "")
	if len(tiers) != 2 {
		t.Fatalf("expected colliding E01 720p files to split into 2 tiers, got %d: %+v", len(tiers), tiers)
	}
	if len(tiers[0].Items) != 2 || len(tiers[1].Items) != 1 {
		t.Fatalf("unexpected tier item counts: %d, %d", len(tiers[0].Items), len(tiers[1].Items))
	}
}

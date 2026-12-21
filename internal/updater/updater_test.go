package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.0.3-alpha", "v0.0.3-alpha", 0},
		{"v0.0.3-alpha", "v0.0.4-alpha", -1},
		{"v0.0.4-alpha", "v0.0.3-alpha", 1},
		{"v0.0.3", "v0.0.3-alpha", 1},
		{"v0.0.3-alpha", "v0.0.3", -1},
		{"v0.0.3-alpha.1", "v0.0.3-alpha.2", -1},
		{"v0.0.3-alpha.2", "v0.0.3-alpha.10", -1},
		{"v0.0.3-alpha", "v0.0.3-beta", -1},
		{"v0.1.0-alpha", "v0.0.9", 1},
		{"v1.0.0", "v0.9.9-beta", 1},
		{"0.0.3-alpha", "v0.0.3-alpha", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckWithClientSelectsHighestNonDraftAndPlatformAsset(t *testing.T) {
	origVer := CurrentVersion
	CurrentVersion = "v0.0.3-alpha"
	defer func() { CurrentVersion = origVer }()

	releases := []githubRelease{
		{
			TagName:    "v9.9.9",
			Name:       "Secret Draft",
			Draft:      true,
			Prerelease: false,
		},
		{
			TagName:    "v0.0.4-alpha",
			Name:       "WatchIt Cinema v0.0.4 Alpha",
			Body:       "- Added auto-updater\n- Added external SRT",
			HTMLURL:    "https://github.com/mamadjavaad/watchit/releases/tag/v0.0.4-alpha",
			Prerelease: true,
			Assets: []githubAsset{
				{Name: "WatchIt-Android.apk", Size: 20_000_000, BrowserDownloadURL: "https://dl.example/android.apk"},
				{Name: "WatchIt-macOS-arm64.dmg", Size: 45_000_000, BrowserDownloadURL: "https://dl.example/macos.dmg"},
				{Name: "WatchIt-Windows-amd64.zip", Size: 65_000_000, BrowserDownloadURL: "https://dl.example/windows.zip"},
			},
		},
		{
			TagName:    "v0.0.3-alpha",
			Name:       "WatchIt Cinema v0.0.3 Alpha",
			Prerelease: true,
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/mamadjavaad/watchit/releases" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(releases)
	}))
	defer srv.Close()

	tests := []struct {
		os       string
		wantURL  string
		wantName string
	}{
		{"windows", "https://dl.example/windows.zip", "WatchIt-Windows-amd64.zip"},
		{"darwin", "https://dl.example/macos.dmg", "WatchIt-macOS-arm64.dmg"},
		{"android", "https://dl.example/android.apk", "WatchIt-Android.apk"},
	}

	for _, tc := range tests {
		res, err := CheckWithClient(context.Background(), srv.Client(), srv.URL, tc.os)
		if err != nil {
			t.Fatalf("CheckWithClient(%s): %v", tc.os, err)
		}
		if !res.UpdateAvailable {
			t.Fatalf("expected UpdateAvailable=true for %s", tc.os)
		}
		if res.LatestVersion != "v0.0.4-alpha" {
			t.Fatalf("expected latest v0.0.4-alpha, got %q", res.LatestVersion)
		}
		if res.DownloadURL != tc.wantURL || res.AssetName != tc.wantName {
			t.Fatalf("%s asset mismatch: got (%q, %q) want (%q, %q)", tc.os, res.DownloadURL, res.AssetName, tc.wantURL, tc.wantName)
		}
	}

	// Same version should report UpdateAvailable=false.
	CurrentVersion = "v0.0.4-alpha"
	res, err := CheckWithClient(context.Background(), srv.Client(), srv.URL, "windows")
	if err != nil {
		t.Fatalf("CheckWithClient same ver: %v", err)
	}
	if res.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false when already on latest version")
	}
}

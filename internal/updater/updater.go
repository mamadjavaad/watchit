package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CurrentVersion is the compiled application version.
// CI overrides this via -ldflags "-X watchit/internal/updater.CurrentVersion=<tag>".
var CurrentVersion = "v0.0.7-alpha"

const (
	RepoOwner     = "mamadjavaad"
	RepoName      = "watchit"
	defaultAPIBase = "https://api.github.com"
)

// CheckResult describes the latest GitHub release relative to CurrentVersion.
type CheckResult struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	Title           string `json:"title"`
	Notes           string `json:"notes"`
	ReleaseURL      string `json:"release_url"`
	DownloadURL     string `json:"download_url"`
	AssetName       string `json:"asset_name"`
	AssetSize       int64  `json:"asset_size"`
	Prerelease      bool   `json:"prerelease"`
	UpdateAvailable bool   `json:"update_available"`
	CheckedAt       int64  `json:"checked_at"`
}

type githubAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubRelease struct {
	TagName    string        `json:"tag_name"`
	Name       string        `json:"name"`
	Body       string        `json:"body"`
	HTMLURL    string        `json:"html_url"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []githubAsset `json:"assets"`
}

type parsedSemver struct {
	major  int
	minor  int
	patch  int
	pre    []string
	hasPre bool
	valid  bool
}

func parseSemver(raw string) parsedSemver {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return parsedSemver{}
	}
	// Strip build metadata (+...)
	if plus := strings.IndexByte(s, '+'); plus >= 0 {
		s = s[:plus]
	}

	var preParts []string
	hasPre := false
	if dash := strings.IndexByte(s, '-'); dash >= 0 {
		preStr := strings.TrimSpace(s[dash+1:])
		s = s[:dash]
		if preStr != "" {
			hasPre = true
			preParts = strings.Split(preStr, ".")
		}
	}

	core := strings.Split(s, ".")
	if len(core) == 0 || len(core) > 3 {
		return parsedSemver{}
	}
	nums := [3]int{}
	for i, part := range core {
		if part == "" {
			return parsedSemver{}
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return parsedSemver{}
		}
		nums[i] = n
	}
	return parsedSemver{
		major:  nums[0],
		minor:  nums[1],
		patch:  nums[2],
		pre:    preParts,
		hasPre: hasPre,
		valid:  true,
	}
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// CompareVersions compares two SemVer tags (e.g. "v0.0.3-alpha" vs "v0.0.4-alpha").
// Returns -1 if a < b, 0 if equal, 1 if a > b.
func CompareVersions(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	if !pa.valid || !pb.valid {
		na := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(a), "v"), "V")
		nb := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(b), "v"), "V")
		switch {
		case na < nb:
			return -1
		case na > nb:
			return 1
		default:
			return 0
		}
	}

	if pa.major != pb.major {
		if pa.major < pb.major {
			return -1
		}
		return 1
	}
	if pa.minor != pb.minor {
		if pa.minor < pb.minor {
			return -1
		}
		return 1
	}
	if pa.patch != pb.patch {
		if pa.patch < pb.patch {
			return -1
		}
		return 1
	}

	// Stable release > prerelease of the same core version.
	if !pa.hasPre && !pb.hasPre {
		return 0
	}
	if !pa.hasPre && pb.hasPre {
		return 1
	}
	if pa.hasPre && !pb.hasPre {
		return -1
	}

	maxLen := len(pa.pre)
	if len(pb.pre) > maxLen {
		maxLen = len(pb.pre)
	}
	for i := 0; i < maxLen; i++ {
		if i >= len(pa.pre) {
			return -1
		}
		if i >= len(pb.pre) {
			return 1
		}
		ta := pa.pre[i]
		tb := pb.pre[i]
		if ta == tb {
			continue
		}
		da := isAllDigits(ta)
		db := isAllDigits(tb)
		if da && db {
			na, _ := strconv.Atoi(ta)
			nb, _ := strconv.Atoi(tb)
			if na < nb {
				return -1
			}
			return 1
		}
		if da != db {
			// Per SemVer 2.0: numeric identifiers have lower precedence than non-numeric.
			if da {
				return -1
			}
			return 1
		}
		la := strings.ToLower(ta)
		lb := strings.ToLower(tb)
		if la < lb {
			return -1
		}
		if la > lb {
			return 1
		}
	}
	return 0
}

// IsNewer reports whether remote is strictly newer than current.
func IsNewer(remote, current string) bool {
	return CompareVersions(remote, current) > 0
}

// Check queries GitHub Releases for the latest release (including prereleases)
// and selects the matching installer/archive asset for targetOS ("windows", "darwin", "android").
func Check(ctx context.Context, targetOS string) (*CheckResult, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	return CheckWithClient(ctx, client, defaultAPIBase, targetOS)
}

// CheckWithClient allows overriding the HTTP client and GitHub API base URL (used in tests).
func CheckWithClient(ctx context.Context, client *http.Client, apiBaseURL, targetOS string) (*CheckResult, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	base := strings.TrimRight(strings.TrimSpace(apiBaseURL), "/")
	if base == "" {
		base = defaultAPIBase
	}

	// Query /releases instead of /releases/latest so -alpha prereleases are discovered.
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=15", base, RepoOwner, RepoName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WatchIt-Cinema/"+CurrentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("خطا در ارتباط با گیت‌هاب: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.CopyN(io.Discard, resp.Body, 4096)
		return nil, fmt.Errorf("پاسخ نامعتبر از گیت‌هاب (HTTP %d)", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن پاسخ گیت‌هاب: %w", err)
	}

	var releases []githubRelease
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, fmt.Errorf("خطا در پردازش لیست نسخه‌ها: %w", err)
	}

	var best *githubRelease
	for i := range releases {
		rel := &releases[i]
		if rel.Draft || strings.TrimSpace(rel.TagName) == "" {
			continue
		}
		if best == nil {
			best = rel
			continue
		}
		bestValid := parseSemver(best.TagName).valid
		relValid := parseSemver(rel.TagName).valid
		if relValid && !bestValid {
			best = rel
		} else if relValid && bestValid && CompareVersions(rel.TagName, best.TagName) > 0 {
			best = rel
		}
	}

	res := &CheckResult{
		CurrentVersion: CurrentVersion,
		CheckedAt:      time.Now().Unix(),
	}
	if best == nil {
		res.LatestVersion = CurrentVersion
		res.ReleaseURL = fmt.Sprintf("https://github.com/%s/%s/releases", RepoOwner, RepoName)
		res.DownloadURL = res.ReleaseURL
		return res, nil
	}

	res.LatestVersion = strings.TrimSpace(best.TagName)
	res.Title = strings.TrimSpace(best.Name)
	if res.Title == "" {
		res.Title = res.LatestVersion
	}
	res.Notes = strings.TrimSpace(best.Body)
	res.ReleaseURL = strings.TrimSpace(best.HTMLURL)
	if res.ReleaseURL == "" {
		res.ReleaseURL = fmt.Sprintf("https://github.com/%s/%s/releases/tag/%s", RepoOwner, RepoName, res.LatestVersion)
	}
	res.Prerelease = best.Prerelease
	res.UpdateAvailable = IsNewer(res.LatestVersion, CurrentVersion)

	if asset, ok := pickPlatformAsset(best.Assets, targetOS); ok {
		res.DownloadURL = asset.BrowserDownloadURL
		res.AssetName = asset.Name
		res.AssetSize = asset.Size
	} else {
		res.DownloadURL = res.ReleaseURL
	}

	return res, nil
}

func pickPlatformAsset(assets []githubAsset, targetOS string) (githubAsset, bool) {
	osKey := strings.ToLower(strings.TrimSpace(targetOS))
	score := func(name string) int {
		n := strings.ToLower(name)
		switch osKey {
		case "windows":
			switch {
			case strings.Contains(n, "windows") && strings.HasSuffix(n, ".zip"):
				return 100
			case strings.Contains(n, "win") && strings.HasSuffix(n, ".exe"):
				return 90
			case strings.HasSuffix(n, ".zip"):
				return 60
			case strings.HasSuffix(n, ".exe"):
				return 50
			}
		case "darwin", "macos":
			switch {
			case strings.Contains(n, "macos") && strings.HasSuffix(n, ".dmg"):
				return 100
			case strings.HasSuffix(n, ".dmg"):
				return 90
			case strings.Contains(n, "darwin") && strings.HasSuffix(n, ".zip"):
				return 60
			}
		case "android":
			switch {
			case strings.Contains(n, "android") && strings.HasSuffix(n, ".apk"):
				return 100
			case strings.HasSuffix(n, ".apk"):
				return 90
			}
		}
		return 0
	}

	bestScore := 0
	var best githubAsset
	for _, a := range assets {
		if a.BrowserDownloadURL == "" {
			continue
		}
		if s := score(a.Name); s > bestScore {
			bestScore = s
			best = a
		}
	}
	return best, bestScore > 0
}

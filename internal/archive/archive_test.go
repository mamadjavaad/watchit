package archive

import (
	"strings"
	"testing"
)

func TestArchiveLoadAndLookup(t *testing.T) {
	if n := Count(); n < 25000 {
		t.Fatalf("expected >25000 archive entries, got %d", n)
	}

	// Movie lookup: The Shawshank Redemption
	mv := Lookup("tt0111161")
	if mv == nil {
		t.Fatalf("expected tt0111161 in archive")
	}
	if mv.IsSeries || mv.Title != "The Shawshank Redemption" || mv.Year != "1994" || mv.Rating != "9.3" {
		t.Fatalf("unexpected movie entry: %+v", mv)
	}
	if len(mv.MovieLinks) < 5 {
		t.Fatalf("expected movie links for tt0111161, got %d", len(mv.MovieLinks))
	}
	groups := mv.BuildMovieGroups()
	if len(groups) < 2 {
		t.Fatalf("expected dubbed + sub groups for tt0111161, got %d", len(groups))
	}
	for _, g := range groups {
		for _, it := range g.Items {
			if strings.Contains(strings.ToLower(it.Quality), "x264") {
				t.Fatalf("unexpected x264 in archive quality: %q", it.Quality)
			}
			if !strings.HasPrefix(it.URL, "https://") {
				t.Fatalf("invalid archive movie URL: %q", it.URL)
			}
		}
	}

	// Series lookup: Game of Thrones
	ser := Lookup("TT0944947")
	if ser == nil || !ser.IsSeries {
		t.Fatalf("expected series tt0944947 in archive, got %+v", ser)
	}
	seasons := ser.BuildSeasons()
	if len(seasons) < 8 {
		t.Fatalf("expected 8 seasons for Game of Thrones, got %d", len(seasons))
	}
	if !seasons[0].Expanded {
		t.Fatalf("expected first season expanded by default")
	}
	for _, fl := range seasons[0].FolderLinks {
		if !fl.IsFolder || !strings.HasSuffix(fl.URL, "/") {
			t.Fatalf("expected folder link with trailing slash, got %+v", fl)
		}
	}
}

func TestArchiveSearch(t *testing.T) {
	// English title search
	res := Search("shawshank", 10)
	if len(res) == 0 || res[0].IMDbID != "tt0111161" {
		t.Fatalf("expected tt0111161 first for 'shawshank', got %+v", res)
	}

	// Persian title search
	resFA := Search("بریکینگ بد", 10)
	if len(resFA) == 0 || resFA[0].IMDbID != "tt0903747" {
		t.Fatalf("expected tt0903747 first for Persian 'بریکینگ بد', got %+v", resFA)
	}

	// Direct IMDb ID search
	resID := Search("tt0468569", 5)
	if len(resID) != 1 || resID[0].Title != "The Dark Knight" {
		t.Fatalf("expected The Dark Knight for tt0468569, got %+v", resID)
	}
}

func TestArchiveURLHelpers(t *testing.T) {
	if !IsArchiveURL("archive://tt0111161") {
		t.Fatalf("expected IsArchiveURL true")
	}
	if id := IMDbIDFromURL("archive://TT0111161/"); id != "tt0111161" {
		t.Fatalf("expected tt0111161, got %q", id)
	}
	if IsArchiveURL("https://www.myf2mi.top/11991/tt1877830/") {
		t.Fatalf("expected IsArchiveURL false for https URL")
	}
}

func TestFormatQuality(t *testing.T) {
	cases := map[string]string{
		"1080p.BluRay":            "1080p BluRay",
		"1080p.BluRay.x265.10bit": "1080p BluRay x265 10bit",
		"720p.Web-DL":             "720p WEB-DL",
		"2160p.BluRay.10bit":      "4K 2160p BluRay 10bit",
		"480p.LowQuality":         "480p",
	}
	for in, want := range cases {
		if got := FormatQuality(in); got != want {
			t.Errorf("FormatQuality(%q) = %q, want %q", in, got, want)
		}
	}
}

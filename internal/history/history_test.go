package history

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "WatchIt", "history.json")

	in := []Entry{
		{
			Key:          "https://www.myf2mi.top/movies/older",
			PageURL:      "https://www.myf2mi.top/movies/older",
			Title:        "Older Movie",
			ImageURL:     "https://cdn/older.jpg",
			StreamURL:    "https://cdn/older.mp4",
			Position:     -5,
			Duration:     5400,
			UpdatedAt:    1000,
		},
		{
			Key:          "https://www.myf2mi.top/series/newer",
			PageURL:      "https://www.myf2mi.top/series/newer",
			Title:        "Newer Series",
			ImageURL:     "https://cdn/newer.jpg",
			PosterURL:    "https://cdn/newer-poster.jpg",
			IsSeries:     true,
			SeasonTitle:  "فصل اول",
			EpisodeLabel: "قسمت 03",
			Quality:      "1080p",
			AudioKind:    "dubbed",
			StreamURL:    "https://cdn/newer-e03.mkv",
			Position:     842.5,
			Duration:     2890,
			UpdatedAt:    2000,
		},
		{
			Key:       "bad-no-stream",
			Title:     "Broken",
			StreamURL: "",
			UpdatedAt: 3000,
		},
	}

	if err := saveToPath(path, in); err != nil {
		t.Fatalf("saveToPath: %v", err)
	}

	got := loadFromPath(path)
	if len(got) != 2 {
		t.Fatalf("got %d entries, want 2", len(got))
	}
	if got[0].Key != "https://www.myf2mi.top/series/newer" {
		t.Fatalf("got[0].Key = %q, want newer series first", got[0].Key)
	}
	if got[0].SeasonTitle != "فصل اول" || got[0].EpisodeLabel != "قسمت 03" {
		t.Fatalf("got[0] season/episode mismatch: %+v", got[0])
	}
	if got[1].Position != 0 {
		t.Fatalf("expected negative position clamped to 0, got %v", got[1].Position)
	}
}

func TestUpsertDeduplicatesAndCaps(t *testing.T) {
	var list []Entry
	list = Upsert(list, Entry{
		Key:          "series-1",
		PageURL:      "series-1",
		Title:        "Show One",
		IsSeries:     true,
		SeasonTitle:  "فصل اول",
		EpisodeLabel: "قسمت 01",
		StreamURL:    "https://cdn/s01e01.mp4",
		Position:     120,
		Duration:     2400,
		UpdatedAt:    100,
	})
	list = Upsert(list, Entry{
		Key:       "movie-2",
		PageURL:   "movie-2",
		Title:     "Movie Two",
		StreamURL: "https://cdn/movie2.mp4",
		Position:  300,
		Duration:  6000,
		UpdatedAt: 200,
	})
	// Switch episode on series-1 -> updates single card and moves to front.
	list = Upsert(list, Entry{
		Key:          "series-1",
		PageURL:      "series-1",
		Title:        "Show One",
		IsSeries:     true,
		SeasonTitle:  "فصل اول",
		EpisodeLabel: "قسمت 02",
		StreamURL:    "https://cdn/s01e02.mp4",
		Position:     45,
		Duration:     2500,
		UpdatedAt:    300,
	})

	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	if list[0].Key != "series-1" || list[0].EpisodeLabel != "قسمت 02" {
		t.Fatalf("list[0] = %+v, want series-1 ep 2 at index 0", list[0])
	}

	// Verify MaxEntries cap.
	for i := 0; i < MaxEntries+10; i++ {
		list = Upsert(list, Entry{
			Key:       fmt.Sprintf("item-%d", i),
			StreamURL: fmt.Sprintf("https://cdn/%d.mp4", i),
			UpdatedAt: int64(400 + i),
		})
	}
	if len(list) != MaxEntries {
		t.Fatalf("len = %d, want MaxEntries=%d", len(list), MaxEntries)
	}
}

func TestRemove(t *testing.T) {
	in := []Entry{
		{Key: "a", StreamURL: "https://cdn/a.mp4"},
		{Key: "b", StreamURL: "https://cdn/b.mp4"},
		{Key: "c", StreamURL: "https://cdn/c.mp4"},
	}

	got := Remove(in, "b")
	if len(got) != 2 || got[0].Key != "a" || got[1].Key != "c" {
		t.Fatalf("unexpected Remove result: %+v", got)
	}

	same := Remove(got, "missing")
	if len(same) != 2 {
		t.Fatalf("expected missing key removal to keep len 2, got %d", len(same))
	}
}

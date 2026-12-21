package subtitle

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCleanSearchTitleAndSeasonEpisode(t *testing.T) {
	if got := CleanSearchTitle("دانلود فیلم The Matrix 1999"); got != "The Matrix" {
		t.Fatalf("CleanSearchTitle = %q, want %q", got, "The Matrix")
	}
	if got := CleanSearchTitle("Barry (2018)"); got != "Barry" {
		t.Fatalf("CleanSearchTitle = %q, want %q", got, "Barry")
	}
	s, e := ExtractSeasonEpisode("https://cdn.example/Barry.S02E05.1080p.mkv")
	if s != 2 || e != 5 {
		t.Fatalf("ExtractSeasonEpisode S02E05 = (%d,%d), want (2,5)", s, e)
	}
	s, e = ExtractSeasonEpisode("فصل سوم قسمت ۰۷")
	if s != 3 || e != 7 {
		t.Fatalf("ExtractSeasonEpisode Persian = (%d,%d), want (3,7)", s, e)
	}
	s, e = ExtractSeasonEpisode("show.1x09.720p.mkv")
	if s != 1 || e != 9 {
		t.Fatalf("ExtractSeasonEpisode 1x09 = (%d,%d), want (1,9)", s, e)
	}
}

func TestSearchOnlineAndDownloadZip(t *testing.T) {
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	f1, _ := zw.Create("Barry.S01E01.WEB-DL.srt")
	_, _ = f1.Write([]byte("1\n00:00:01,000 --> 00:00:03,000\nسلام قسمت اول\n"))
	f2, _ := zw.Create("Barry.S01E02.WEB-DL.srt")
	_, _ = f2.Write([]byte("1\n00:00:01,000 --> 00:00:03,000\nسلام قسمت دوم\n"))
	_ = zw.Close()
	zipBytes := zipBuf.Bytes()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/suggestion/b/barry.json":
			_, _ = w.Write([]byte(`{"d":[{"id":"tt5348176","l":"Barry","qid":"tvSeries","y":2018}]}`))
		case "/subtitles/series/tt5348176:1:2.json":
			_, _ = w.Write([]byte(`{"subtitles":[
				{"id":"1","url":"` + "http://" + r.Host + `/dl/en.srt","lang":"eng","movieReleaseName":"Barry.S01E02.ENG","season":1,"episode":2},
				{"id":"2","url":"` + "http://" + r.Host + `/dl/fa.srt","lang":"per","movieReleaseName":"Barry.S01E02.PER","season":1,"episode":2}
			]}`))
		case "/subtitles/searchbytitle":
			_, _ = w.Write([]byte(`<a href="/subtitles/barry-first-season">Barry - First Season (2018)</a>`))
		case "/subtitles/barry-first-season/farsi_persian":
			_, _ = w.Write([]byte(`<li class='item'><ul class='scrolllist'><li>Barry.S01E02.WEB-DL</li></ul><a class='download icon-download' href='/subtitles/barry-first-season/farsi_persian/999'></a></li>`))
		case "/subtitles/barry-first-season/english":
			w.WriteHeader(http.StatusNotFound)
		case "/subtitles/barry-first-season/farsi_persian/999/download":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipBytes)
		case "/dl/fa.srt":
			_, _ = w.Write([]byte("1\n00:00:02,000 --> 00:00:04,000\nزیرنویس اوپن\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := providerConfig{
		openSubBase: srv.URL,
		subf2mBase:  srv.URL,
		imdbSugBase: srv.URL,
		client:      srv.Client(),
	}
	res, err := searchOnlineWithCfg(context.Background(), cfg, SearchQuery{
		Title:    "Barry 2018",
		IsSeries: true,
		EpHint:   "Barry.S01E02.1080p.WEB-DL.mkv",
	})
	if err != nil {
		t.Fatalf("searchOnlineWithCfg: %v", err)
	}
	if len(res) != 3 {
		t.Fatalf("expected 3 results (2 fa + 1 en), got %d: %+v", len(res), res)
	}
	if res[0].Language != "fa" || res[0].Provider != "Subf2m" || !res[0].EpMatched {
		t.Fatalf("expected Subf2m Persian episode-matched first, got %+v", res[0])
	}
	if res[1].Language != "fa" || res[1].Provider != "OpenSubtitles" {
		t.Fatalf("expected OpenSubtitles Persian second, got %+v", res[1])
	}
	if res[2].Language != "en" {
		t.Fatalf("expected English last, got %+v", res[2])
	}

	// Download ZIP and verify episode 2 SRT was extracted (not episode 1)
	cues, name, err := downloadAndParseWithClient(context.Background(), srv.Client(), res[0])
	if err != nil {
		t.Fatalf("downloadAndParseWithClient zip: %v", err)
	}
	if name != "Barry.S01E02.WEB-DL.srt" || len(cues) != 1 || cues[0].Text != "سلام قسمت دوم" {
		t.Fatalf("unexpected extracted cue: name=%q cues=%+v", name, cues)
	}

	// Direct SRT download
	cues2, _, err := downloadAndParseWithClient(context.Background(), srv.Client(), res[1])
	if err != nil || len(cues2) != 1 || cues2[0].Text != "زیرنویس اوپن" {
		t.Fatalf("unexpected direct srt cue: err=%v cues=%+v", err, cues2)
	}
}

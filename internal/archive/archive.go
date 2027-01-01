package archive

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"watchit/internal/model"
)

//go:embed data.tsv.gz
var embeddedData []byte

// URLPrefix identifies synthetic detail URLs backed by the embedded secondary archive.
const URLPrefix = "archive://"

// MovieLink represents a single playable movie file from the embedded archive.
type MovieLink struct {
	VersionOrder int
	Quality      string
	Release      string
	Size         string
	URL          string
}

// SeriesFolder represents a single season quality folder from the embedded archive.
type SeriesFolder struct {
	VersionOrder int
	Season       int
	Quality      string
	Episodes     int
	AvgSizeMB    int
	URL          string
}

// Entry represents a movie or series in the embedded secondary archive.
type Entry struct {
	IMDbID        string
	IsSeries      bool
	Title         string
	TitleFA       string
	Year          string
	Rating        string
	MovieLinks    []MovieLink
	SeriesFolders []SeriesFolder

	normTitle   string
	normTitleFA string
}

// AudioKind converts an archive version order into WatchIt's canonical audio kind.
func AudioKind(vOrder int) string {
	switch vOrder {
	case 2:
		return "dubbed"
	case 1:
		return "hardsub"
	default:
		return "original"
	}
}

// GroupTitle returns the Persian download group title for an archive version order.
func GroupTitle(vOrder int) string {
	switch vOrder {
	case 2:
		return "دوبله فارسی"
	case 1:
		return "زیرنویس فارسی"
	default:
		return "بدون زیرنویس"
	}
}

// HasDubbed reports whether the entry has at least one Persian dubbed link.
func (e *Entry) HasDubbed() bool {
	for _, m := range e.MovieLinks {
		if m.VersionOrder == 2 {
			return true
		}
	}
	for _, s := range e.SeriesFolders {
		if s.VersionOrder == 2 {
			return true
		}
	}
	return false
}

// HasSub reports whether the entry has at least one Persian subtitled link.
func (e *Entry) HasSub() bool {
	for _, m := range e.MovieLinks {
		if m.VersionOrder == 1 {
			return true
		}
	}
	for _, s := range e.SeriesFolders {
		if s.VersionOrder == 1 {
			return true
		}
	}
	return false
}

// IsArchiveURL reports whether raw is an archive:// synthetic detail URL.
func IsArchiveURL(raw string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), URLPrefix)
}

// IMDbIDFromURL extracts the lowercase IMDb ID from an archive://tt... URL.
func IMDbIDFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) <= len(URLPrefix) {
		return ""
	}
	if !strings.EqualFold(raw[:len(URLPrefix)], URLPrefix) {
		return ""
	}
	id := strings.ToLower(strings.Trim(raw[len(URLPrefix):], "/ "))
	if idx := strings.IndexAny(id, "?#/"); idx >= 0 {
		id = id[:idx]
	}
	if !strings.HasPrefix(id, "tt") {
		return ""
	}
	return id
}

// FormatQuality converts dot-delimited archive quality tags (e.g. "1080p.BluRay.x265.10bit")
// into clean, human-readable labels without injecting bogus codec tags.
func FormatQuality(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, ".")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		switch strings.ToLower(p) {
		case "lowquality", "unknown":
			continue
		case "web-dl", "webdl":
			out = append(out, "WEB-DL")
		case "web-rip", "webrip":
			out = append(out, "WEBRip")
		case "bluray", "blu-ray":
			out = append(out, "BluRay")
		case "brrip":
			out = append(out, "BRRip")
		case "dvdrip":
			out = append(out, "DVDRip")
		case "hdtv":
			out = append(out, "HDTV")
		case "x265", "hevc":
			out = append(out, "x265")
		case "10bit":
			out = append(out, "10bit")
		case "2160p":
			out = append(out, "4K 2160p")
		default:
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

type store struct {
	entries []*Entry
	byIMDb  map[string]*Entry
}

var (
	loadOnce sync.Once
	global   *store
)

func getStore() *store {
	loadOnce.Do(func() {
		global = loadEmbedded(embeddedData)
	})
	return global
}

func loadEmbedded(gzBytes []byte) *store {
	st := &store{
		byIMDb: make(map[string]*Entry, 28000),
	}
	if len(gzBytes) == 0 {
		return st
	}
	gr, err := gzip.NewReader(bytes.NewReader(gzBytes))
	if err != nil {
		return st
	}
	defer gr.Close()

	var hosts, quals, rels []string
	sc := bufio.NewScanner(gr)
	sc.Buffer(make([]byte, 64<<10), 2<<20)

	lookupTable := func(tbl []string, idxStr string) string {
		if idxStr == "" {
			return ""
		}
		idx, err := strconv.Atoi(idxStr)
		if err != nil || idx < 0 || idx >= len(tbl) {
			return ""
		}
		return tbl[idx]
	}

	buildURL := func(hostIdxStr, relPath string) string {
		if relPath == "" {
			return ""
		}
		if strings.HasPrefix(relPath, "http://") || strings.HasPrefix(relPath, "https://") {
			return relPath
		}
		h := lookupTable(hosts, hostIdxStr)
		if h == "" {
			return relPath
		}
		return "https://" + h + "/" + strings.TrimLeft(relPath, "/")
	}

	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "H\t") {
			hosts = strings.Split(line[2:], "\t")
			continue
		}
		if strings.HasPrefix(line, "Q\t") {
			quals = strings.Split(line[2:], "\t")
			continue
		}
		if strings.HasPrefix(line, "R\t") {
			rels = strings.Split(line[2:], "\t")
			continue
		}

		cols := strings.Split(line, "\t")
		if len(cols) < 7 {
			continue
		}
		imdbID := strings.ToLower(strings.TrimSpace(cols[0]))
		if imdbID == "" {
			continue
		}
		ent := &Entry{
			IMDbID:      imdbID,
			IsSeries:    cols[1] == "1",
			Title:       cols[2],
			TitleFA:     cols[3],
			Year:        cols[4],
			Rating:      cols[5],
			normTitle:   normalizeSearchText(cols[2]),
			normTitleFA: normalizeSearchText(cols[3]),
		}

		for _, rawLink := range strings.Split(cols[6], "|") {
			if rawLink == "" {
				continue
			}
			f := strings.Split(rawLink, ";")
			if len(f) < 7 {
				continue
			}
			switch f[0] {
			case "M":
				// M;v_order;qIdx;rIdx;size;hIdx;path
				vo, _ := strconv.Atoi(f[1])
				u := buildURL(f[5], f[6])
				if u == "" {
					continue
				}
				ent.MovieLinks = append(ent.MovieLinks, MovieLink{
					VersionOrder: vo,
					Quality:      FormatQuality(lookupTable(quals, f[2])),
					Release:      lookupTable(rels, f[3]),
					Size:         f[4],
					URL:          u,
				})
			case "S":
				// S;v_order;season;qIdx;eps;avgMB;hIdx;path
				if len(f) < 8 {
					continue
				}
				vo, _ := strconv.Atoi(f[1])
				sn, _ := strconv.Atoi(f[2])
				eps, _ := strconv.Atoi(f[4])
				avgMB, _ := strconv.Atoi(f[5])
				u := buildURL(f[6], f[7])
				if u == "" {
					continue
				}
				if !strings.HasSuffix(u, "/") {
					u += "/"
				}
				ent.SeriesFolders = append(ent.SeriesFolders, SeriesFolder{
					VersionOrder: vo,
					Season:       sn,
					Quality:      FormatQuality(lookupTable(quals, f[3])),
					Episodes:     eps,
					AvgSizeMB:    avgMB,
					URL:          u,
				})
			}
		}

		if len(ent.MovieLinks) == 0 && len(ent.SeriesFolders) == 0 {
			continue
		}
		st.entries = append(st.entries, ent)
		st.byIMDb[imdbID] = ent
	}
	return st
}

// Count returns the number of loaded entries in the embedded archive.
func Count() int {
	return len(getStore().entries)
}

// Lookup returns the archive entry matching the given IMDb ID (e.g. "tt0111161"), or nil.
func Lookup(imdbID string) *Entry {
	id := strings.ToLower(strings.TrimSpace(imdbID))
	if id == "" {
		return nil
	}
	return getStore().byIMDb[id]
}

// Search searches the embedded archive by IMDb ID, English title, or Persian title.
// Results are ranked: exact match > prefix match > word-boundary match > substring match,
// preserving the archive's popularity order within each rank.
func Search(query string, limit int) []*Entry {
	st := getStore()
	raw := strings.TrimSpace(query)
	if raw == "" {
		return nil
	}
	if limit <= 0 {
		limit = 20
	}

	lowRaw := strings.ToLower(raw)
	if strings.HasPrefix(lowRaw, "tt") && len(lowRaw) >= 6 {
		if e := st.byIMDb[lowRaw]; e != nil {
			return []*Entry{e}
		}
	}

	nq := normalizeSearchText(raw)
	if nq == "" {
		return nil
	}
	tokens := strings.Fields(nq)

	type scored struct {
		entry *Entry
		score int
		idx   int
	}
	var hits []scored

	for idx, e := range st.entries {
		sc := scoreMatch(e, nq, tokens)
		if sc > 0 {
			hits = append(hits, scored{entry: e, score: sc, idx: idx})
		}
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].idx < hits[j].idx
	})

	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]*Entry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out
}

func scoreMatch(e *Entry, nq string, tokens []string) int {
	best := 0
	checkField := func(f string) {
		if f == "" {
			return
		}
		if f == nq {
			if 100 > best {
				best = 100
			}
			return
		}
		if strings.HasPrefix(f, nq) {
			if 80 > best {
				best = 80
			}
			return
		}
		if strings.Contains(f, " "+nq) {
			if 65 > best {
				best = 65
			}
			return
		}
		if strings.Contains(f, nq) {
			if 50 > best {
				best = 50
			}
			return
		}
		if len(tokens) > 1 {
			allFound := true
			for _, tok := range tokens {
				if !strings.Contains(f, tok) {
					allFound = false
					break
				}
			}
			if allFound && 35 > best {
				best = 35
			}
		}
	}
	checkField(e.normTitle)
	checkField(e.normTitleFA)
	return best
}

// NormalizeSearchText normalizes English and Persian strings for fuzzy matching and deduplication.
func NormalizeSearchText(s string) string {
	return normalizeSearchText(s)
}

func normalizeSearchText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := true
	for _, r := range s {
		switch r {
		case 'ي', 'ئ':
			r = 'ی'
		case 'ك':
			r = 'ک'
		case 'أ', 'إ', 'آ':
			r = 'ا'
		case 'ة':
			r = 'ه'
		case '\u200c', '\u200f', '\u200e':
			// Treat ZWNJ / direction marks as space for forgiving Persian search
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		case ':', '-', '_', '.', ',', '!', '?', '(', ')', '[', ']', '\'', '"', '/', '\\', '،', '؛', 'ـ':
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	return strings.TrimSpace(b.String())
}

// BuildMovieGroups converts an archive entry's movie links into WatchIt DownloadGroups.
func (e *Entry) BuildMovieGroups() []model.DownloadGroup {
	if e == nil || len(e.MovieLinks) == 0 {
		return nil
	}
	order := []int{2, 1, 3} // Dubbed, SoftSub, NoSub
	byV := make(map[int][]model.DownloadItem)
	for _, ml := range e.MovieLinks {
		v := ml.VersionOrder
		if v != 1 && v != 2 {
			v = 3
		}
		q := ml.Quality
		if q == "" {
			q = model.DetectQualityLabel(ml.URL)
		}
		byV[v] = append(byV[v], model.DownloadItem{
			Label:     q,
			Quality:   q,
			Encoder:   ml.Release,
			Size:      ml.Size,
			URL:       ml.URL,
			AudioKind: AudioKind(v),
		})
	}

	var groups []model.DownloadGroup
	for _, v := range order {
		items := byV[v]
		if len(items) == 0 {
			continue
		}
		sort.SliceStable(items, func(i, j int) bool {
			ri := model.ParseResolution(items[i].Quality, items[i].URL)
			rj := model.ParseResolution(items[j].Quality, items[j].URL)
			if ri != rj {
				return ri > rj
			}
			return false
		})
		groups = append(groups, model.DownloadGroup{
			Title: GroupTitle(v),
			Kind:  AudioKind(v),
			Items: items,
		})
	}
	return groups
}

// BuildSeasons converts an archive entry's series folders into WatchIt SeasonBlocks.
func (e *Entry) BuildSeasons() []model.SeasonBlock {
	if e == nil || len(e.SeriesFolders) == 0 {
		return nil
	}
	bySeason := make(map[int][]SeriesFolder)
	var seasonNums []int
	for _, sf := range e.SeriesFolders {
		sn := sf.Season
		if sn <= 0 {
			sn = 1
		}
		if _, exists := bySeason[sn]; !exists {
			seasonNums = append(seasonNums, sn)
		}
		bySeason[sn] = append(bySeason[sn], sf)
	}
	sort.Ints(seasonNums)

	seasons := make([]model.SeasonBlock, 0, len(seasonNums))
	for i, sn := range seasonNums {
		folders := bySeason[sn]
		sort.SliceStable(folders, func(a, b int) bool {
			// Dubbed (2) before SoftSub (1) before NoSub (3), then higher resolution first
			va, vb := versionPriority(folders[a].VersionOrder), versionPriority(folders[b].VersionOrder)
			if va != vb {
				return va < vb
			}
			ra := model.ParseResolution(folders[a].Quality, folders[a].URL)
			rb := model.ParseResolution(folders[b].Quality, folders[b].URL)
			if ra != rb {
				return ra > rb
			}
			return false
		})

		links := make([]model.DownloadItem, 0, len(folders))
		for _, sf := range folders {
			links = append(links, folderToDownloadItem(sf))
		}
		seasons = append(seasons, model.SeasonBlock{
			Title:       fmt.Sprintf("فصل %d", sn),
			FolderLinks: links,
			Expanded:    i == 0,
		})
	}
	return seasons
}

func versionPriority(vOrder int) int {
	switch vOrder {
	case 2:
		return 0 // Dubbed first
	case 1:
		return 1 // SoftSub second
	default:
		return 2 // NoSub third
	}
}

func folderToDownloadItem(sf SeriesFolder) model.DownloadItem {
	q := sf.Quality
	if q == "" {
		q = model.DetectQualityLabel(sf.URL)
	}
	tag := GroupTitle(sf.VersionOrder)
	lbl := q
	if tag != "" {
		if lbl != "" {
			lbl += " — " + tag
		} else {
			lbl = tag
		}
	}
	if sf.Episodes > 0 {
		lbl += fmt.Sprintf(" (%d قسمت)", sf.Episodes)
	}
	sizeStr := ""
	if sf.AvgSizeMB >= 1000 {
		sizeStr = fmt.Sprintf("~%.1f GB", float64(sf.AvgSizeMB)/1024.0)
	} else if sf.AvgSizeMB > 0 {
		sizeStr = fmt.Sprintf("~%d MB", sf.AvgSizeMB)
	}
	return model.DownloadItem{
		Label:     lbl,
		Quality:   q,
		Size:      sizeStr,
		URL:       sf.URL,
		IsFolder:  true,
		AudioKind: AudioKind(sf.VersionOrder),
	}
}

// FolderToDownloadItem exposes folder conversion for merging into existing Film2Media seasons.
func FolderToDownloadItem(sf SeriesFolder) model.DownloadItem {
	return folderToDownloadItem(sf)
}

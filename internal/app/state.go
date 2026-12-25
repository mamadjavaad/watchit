//go:build windows || darwin

package app

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"watchit/internal/cache"
	"watchit/internal/history"
	"watchit/internal/mediacache"
	"watchit/internal/model"
	"watchit/internal/player"
	"watchit/internal/scraper"
	"watchit/internal/settings"
	"watchit/internal/subtitle"
	"watchit/internal/updater"
	"watchit/internal/winui"
)

type ViewKind int

const (
	ViewHome ViewKind = iota
	ViewSearch
	ViewDetail
	ViewPlayer
	ViewSettings
)

type navEntry struct {
	view    ViewKind
	scrollY float32
	detail  *model.MediaDetail
	query   string
}

type hitBox struct {
	id      string
	rect    winui.Rect
	cursor  bool
	onClick func(x, y float32)
}

type rowRegion struct {
	id        string
	rect      winui.Rect
	maxScroll float32
}

type pendingQuickPlay struct {
	gen         uint64
	detail      *model.MediaDetail
	folderURL   string
	folderItems []model.DownloadItem
	items       []model.DownloadItem
	idx         int
	errMsg      string
}

// App coordinates scraping, image caching, Fluent Direct2D UI rendering, and video playback.
type App struct {
	scraper  *scraper.Client
	imgCache *cache.ImageCache
	player   *player.Player

	width    int
	height   int
	dpiScale float32

	settings          settings.Settings
	theme             ThemeState
	cacheStats        mediacache.Stats
	cacheInputFocused bool
	cacheInputText    string
	cacheInputRect    winui.Rect
	launchAt          time.Time
	splashFade        float32
	splashDone        bool

	view    ViewKind
	history []navEntry

	// Scroll & animations
	scrollY       float32
	targetScrollY float32
	maxScrollY    float32
	rowScrollX    map[string]float32
	rowTargetX    map[string]float32
	rowRegions    []rowRegion
	lastFrameTime time.Time
	spinAngle     float32
	creditPhase   float32

	// Input & hover
	pointerX     float32
	pointerY     float32
	hoverID      string
	hoverAnim    map[string]float32
	hitBoxes     []hitBox
	lastMouseMov time.Time

	// Search bar state
	searchQuery   string
	searchFocused bool
	searchRect    winui.Rect
	searchResults []model.SearchItem
	searchLoading bool
	searchErr     string
	searchGen     uint64
	searchTimer   *time.Timer

	// Async UI data guard
	dataMu                   sync.Mutex
	pendingResumeDetail      *model.MediaDetail
	pendingResumeStreamURL   string
	pendingResumeFolderURL   string
	pendingResumeFolderItems []model.DownloadItem
	pendingQP                *pendingQuickPlay

	// Home view
	home        *model.HomePage
	homeLoading bool
	homeErr     string
	heroIdx     int
	heroAutoAt  time.Time

	// Detail view
	detail        *model.MediaDetail
	detailURL     string
	detailLoading  bool
	detailErr      string
	detailGen      uint64
	folderItems    map[string][]model.DownloadItem
	folderLoading  map[string]bool
	folderErr      map[string]string
	folderExpanded map[string]bool
	selectedTier   map[string]int
	detailMovieTab int

	// Player UI state
	playlist         []model.DownloadItem
	playlistIdx      int
	playPrefixTitle  string
	qualityOptions     []model.QualityOption
	qualityIdx         int
	qualityMenuOpen    bool
	qualityMenuVersion string
	episodeMenuOpen    bool
	epMenuScrollY      float32
	epMenuMaxScroll    float32
	epMenuRect         winui.Rect
	autoNextDismissed  string
	autoNextTriggered  string
	quickPlayGen     uint64
	quickPlayLoading bool
	quickPlayErr     string
	quickPlayURL     string
	lastVideoSeq     uint64
	videoScratch    []byte
	seekBarRect     winui.Rect
	volBarRect      winui.Rect
	draggingSeek    bool
	draggingVol     bool
	trackMenuOpen    bool
	trackMenuTab     int
	subMenuScrollY   float32
	subMenuMaxScroll float32
	subMenuRect      winui.Rect
	osdVisibleUntil  time.Time

	// Continue Watching persistence
	watchHistory    []history.Entry
	activeWatch     *history.Entry
	lastHistorySave time.Time
	lastBufCheck    time.Time
	lastBufFrac     float32

	// Toast
	toastMsg   string
	toastUntil time.Time

	// GitHub Releases updater & external/online subtitle picker state
	updateResult     *updater.CheckResult
	updateChecking   bool
	updateErr        string
	updateDismissed  bool
	pickingSub       bool
	onlineSubOpen    bool
	onlineSubLoading bool
	onlineSubErr     string
	onlineSubResults []subtitle.OnlineResult
	onlineSubScrollY float32
	onlineSubMaxScr  float32
	onlineSubRect    winui.Rect
	onlineSubGen     uint64
	onlineSubBusyURL string
	onlineSubForURL  string
}

// NewApp constructs the WatchIt application controller.
func NewApp() *App {
	cfg := settings.Load()
	a := &App{
		scraper:        scraper.NewClient(),
		settings:       cfg,
		theme:          resolveTheme(cfg),
		cacheInputText: strconv.Itoa(cfg.CacheLimitMB),
		rowScrollX:    make(map[string]float32),
		rowTargetX:    make(map[string]float32),
		hoverAnim:     make(map[string]float32),
		folderItems:    make(map[string][]model.DownloadItem),
		folderLoading:  make(map[string]bool),
		folderErr:      make(map[string]string),
		folderExpanded: make(map[string]bool),
		selectedTier:   make(map[string]int),
		watchHistory:   history.Load(),
		lastFrameTime: time.Now(),
		launchAt:      time.Now(),
		splashFade:    1.0,
		heroAutoAt:    time.Now().Add(7 * time.Second),
		width:         1340,
		height:        840,
		dpiScale:      1.0,
	}

	a.imgCache = cache.NewImageCache(func(_ string, _ []byte) {
		winui.PostWake()
	})
	a.player = player.New(
		func(_, _ int, _ []byte) {
			winui.PostWake()
		},
		func() {
			winui.PostWake()
		},
	)
	a.player.SetCacheLimitMB(cfg.CacheLimitMB)
	a.cacheStats = a.player.CacheStats()

	a.loadHome(false)
	time.AfterFunc(2500*time.Millisecond, func() {
		a.checkUpdates(false)
	})
	return a
}

func (a *App) checkUpdates(userTriggered bool) {
	a.dataMu.Lock()
	if a.updateChecking {
		a.dataMu.Unlock()
		return
	}
	a.updateChecking = true
	a.updateErr = ""
	a.dataMu.Unlock()
	winui.PostWake()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := updater.Check(ctx, runtime.GOOS)
		a.dataMu.Lock()
		a.updateChecking = false
		if err != nil {
			a.updateErr = err.Error()
		} else {
			a.updateResult = res
			a.updateErr = ""
			if userTriggered && res.UpdateAvailable {
				a.updateDismissed = false
			}
		}
		a.dataMu.Unlock()
		if userTriggered {
			if err != nil {
				a.showToast("خطا در بررسی آپدیت")
			} else if res.UpdateAvailable {
				a.showToast("نسخه جدید " + res.LatestVersion + " منتشر شده!")
			} else {
				a.showToast("برنامه به‌روز است ✓")
			}
		}
		winui.PostWake()
	}()
}

func (a *App) openOnlineSubtitleSearch(force bool) {
	a.onlineSubOpen = true
	a.onlineSubScrollY = 0

	var curURL, epHint string
	if a.playlistIdx >= 0 && a.playlistIdx < len(a.playlist) {
		it := a.playlist[a.playlistIdx]
		curURL = it.URL
		epHint = it.Label + " " + it.URL
	}
	if !force && a.onlineSubForURL == curURL && len(a.onlineSubResults) > 0 && !a.onlineSubLoading {
		return
	}

	a.dataMu.Lock()
	det := a.detail
	a.dataMu.Unlock()

	var q subtitle.SearchQuery
	if det != nil {
		q.IMDbID = det.IMDbID
		q.Title = det.Title
		q.Year = det.Year
		q.IsSeries = det.IsSeries
	}
	if q.Title == "" {
		q.Title = a.playPrefixTitle
	}
	if a.activeWatch != nil {
		if q.Title == "" {
			q.Title = a.activeWatch.Title
		}
		if !q.IsSeries {
			q.IsSeries = a.activeWatch.IsSeries
		}
		if a.activeWatch.SeasonTitle != "" {
			epHint = a.activeWatch.SeasonTitle + " " + epHint
		}
	}
	q.EpHint = epHint

	a.onlineSubGen++
	gen := a.onlineSubGen
	a.onlineSubLoading = true
	a.onlineSubErr = ""
	a.onlineSubResults = nil
	a.onlineSubForURL = curURL
	winui.SetAnimTimer(true)
	winui.RequestRedraw()

	go func(searchQ subtitle.SearchQuery) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		results, err := subtitle.SearchOnline(ctx, searchQ)
		a.dataMu.Lock()
		if a.onlineSubGen != gen {
			a.dataMu.Unlock()
			return
		}
		a.onlineSubLoading = false
		if err != nil {
			a.onlineSubErr = err.Error()
		} else if len(results) == 0 {
			a.onlineSubErr = "زیرنویسی برای این عنوان پیدا نشد"
		} else {
			a.onlineSubResults = results
		}
		a.dataMu.Unlock()
		winui.PostWake()
	}(q)
}

func (a *App) applyOnlineSubtitle(res subtitle.OnlineResult) {
	if a.onlineSubBusyURL != "" {
		return
	}
	gen := a.onlineSubGen
	a.onlineSubBusyURL = res.DownloadURL
	winui.SetAnimTimer(true)
	winui.RequestRedraw()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cues, name, err := subtitle.DownloadAndParse(ctx, res)
		a.dataMu.Lock()
		if a.onlineSubGen != gen {
			a.dataMu.Unlock()
			return
		}
		a.onlineSubBusyURL = ""
		a.dataMu.Unlock()

		if err != nil {
			a.showToast(err.Error())
		} else if setErr := a.player.SetExternalSubtitleCues(name, cues); setErr != nil {
			a.showToast(setErr.Error())
		} else {
			a.trackMenuOpen = false
			a.onlineSubOpen = false
			a.showToast("زیرنویس آنلاین فعال شد: " + name)
		}
		winui.PostWake()
	}()
}

func (a *App) pickAndLoadExternalSubtitle() {
	a.dataMu.Lock()
	if a.pickingSub {
		a.dataMu.Unlock()
		return
	}
	a.pickingSub = true
	a.dataMu.Unlock()

	if winui.IsFullscreen() {
		winui.ToggleFullscreen()
	}
	winui.SetCursorHidden(false)

	go func() {
		path, err := pickSubtitleFile()
		a.dataMu.Lock()
		a.pickingSub = false
		a.dataMu.Unlock()

		if err != nil {
			a.showToast("خطا در باز کردن انتخابگر فایل")
			winui.PostWake()
			return
		}
		if path == "" {
			winui.PostWake()
			return
		}
		name, loadErr := a.player.LoadExternalSubtitle(path)
		if loadErr != nil {
			a.showToast(loadErr.Error())
		} else {
			a.showToast("زیرنویس بارگذاری شد: " + name)
		}
		winui.PostWake()
	}()
}

// Run launches the Win32/Direct2D window and blocks until closed.
func (a *App) Run() int {
	return winui.Run("WatchIt Cinema", 1340, 840, a)
}

func (a *App) refreshCacheStats() {
	a.cacheStats = a.player.CacheStats()
}

func (a *App) openSettings() {
	if a.view == ViewSettings {
		return
	}
	a.pushHistory()
	a.view = ViewSettings
	a.searchFocused = false
	a.cacheInputFocused = false
	a.cacheInputText = strconv.Itoa(a.settings.CacheLimitMB)
	a.scrollY = 0
	a.targetScrollY = 0
	a.refreshCacheStats()
	winui.SetAnimTimer(true)
	winui.RequestRedraw()
}

func normalizeDigitsASCII(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		}
	}
	return b.String()
}

func (a *App) commitCacheInput() {
	cleaned := normalizeDigitsASCII(strings.TrimSpace(a.cacheInputText))
	val, err := strconv.Atoi(cleaned)
	if err != nil {
		a.cacheInputText = strconv.Itoa(a.settings.CacheLimitMB)
		return
	}
	if val < settings.MinCacheLimitMB {
		val = settings.MinCacheLimitMB
	} else if val > settings.MaxCacheLimitMB {
		val = settings.MaxCacheLimitMB
	}
	a.cacheInputText = strconv.Itoa(val)
	if val != a.settings.CacheLimitMB {
		next := a.settings
		next.CacheLimitMB = val
		a.applySettings(next)
	}
}

func (a *App) applySettings(s settings.Settings) {
	a.settings = s
	a.theme = resolveTheme(s)
	a.cacheInputText = strconv.Itoa(s.CacheLimitMB)
	a.player.SetCacheLimitMB(s.CacheLimitMB)
	a.refreshCacheStats()
	winui.SetAnimTimer(true)
	winui.RequestRedraw()
	go func(copyS settings.Settings) {
		_ = settings.Save(copyS)
	}(s)
}

func (a *App) OnClose() {
	winui.SetCursorHidden(false)
	if a.searchTimer != nil {
		a.searchTimer.Stop()
	}
	if a.view == ViewPlayer && a.activeWatch != nil {
		a.syncActiveWatchProgress(false)
		a.saveWatchHistorySync()
	}
	a.player.Stop()
	a.imgCache.Close()
}

func (a *App) OnResize(width, height int, dpiScale float32) {
	a.width = width
	a.height = height
	if dpiScale > 0 {
		a.dpiScale = dpiScale
	}
	if winui.IsFullscreen() {
		a.player.SetMaxWidth(1920)
	} else {
		a.player.SetMaxWidth(1280)
	}
}

func (a *App) showToast(msg string) {
	a.toastMsg = msg
	a.toastUntil = time.Now().Add(2200 * time.Millisecond)
	winui.SetAnimTimer(true)
	winui.RequestRedraw()
}

func (a *App) loadHome(forceRefresh bool) {
	a.dataMu.Lock()
	if forceRefresh {
		a.scraper.ClearCache()
	}
	a.homeLoading = true
	a.homeErr = ""
	a.dataMu.Unlock()
	winui.SetAnimTimer(true)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		hp, err := a.scraper.FetchHome(ctx)
		a.dataMu.Lock()
		a.homeLoading = false
		if err != nil {
			a.homeErr = err.Error()
		} else {
			a.home = hp
			a.homeErr = ""
		}
		a.dataMu.Unlock()
		winui.PostWake()
	}()
}

func (a *App) triggerSearch(immediate bool) {
	q := strings.TrimSpace(a.searchQuery)
	if a.searchTimer != nil {
		a.searchTimer.Stop()
		a.searchTimer = nil
	}
	if q == "" {
		if a.view == ViewSearch {
			a.view = ViewHome
			a.scrollY = 0
			a.targetScrollY = 0
			winui.RequestRedraw()
		}
		return
	}
	run := func() {
		a.dataMu.Lock()
		a.searchGen++
		gen := a.searchGen
		a.searchLoading = true
		a.searchErr = ""
		a.dataMu.Unlock()

		if a.view != ViewSearch {
			a.pushHistory()
			a.view = ViewSearch
			a.scrollY = 0
			a.targetScrollY = 0
		}
		winui.PostWake()

		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			items, err := a.scraper.Search(ctx, q)
			a.dataMu.Lock()
			if a.searchGen == gen {
				a.searchLoading = false
				if err != nil {
					a.searchErr = err.Error()
				} else {
					a.searchResults = items
					a.searchErr = ""
				}
			}
			a.dataMu.Unlock()
			winui.PostWake()
		}()
	}

	if immediate {
		run()
	} else {
		a.searchTimer = time.AfterFunc(360*time.Millisecond, run)
	}
}

func (a *App) openDetail(pageURL string) {
	a.loadDetail(pageURL, true, false)
}

func (a *App) reloadDetail() {
	if a.detailURL != "" {
		a.loadDetail(a.detailURL, false, true)
	}
}

func (a *App) loadDetail(pageURL string, pushHist, forceRefresh bool) {
	if pageURL == "" {
		return
	}
	if pushHist {
		a.pushHistory()
	}
	a.view = ViewDetail
	a.searchFocused = false
	a.scrollY = 0
	a.targetScrollY = 0
	delete(a.rowScrollX, "det:cast")
	delete(a.rowTargetX, "det:cast")
	delete(a.rowScrollX, "det:related")
	delete(a.rowTargetX, "det:related")

	a.dataMu.Lock()
	if forceRefresh {
		a.scraper.ClearCache()
	}
	a.detailGen++
	gen := a.detailGen
	a.detailURL = pageURL
	a.detail = nil
	a.detailLoading = true
	a.detailErr = ""
	a.folderItems = make(map[string][]model.DownloadItem)
	a.folderLoading = make(map[string]bool)
	a.folderErr = make(map[string]string)
	a.folderExpanded = make(map[string]bool)
	a.selectedTier = make(map[string]int)
	a.detailMovieTab = 0
	a.dataMu.Unlock()

	winui.SetAnimTimer(true)
	winui.RequestRedraw()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		d, err := a.scraper.FetchDetail(ctx, pageURL)
		a.dataMu.Lock()
		if a.detailGen == gen {
			a.detailLoading = false
			if err != nil {
				a.detailErr = err.Error()
			} else {
				a.detail = d
				a.detailErr = ""
			}
		}
		a.dataMu.Unlock()
		winui.PostWake()
	}()
}

func (a *App) toggleFolder(dirURL string) {
	a.dataMu.Lock()
	loaded := len(a.folderItems[dirURL]) > 0
	loading := a.folderLoading[dirURL]
	if loaded {
		a.folderExpanded[dirURL] = !a.folderExpanded[dirURL]
		a.dataMu.Unlock()
		winui.RequestRedraw()
		return
	}
	if !loading {
		a.folderExpanded[dirURL] = true
	}
	a.dataMu.Unlock()
	if !loading {
		a.expandFolder(dirURL)
	}
}

func (a *App) expandFolder(dirURL string) {
	a.dataMu.Lock()
	if a.folderLoading[dirURL] {
		a.dataMu.Unlock()
		return
	}
	a.folderLoading[dirURL] = true
	a.folderExpanded[dirURL] = true
	a.folderErr[dirURL] = ""
	a.dataMu.Unlock()
	winui.SetAnimTimer(true)
	winui.RequestRedraw()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		defer cancel()
		items, err := a.scraper.FetchDirectoryEpisodes(ctx, dirURL)
		a.dataMu.Lock()
		a.folderLoading[dirURL] = false
		if err != nil {
			a.folderErr[dirURL] = err.Error()
		} else if len(items) == 0 {
			a.folderErr[dirURL] = "فایل قابل پخشی در این پوشه یافت نشد."
		} else {
			a.folderItems[dirURL] = items
			a.folderExpanded[dirURL] = true
		}
		a.dataMu.Unlock()
		winui.PostWake()
	}()
}

func formatPlayTitle(prefixTitle string, item model.DownloadItem) string {
	fullTitle := item.Label
	if prefixTitle != "" && !strings.Contains(strings.ToLower(item.Label), strings.ToLower(prefixTitle)) {
		fullTitle = prefixTitle + " — " + item.Label
	}
	if item.Quality != "" && !strings.Contains(fullTitle, item.Quality) {
		fullTitle += "  [" + item.Quality + "]"
	}
	return fullTitle
}

func (a *App) saveWatchHistoryAsync() {
	cp := append([]history.Entry(nil), a.watchHistory...)
	go func() {
		_ = history.Save(cp)
	}()
}

func (a *App) saveWatchHistorySync() {
	cp := append([]history.Entry(nil), a.watchHistory...)
	_ = history.Save(cp)
}

func findSeasonTitleForURL(det *model.MediaDetail, folders map[string][]model.DownloadItem, targetURL string) string {
	if det == nil || targetURL == "" {
		return ""
	}
	for _, sb := range det.Seasons {
		for _, grp := range sb.Groups {
			for _, it := range grp.Items {
				if it.URL == targetURL {
					return sb.Title
				}
			}
		}
		for _, fl := range sb.FolderLinks {
			if fl.URL == targetURL {
				return sb.Title
			}
			for _, it := range folders[fl.URL] {
				if it.URL == targetURL {
					if strings.Contains(sb.Title, "تا") && strings.TrimSpace(fl.Label) != "" {
						clean := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(fl.Label), "دانلود"))
						if clean != "" {
							return clean
						}
					}
					return sb.Title
				}
			}
		}
	}
	return ""
}

func (a *App) syncActiveWatchProgress(forceSave bool) {
	if a.activeWatch == nil {
		return
	}
	snap := a.player.Snapshot()
	if snap.URL == "" || snap.URL != a.activeWatch.StreamURL {
		return
	}
	// Never overwrite a resumed timestamp with 0 while FFmpeg is still buffering.
	if snap.State != player.StatePlaying && snap.State != player.StatePaused && snap.State != player.StateEnded {
		return
	}
	if snap.Duration > 0 {
		a.activeWatch.Duration = snap.Duration
	}
	pos := snap.Position
	if pos < 0 {
		pos = 0
	}
	a.activeWatch.Position = pos
	a.activeWatch.UpdatedAt = time.Now().Unix()
	a.watchHistory = history.Upsert(a.watchHistory, *a.activeWatch)
	if forceSave || time.Since(a.lastHistorySave) >= 4*time.Second {
		a.lastHistorySave = time.Now()
		a.saveWatchHistoryAsync()
	}
}

func (a *App) resumeFromHistory(entry history.Entry) {
	if entry.StreamURL == "" {
		if entry.PageURL != "" {
			a.openDetail(entry.PageURL)
		}
		return
	}
	item := model.DownloadItem{
		Label:     entry.EpisodeLabel,
		Quality:   entry.Quality,
		URL:       entry.StreamURL,
		AudioKind: entry.AudioKind,
	}
	if item.Label == "" {
		item.Label = entry.Title
	}
	if a.view != ViewPlayer {
		a.pushHistory()
	}
	a.view = ViewPlayer
	a.trackMenuOpen = false
	a.qualityMenuOpen = false
	a.episodeMenuOpen = false
	a.autoNextDismissed = ""
	a.autoNextTriggered = ""
	a.playPrefixTitle = entry.Title

	entryCopy := entry
	entryCopy.UpdatedAt = time.Now().Unix()
	a.activeWatch = &entryCopy
	a.watchHistory = history.Upsert(a.watchHistory, entryCopy)
	a.lastHistorySave = time.Now()
	a.saveWatchHistoryAsync()

	resumePos := entry.Position
	if entry.Duration > 15 && resumePos >= entry.Duration-5 {
		resumePos = 0
	}

	a.playlist = []model.DownloadItem{item}
	a.playlistIdx = 0
	a.qualityOptions = nil
	a.qualityIdx = 0
	a.lastVideoSeq = 0
	a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)

	a.player.OpenAt(entry.StreamURL, formatPlayTitle(entry.Title, item), resumePos)

	if entry.PageURL != "" {
		pageURL := entry.PageURL
		streamURL := entry.StreamURL
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			d, err := a.scraper.FetchDetail(ctx, pageURL)
			if err != nil || d == nil {
				return
			}
			var folderURL string
			var folderEps []model.DownloadItem
			foundDirect := false
			for _, g := range d.MovieGroups {
				for _, it := range g.Items {
					if it.URL == streamURL {
						foundDirect = true
						break
					}
				}
			}
			if !foundDirect {
				for _, sb := range d.Seasons {
					for _, g := range sb.Groups {
						for _, it := range g.Items {
							if it.URL == streamURL {
								foundDirect = true
								break
							}
						}
					}
					if foundDirect {
						break
					}
					for _, fl := range sb.FolderLinks {
						if fl.URL == streamURL {
							foundDirect = true
							break
						}
					}
				}
			}
			if !foundDirect {
				streamNoQ := strings.Split(streamURL, "?")[0]
				for _, sb := range d.Seasons {
					for _, fl := range sb.FolderLinks {
						flNoQ := strings.Split(fl.URL, "?")[0]
						if fl.IsFolder && strings.HasPrefix(streamNoQ, flNoQ) {
							if eps, fErr := a.scraper.FetchDirectoryEpisodes(ctx, fl.URL); fErr == nil && len(eps) > 0 {
								folderURL = fl.URL
								folderEps = eps
							}
							break
						}
					}
					if folderURL != "" {
						break
					}
				}
			}
			a.dataMu.Lock()
			a.pendingResumeDetail = d
			a.pendingResumeStreamURL = streamURL
			a.pendingResumeFolderURL = folderURL
			a.pendingResumeFolderItems = folderEps
			a.dataMu.Unlock()
			winui.PostWake()
		}()
	}

	winui.SetAnimTimer(true)
	winui.RequestRedraw()
}

func (a *App) removeFromHistory(key string) {
	for _, e := range a.watchHistory {
		if e.Key == key && e.StreamURL != "" {
			a.player.RemoveCachedURL(e.StreamURL)
			break
		}
	}
	a.watchHistory = history.Remove(a.watchHistory, key)
	if a.activeWatch != nil && a.activeWatch.Key == key {
		a.activeWatch = nil
	}
	if len(a.watchHistory) == 0 {
		delete(a.rowScrollX, "home:continue")
		delete(a.rowTargetX, "home:continue")
	}
	a.refreshCacheStats()
	a.saveWatchHistoryAsync()
	a.showToast("از لیست ادامه تماشا حذف شد")
	winui.RequestRedraw()
}

func (a *App) quickPlayFromURL(pageURL, fallbackTitle string) {
	if pageURL == "" {
		return
	}
	if a.view != ViewPlayer {
		a.pushHistory()
	}
	a.view = ViewPlayer
	a.trackMenuOpen = false
	a.qualityMenuOpen = false
	a.episodeMenuOpen = false
	a.autoNextDismissed = ""
	a.autoNextTriggered = ""
	a.player.Stop()
	a.activeWatch = nil
	a.playlist = nil
	a.playlistIdx = 0
	a.qualityOptions = nil
	a.qualityIdx = 0
	a.lastVideoSeq = 0
	a.playPrefixTitle = fallbackTitle

	a.quickPlayGen++
	gen := a.quickPlayGen
	a.quickPlayURL = pageURL
	a.quickPlayLoading = true
	a.quickPlayErr = ""
	a.osdVisibleUntil = time.Now().Add(4000 * time.Millisecond)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		defer cancel()

		res := &pendingQuickPlay{gen: gen}
		d, err := a.scraper.FetchDetail(ctx, pageURL)
		if err != nil || d == nil {
			if err != nil {
				res.errMsg = err.Error()
			} else {
				res.errMsg = "خطا در دریافت اطلاعات صفحه"
			}
			a.dataMu.Lock()
			a.pendingQP = res
			a.dataMu.Unlock()
			winui.PostWake()
			return
		}

		res.detail = d
		u, list, idx := findFirstPlayable(d)
		if u == "" {
			var fErrLast error
			for _, sb := range d.Seasons {
				for _, fl := range sb.FolderLinks {
					if !fl.IsFolder || fl.URL == "" {
						continue
					}
					eps, fErr := a.scraper.FetchDirectoryEpisodes(ctx, fl.URL)
					if fErr != nil {
						fErrLast = fErr
						continue
					}
					if len(eps) > 0 {
						tiers := model.GroupItemsByQualityTier(eps, fl.Label, fl.AudioKind)
						if len(tiers) > 0 && len(tiers[0].Items) > 0 {
							res.folderURL = fl.URL
							res.folderItems = eps
							res.items = tiers[0].Items
							res.idx = 0
							u = tiers[0].Items[0].URL
							break
						}
					}
				}
				if u != "" {
					break
				}
			}
			if u == "" {
				if fErrLast != nil {
					res.errMsg = fErrLast.Error()
				} else {
					res.errMsg = "لینک قابل پخشی برای این عنوان یافت نشد."
				}
			}
		} else {
			res.items = list
			res.idx = idx
		}

		a.dataMu.Lock()
		a.pendingQP = res
		a.dataMu.Unlock()
		winui.PostWake()
	}()

	winui.SetAnimTimer(true)
	winui.RequestRedraw()
}

func (a *App) startPlayback(items []model.DownloadItem, idx int, prefixTitle string) {
	if idx < 0 || idx >= len(items) {
		return
	}
	a.quickPlayLoading = false
	a.quickPlayErr = ""
	if a.view == ViewPlayer && a.activeWatch != nil {
		a.syncActiveWatchProgress(false)
	}
	item := items[idx]
	if a.view != ViewPlayer {
		a.pushHistory()
	}
	a.view = ViewPlayer
	a.trackMenuOpen = false
	a.qualityMenuOpen = false
	a.episodeMenuOpen = false
	a.autoNextDismissed = ""
	a.autoNextTriggered = ""
	if prefixTitle != "" {
		a.playPrefixTitle = prefixTitle
	}

	a.dataMu.Lock()
	det := a.detail
	var foldersCopy map[string][]model.DownloadItem
	if len(a.folderItems) > 0 {
		foldersCopy = make(map[string][]model.DownloadItem, len(a.folderItems))
		for k, v := range a.folderItems {
			foldersCopy[k] = v
		}
	}
	a.dataMu.Unlock()

	opts, activeIdx := model.CollectQualityOptions(det, foldersCopy, item)
	a.qualityOptions = opts
	a.qualityIdx = activeIdx

	if activeIdx >= 0 && activeIdx < len(opts) && len(opts[activeIdx].Playlist) > 0 {
		a.playlist = opts[activeIdx].Playlist
		a.playlistIdx = opts[activeIdx].PlaylistIdx
	} else {
		a.playlist = items
		a.playlistIdx = idx
	}

	pageURL := ""
	title := a.playPrefixTitle
	imageURL := ""
	posterURL := ""
	isSeries := false
	seasonTitle := ""
	if det != nil {
		pageURL = det.URL
		if det.Title != "" {
			title = det.Title
		}
		imageURL = det.BannerURL
		if imageURL == "" {
			imageURL = det.PosterURL
		}
		posterURL = det.PosterURL
		isSeries = det.IsSeries
		seasonTitle = findSeasonTitleForURL(det, foldersCopy, item.URL)
	}
	if a.activeWatch != nil && (pageURL == "" || a.activeWatch.PageURL == pageURL) {
		if pageURL == "" {
			pageURL = a.activeWatch.PageURL
		}
		if title == "" {
			title = a.activeWatch.Title
		}
		if imageURL == "" {
			imageURL = a.activeWatch.ImageURL
		}
		if posterURL == "" {
			posterURL = a.activeWatch.PosterURL
		}
		if !isSeries {
			isSeries = a.activeWatch.IsSeries
		}
		if seasonTitle == "" {
			seasonTitle = a.activeWatch.SeasonTitle
		}
	}
	if title == "" {
		title = item.Label
	}
	key := pageURL
	if key == "" {
		key = item.URL
	}
	epLabel := ""
	if isSeries || (!strings.EqualFold(strings.TrimSpace(item.Label), strings.TrimSpace(title)) && item.Label != "") {
		epLabel = item.Label
	}
	qual := item.Quality
	if qual == "" {
		if res := model.ParseResolution(item.Label, item.URL); res > 0 {
			qual = fmt.Sprintf("%dp", res)
		}
	}
	entry := history.Entry{
		Key:          key,
		PageURL:      pageURL,
		Title:        title,
		ImageURL:     imageURL,
		PosterURL:    posterURL,
		IsSeries:     isSeries,
		SeasonTitle:  seasonTitle,
		EpisodeLabel: epLabel,
		Quality:      qual,
		AudioKind:    item.AudioKind,
		StreamURL:    item.URL,
		Position:     0,
		Duration:     0,
		UpdatedAt:    time.Now().Unix(),
	}
	a.activeWatch = &entry
	a.watchHistory = history.Upsert(a.watchHistory, entry)
	a.lastHistorySave = time.Now()
	a.saveWatchHistoryAsync()

	a.lastVideoSeq = 0
	a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)
	a.onlineSubOpen = false
	a.onlineSubLoading = false
	a.onlineSubErr = ""
	a.onlineSubResults = nil
	a.onlineSubScrollY = 0
	a.onlineSubMaxScr = 0
	a.onlineSubBusyURL = ""
	a.onlineSubForURL = ""
	a.onlineSubGen++

	a.player.Open(item.URL, formatPlayTitle(a.playPrefixTitle, item))
	winui.SetAnimTimer(true)
	winui.RequestRedraw()
}

func (a *App) switchQuality(optIdx int) {
	if optIdx < 0 || optIdx >= len(a.qualityOptions) {
		return
	}
	if optIdx == a.qualityIdx {
		a.qualityMenuOpen = false
		return
	}
	opt := a.qualityOptions[optIdx]
	snap := a.player.Snapshot()
	curPos := snap.Position
	a.qualityIdx = optIdx
	a.qualityMenuOpen = false
	a.lastVideoSeq = 0
	a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)

	if len(opt.Playlist) > 0 {
		a.playlist = opt.Playlist
		a.playlistIdx = opt.PlaylistIdx
	}

	if a.activeWatch != nil {
		a.activeWatch.StreamURL = opt.Item.URL
		if opt.Item.Quality != "" {
			a.activeWatch.Quality = opt.Item.Quality
		} else if opt.ShortLabel != "" {
			a.activeWatch.Quality = opt.ShortLabel
		}
		if opt.Item.AudioKind != "" {
			a.activeWatch.AudioKind = opt.Item.AudioKind
		}
		if snap.Duration > 0 {
			a.activeWatch.Duration = snap.Duration
		}
		if curPos >= 0 {
			a.activeWatch.Position = curPos
		}
		a.activeWatch.UpdatedAt = time.Now().Unix()
		a.watchHistory = history.Upsert(a.watchHistory, *a.activeWatch)
		a.lastHistorySave = time.Now()
		a.saveWatchHistoryAsync()
	}

	a.player.OpenAt(opt.Item.URL, formatPlayTitle(a.playPrefixTitle, opt.Item), curPos)
	a.showToast("تغییر کیفیت به " + opt.ShortLabel)
	winui.SetAnimTimer(true)
	winui.RequestRedraw()
}

func (a *App) pushHistory() {
	if len(a.history) > 20 {
		a.history = a.history[1:]
	}
	a.history = append(a.history, navEntry{
		view:    a.view,
		scrollY: a.scrollY,
		detail:  a.detail,
		query:   a.searchQuery,
	})
}

func (a *App) goBack() {
	if a.view == ViewSettings && a.cacheInputFocused {
		a.commitCacheInput()
		a.cacheInputFocused = false
	}
	if a.view == ViewPlayer {
		a.syncActiveWatchProgress(true)
		a.activeWatch = nil
		a.quickPlayGen++
		a.quickPlayLoading = false
		a.quickPlayErr = ""
		a.quickPlayURL = ""
		a.trackMenuOpen = false
		a.trackMenuTab = 0
		a.qualityMenuOpen = false
		a.episodeMenuOpen = false
		a.autoNextDismissed = ""
		a.autoNextTriggered = ""
		winui.SetCursorHidden(false)
		if winui.IsFullscreen() {
			winui.ToggleFullscreen()
		}
		a.player.Stop()
	}
	if len(a.history) == 0 {
		a.view = ViewHome
		a.scrollY = 0
		a.targetScrollY = 0
		winui.RequestRedraw()
		return
	}
	prev := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.view = prev.view
	a.scrollY = prev.scrollY
	a.targetScrollY = prev.scrollY
	if prev.detail != nil {
		a.detail = prev.detail
		a.detailURL = prev.detail.URL
	}
	winui.RequestRedraw()
}

func (a *App) stepAnimations(dt float32) bool {
	active := false
	k := float32(1.0 - math.Exp(float64(-15.0*dt)))
	if k < 0.05 {
		k = 0.05
	} else if k > 1.0 {
		k = 1.0
	}

	// Vertical scroll smoothing
	if math.Abs(float64(a.targetScrollY-a.scrollY)) > 0.4 {
		a.scrollY += (a.targetScrollY - a.scrollY) * k
		active = true
	} else {
		a.scrollY = a.targetScrollY
	}
	if a.scrollY < 0 {
		a.scrollY = 0
		a.targetScrollY = 0
	}
	if a.maxScrollY > 0 && a.scrollY > a.maxScrollY {
		a.scrollY = a.maxScrollY
		a.targetScrollY = a.maxScrollY
	}

	// Horizontal row scroll smoothing
	for id, tgt := range a.rowTargetX {
		cur := a.rowScrollX[id]
		if math.Abs(float64(tgt-cur)) > 0.4 {
			a.rowScrollX[id] = cur + (tgt-cur)*k
			active = true
		} else {
			a.rowScrollX[id] = tgt
		}
	}

	// Hover glow & card zoom interpolation
	for id, cur := range a.hoverAnim {
		target := float32(0)
		if id == a.hoverID {
			target = 1
		}
		if math.Abs(float64(target-cur)) > 0.01 {
			a.hoverAnim[id] = cur + (target-cur)*k
			active = true
		} else if target == 0 {
			delete(a.hoverAnim, id)
		} else {
			a.hoverAnim[id] = 1
		}
	}
	if a.hoverID != "" {
		if _, exists := a.hoverAnim[a.hoverID]; !exists {
			a.hoverAnim[a.hoverID] = 0.05
			active = true
		}
	}

	// Spinner & Hero auto-advance
	a.dataMu.Lock()
	loading := a.homeLoading || a.searchLoading || a.detailLoading
	for _, b := range a.folderLoading {
		if b {
			loading = true
			break
		}
	}
	heroCount := 0
	if a.home != nil {
		heroCount = len(a.home.Hero)
	}
	homeReady := !a.homeLoading || a.home != nil || a.homeErr != ""
	a.dataMu.Unlock()

	if !a.splashDone {
		active = true
		if float32(time.Since(a.launchAt).Seconds()) >= 1.25 && homeReady {
			a.splashFade -= dt / 0.35
			if a.splashFade <= 0 {
				a.splashFade = 0
				a.splashDone = true
			}
		}
	}

	if loading {
		a.spinAngle += dt * 5.4
		active = true
	}

	if a.view == ViewHome && heroCount > 1 && time.Now().After(a.heroAutoAt) {
		a.heroIdx = (a.heroIdx + 1) % heroCount
		a.heroAutoAt = time.Now().Add(7 * time.Second)
	}

	if a.view == ViewPlayer {
		a.syncActiveWatchProgress(false)

		a.dataMu.Lock()
		qp := a.pendingQP
		if qp != nil && qp.gen == a.quickPlayGen {
			a.pendingQP = nil
		} else {
			qp = nil
		}
		pendingDet := a.pendingResumeDetail
		pendingStream := a.pendingResumeStreamURL
		pendingFolderURL := a.pendingResumeFolderURL
		pendingFolderEps := a.pendingResumeFolderItems
		a.pendingResumeDetail = nil
		a.pendingResumeStreamURL = ""
		a.pendingResumeFolderURL = ""
		a.pendingResumeFolderItems = nil
		if pendingFolderURL != "" && len(pendingFolderEps) > 0 {
			a.folderItems[pendingFolderURL] = pendingFolderEps
		}
		var foldersSnap map[string][]model.DownloadItem
		if len(a.folderItems) > 0 {
			foldersSnap = make(map[string][]model.DownloadItem, len(a.folderItems))
			for fk, fv := range a.folderItems {
				foldersSnap[fk] = fv
			}
		}
		a.dataMu.Unlock()

		if qp != nil {
			a.quickPlayLoading = false
			if qp.errMsg != "" || len(qp.items) == 0 {
				if qp.errMsg != "" {
					a.quickPlayErr = qp.errMsg
				} else {
					a.quickPlayErr = "لینک قابل پخشی یافت نشد."
				}
			} else {
				a.dataMu.Lock()
				a.detail = qp.detail
				a.detailURL = qp.detail.URL
				a.folderItems = make(map[string][]model.DownloadItem)
				a.folderLoading = make(map[string]bool)
				a.folderErr = make(map[string]string)
				a.folderExpanded = make(map[string]bool)
				a.selectedTier = make(map[string]int)
				if qp.folderURL != "" && len(qp.folderItems) > 0 {
					a.folderItems[qp.folderURL] = qp.folderItems
					a.folderExpanded[qp.folderURL] = true
				}
				a.dataMu.Unlock()
				a.startPlayback(qp.items, qp.idx, qp.detail.Title)
			}
		}

		if pendingDet != nil && a.activeWatch != nil && a.activeWatch.StreamURL == pendingStream {
			a.detail = pendingDet
			a.detailURL = pendingDet.URL
			curItem := model.DownloadItem{
				Label:     a.activeWatch.EpisodeLabel,
				Quality:   a.activeWatch.Quality,
				URL:       a.activeWatch.StreamURL,
				AudioKind: a.activeWatch.AudioKind,
			}
			if curItem.Label == "" {
				curItem.Label = a.activeWatch.Title
			}
			opts, activeIdx := model.CollectQualityOptions(pendingDet, foldersSnap, curItem)
			a.qualityOptions = opts
			a.qualityIdx = activeIdx
			if activeIdx >= 0 && activeIdx < len(opts) && len(opts[activeIdx].Playlist) > 0 {
				a.playlist = opts[activeIdx].Playlist
				a.playlistIdx = opts[activeIdx].PlaylistIdx
			}
			changed := false
			if a.activeWatch.ImageURL == "" && pendingDet.BannerURL != "" {
				a.activeWatch.ImageURL = pendingDet.BannerURL
				changed = true
			}
			if a.activeWatch.PosterURL == "" && pendingDet.PosterURL != "" {
				a.activeWatch.PosterURL = pendingDet.PosterURL
				changed = true
			}
			if a.activeWatch.SeasonTitle == "" {
				if st := findSeasonTitleForURL(pendingDet, foldersSnap, a.activeWatch.StreamURL); st != "" {
					a.activeWatch.SeasonTitle = st
					changed = true
				}
			}
			if changed {
				a.watchHistory = history.Upsert(a.watchHistory, *a.activeWatch)
				a.saveWatchHistoryAsync()
			}
		}

		snap := a.player.Snapshot()
		if a.quickPlayLoading || a.onlineSubLoading || a.onlineSubBusyURL != "" || snap.State == player.StateLoading || snap.State == player.StatePlaying {
			a.spinAngle += dt * 5.4
			active = true
		} else if snap.State == player.StatePaused && snap.BufferedFrac < 0.999 && time.Since(a.lastBufCheck) >= 350*time.Millisecond {
			a.lastBufCheck = time.Now()
			if math.Abs(float64(snap.BufferedFrac-a.lastBufFrac)) > 0.002 {
				a.lastBufFrac = snap.BufferedFrac
				active = true
			}
		}
		if time.Now().Before(a.osdVisibleUntil) {
			active = true
		}
	}

	if a.view == ViewSettings {
		a.creditPhase += dt * 1.35
		if a.creditPhase > 2*math.Pi {
			a.creditPhase -= 2 * math.Pi
		}
		active = true
	}

	if a.searchFocused || (a.view == ViewSettings && a.cacheInputFocused) {
		active = true
	}
	if a.toastMsg != "" && time.Now().Before(a.toastUntil) {
		active = true
	} else if a.toastMsg != "" && time.Now().After(a.toastUntil) {
		a.toastMsg = ""
	}

	return active
}

func (a *App) registerHit(id string, r winui.Rect, cursor bool, onClick func(x, y float32)) {
	a.hitBoxes = append(a.hitBoxes, hitBox{
		id:      id,
		rect:    r,
		cursor:  cursor,
		onClick: onClick,
	})
}

func (a *App) registerRowRegion(id string, r winui.Rect, maxScroll float32) {
	a.rowRegions = append(a.rowRegions, rowRegion{
		id:        id,
		rect:      r,
		maxScroll: maxScroll,
	})
}

func (a *App) getHover(id string) float32 {
	return a.hoverAnim[id]
}

func (a *App) OnRender(width, height int, dpiScale float32) {
	a.width = width
	a.height = height
	if dpiScale > 0 {
		a.dpiScale = dpiScale
	}

	now := time.Now()
	dt := float32(now.Sub(a.lastFrameTime).Seconds())
	a.lastFrameTime = now
	if dt <= 0 || dt > 0.1 {
		dt = 0.016
	}

	animMore := a.stepAnimations(dt)
	a.hitBoxes = a.hitBoxes[:0]
	a.rowRegions = a.rowRegions[:0]

	winui.Clear(ColBg)

	switch a.view {
	case ViewHome:
		winui.SetCursorHidden(false)
		a.renderHome()
		a.renderHeader()
	case ViewSearch:
		winui.SetCursorHidden(false)
		a.renderSearch()
		a.renderHeader()
	case ViewDetail:
		winui.SetCursorHidden(false)
		a.renderDetail()
		a.renderDetailBackButton()
	case ViewSettings:
		winui.SetCursorHidden(false)
		a.renderSettings()
		a.renderDetailBackButton()
	case ViewPlayer:
		a.renderPlayer()
	}

	if !a.splashDone {
		a.renderSplash()
	}

	// Render transient toast notification
	if a.toastMsg != "" && time.Now().Before(a.toastUntil) {
		tw := winui.MeasureTextWidth(a.toastMsg, 13, 600) + 38
		tr := winui.Rect{
			X: (float32(width) - tw) * 0.5,
			Y: float32(height) - 72,
			W: tw,
			H: 38,
		}
		a.drawScaledGlow(tr.X+tr.W*0.5, tr.Y+tr.H*0.5, tr.W*0.6, 36, a.theme.Preset.Glow, 0.25)
		winui.FillRoundedRect(tr, 19, ColDrawer)
		winui.StrokeRoundedRect(tr, 19, 1.2, a.theme.Preset.Accent.WithAlpha(0.85))
		winui.DrawText(a.toastMsg, tr, 13, 600, ColText, winui.AlignCenter, winui.VAlignCenter, false, true)
	}

	a.updateHoverAt(a.pointerX, a.pointerY)
	winui.SetAnimTimer(animMore)
}

func (a *App) updateHoverAt(x, y float32) {
	newHover := ""
	hand := false
	for i := len(a.hitBoxes) - 1; i >= 0; i-- {
		hb := a.hitBoxes[i]
		if hb.rect.Contains(x, y) {
			newHover = hb.id
			hand = hb.cursor
			break
		}
	}
	if a.view == ViewPlayer && (a.draggingSeek || a.draggingVol) {
		hand = true
	}
	if newHover != a.hoverID {
		a.hoverID = newHover
		winui.SetAnimTimer(true)
	}
	winui.SetCursorHand(hand)
}

func (a *App) OnMouseMove(x, y float32) {
	moved := math.Abs(float64(x-a.pointerX)) > 1.5 || math.Abs(float64(y-a.pointerY)) > 1.5
	a.pointerX = x
	a.pointerY = y
	if moved {
		a.lastMouseMov = time.Now()
	}

	if a.view == ViewPlayer {
		if moved || a.draggingSeek || a.draggingVol {
			a.osdVisibleUntil = time.Now().Add(3200 * time.Millisecond)
			winui.SetCursorHidden(false)
		}
		if a.draggingSeek && a.seekBarRect.W > 1 {
			frac := (x - a.seekBarRect.X) / a.seekBarRect.W
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}
			snap := a.player.Snapshot()
			if snap.Duration > 0 {
				a.player.Seek(float64(frac) * snap.Duration)
			}
		} else if a.draggingVol && a.volBarRect.W > 1 {
			frac := (x - a.volBarRect.X) / a.volBarRect.W
			a.player.SetVolume(frac)
		}
		winui.SetAnimTimer(true)
	}

	prev := a.hoverID
	a.updateHoverAt(x, y)
	if a.hoverID != prev {
		winui.RequestRedraw()
	}
}

func (a *App) OnMouseButton(button int, down bool, x, y float32) {
	a.pointerX = x
	a.pointerY = y

	if button == 3 && down {
		a.goBack()
		return
	}

	if button != 0 {
		return
	}

	if !down {
		wasSeeking := a.draggingSeek
		a.draggingSeek = false
		a.draggingVol = false
		if wasSeeking && a.view == ViewPlayer {
			a.syncActiveWatchProgress(true)
		}
		return
	}

	if a.view == ViewPlayer {
		a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)
	}

	wasFocused := a.searchFocused
	if a.view != ViewPlayer && a.view != ViewDetail && a.view != ViewSettings && a.searchRect.Contains(x, y) {
		a.searchFocused = true
	} else {
		a.searchFocused = false
	}
	if wasFocused != a.searchFocused {
		winui.RequestRedraw()
	}

	if a.view == ViewSettings {
		wasCacheFocused := a.cacheInputFocused
		if a.cacheInputRect.Contains(x, y) {
			a.cacheInputFocused = true
		} else if wasCacheFocused {
			a.commitCacheInput()
			a.cacheInputFocused = false
		}
		if wasCacheFocused != a.cacheInputFocused {
			winui.SetAnimTimer(true)
			winui.RequestRedraw()
		}
	} else {
		a.cacheInputFocused = false
	}

	for i := len(a.hitBoxes) - 1; i >= 0; i-- {
		hb := a.hitBoxes[i]
		if hb.rect.Contains(x, y) && hb.onClick != nil {
			hb.onClick(x, y)
			winui.RequestRedraw()
			return
		}
	}

	if a.view == ViewPlayer {
		if a.trackMenuOpen || a.qualityMenuOpen || a.episodeMenuOpen {
			a.trackMenuOpen = false
			a.qualityMenuOpen = false
			a.episodeMenuOpen = false
		} else if !a.quickPlayLoading && a.quickPlayErr == "" {
			a.player.TogglePause()
		}
		winui.RequestRedraw()
	}
}

func (a *App) OnMouseWheel(delta, x, y float32, shift bool) {
	if a.view == ViewPlayer {
		if a.episodeMenuOpen && a.epMenuMaxScroll > 0 && a.epMenuRect.Contains(x, y) {
			a.epMenuScrollY -= delta * 42
			if a.epMenuScrollY < 0 {
				a.epMenuScrollY = 0
			} else if a.epMenuScrollY > a.epMenuMaxScroll {
				a.epMenuScrollY = a.epMenuMaxScroll
			}
			a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)
			winui.RequestRedraw()
			return
		}
		if a.trackMenuOpen && a.onlineSubOpen && a.onlineSubMaxScr > 0 && a.onlineSubRect.Contains(x, y) {
			a.onlineSubScrollY -= delta * 46
			if a.onlineSubScrollY < 0 {
				a.onlineSubScrollY = 0
			} else if a.onlineSubScrollY > a.onlineSubMaxScr {
				a.onlineSubScrollY = a.onlineSubMaxScr
			}
			a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)
			winui.RequestRedraw()
			return
		}
		if a.trackMenuOpen && a.trackMenuTab == 0 && !a.onlineSubOpen && a.subMenuMaxScroll > 0 && a.subMenuRect.Contains(x, y) {
			a.subMenuScrollY -= delta * 36
			if a.subMenuScrollY < 0 {
				a.subMenuScrollY = 0
			} else if a.subMenuScrollY > a.subMenuMaxScroll {
				a.subMenuScrollY = a.subMenuMaxScroll
			}
			a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)
			winui.RequestRedraw()
			return
		}
		snap := a.player.Snapshot()
		a.player.SetVolume(snap.Volume + delta*0.06)
		a.osdVisibleUntil = time.Now().Add(2500 * time.Millisecond)
		winui.RequestRedraw()
		return
	}

	if shift && (a.view == ViewHome || a.view == ViewDetail) {
		for _, rr := range a.rowRegions {
			if rr.rect.Contains(x, y) && rr.maxScroll > 0 {
				t := a.rowTargetX[rr.id] - delta*140
				if t < 0 {
					t = 0
				} else if t > rr.maxScroll {
					t = rr.maxScroll
				}
				a.rowTargetX[rr.id] = t
				winui.SetAnimTimer(true)
				winui.RequestRedraw()
				return
			}
		}
	}

	a.targetScrollY -= delta * 96
	if a.targetScrollY < 0 {
		a.targetScrollY = 0
	}
	if a.maxScrollY > 0 && a.targetScrollY > a.maxScrollY {
		a.targetScrollY = a.maxScrollY
	}
	winui.SetAnimTimer(true)
	winui.RequestRedraw()
}

func (a *App) OnKeyDown(vk int, ctrl, shift, alt bool) {
	if a.view == ViewPlayer {
		a.osdVisibleUntil = time.Now().Add(3200 * time.Millisecond)
		switch vk {
		case winui.VKSpace:
			a.player.TogglePause()
		case winui.VKLeft:
			a.player.SeekRelative(-10)
		case winui.VKRight:
			a.player.SeekRelative(10)
		case winui.VKUp:
			a.player.SetVolume(a.player.Snapshot().Volume + 0.08)
		case winui.VKDown:
			a.player.SetVolume(a.player.Snapshot().Volume - 0.08)
		case 'M', 'm':
			a.player.ToggleMute()
		case 'C', 'c', 'S', 's':
			sp := a.player.Snapshot()
			if len(sp.SubTracks) > 0 || sp.ExtSubName != "" {
				if a.player.ToggleSubtitles() {
					a.showToast("زیرنویس: روشن")
				} else {
					a.showToast("زیرنویس: خاموش")
				}
			} else {
				a.showToast("این ویدیو زیرنویس داخلی ندارد")
			}
		case 'G', 'g':
			a.player.AdjustSubtitleOffset(-0.5)
			a.showToast(fmt.Sprintf("زمان‌بندی زیرنویس: %+.1f ثانیه", a.player.Snapshot().SubOffset))
		case 'H', 'h':
			a.player.AdjustSubtitleOffset(0.5)
			a.showToast(fmt.Sprintf("زمان‌بندی زیرنویس: %+.1f ثانیه", a.player.Snapshot().SubOffset))
		case 'Q', 'q':
			a.trackMenuOpen = false
			a.episodeMenuOpen = false
			a.qualityMenuOpen = !a.qualityMenuOpen
			if a.qualityMenuOpen {
				a.qualityMenuVersion = ""
			}
		case 'E', 'e':
			if len(a.playlist) > 1 {
				a.trackMenuOpen = false
				a.qualityMenuOpen = false
				a.episodeMenuOpen = !a.episodeMenuOpen
				if a.episodeMenuOpen {
					a.scrollEpisodeMenuToActive()
				}
			}
		case 'F', 'f', winui.VKF11:
			winui.ToggleFullscreen()
		case winui.VKEscape:
			if a.trackMenuOpen || a.qualityMenuOpen || a.episodeMenuOpen {
				a.trackMenuOpen = false
				a.qualityMenuOpen = false
				a.episodeMenuOpen = false
			} else if winui.IsFullscreen() {
				winui.ToggleFullscreen()
			} else {
				a.goBack()
			}
		}
		winui.RequestRedraw()
		return
	}

	if a.view != ViewDetail && a.view != ViewSettings && ((ctrl && (vk == 'F' || vk == 'f')) || (!a.searchFocused && vk == 0xBF)) {
		a.searchFocused = true
		winui.SetAnimTimer(true)
		winui.RequestRedraw()
		return
	}

	if a.view == ViewSettings && a.cacheInputFocused {
		switch vk {
		case winui.VKBack:
			runes := []rune(a.cacheInputText)
			if len(runes) > 0 {
				a.cacheInputText = string(runes[:len(runes)-1])
			}
			winui.RequestRedraw()
			return
		case winui.VKReturn:
			a.commitCacheInput()
			a.cacheInputFocused = false
			winui.RequestRedraw()
			return
		case winui.VKEscape:
			a.cacheInputText = strconv.Itoa(a.settings.CacheLimitMB)
			a.cacheInputFocused = false
			winui.RequestRedraw()
			return
		}
		return
	}

	if a.searchFocused {
		switch vk {
		case winui.VKBack:
			runes := []rune(a.searchQuery)
			if len(runes) > 0 {
				a.searchQuery = string(runes[:len(runes)-1])
				a.triggerSearch(false)
			}
			winui.RequestRedraw()
			return
		case winui.VKReturn:
			a.triggerSearch(true)
			return
		case winui.VKEscape:
			a.searchFocused = false
			winui.RequestRedraw()
			return
		case 'V', 'v':
			if ctrl {
				clip := strings.ReplaceAll(winui.GetClipboard(), "\r", "")
				clip = strings.ReplaceAll(clip, "\n", " ")
				if clip != "" {
					a.searchQuery += clip
					a.triggerSearch(false)
					winui.RequestRedraw()
				}
				return
			}
		}
		return
	}

	switch vk {
	case winui.VKEscape:
		if a.view != ViewHome {
			a.goBack()
		}
	case winui.VKF5:
		switch a.view {
		case ViewDetail:
			a.reloadDetail()
		case ViewSettings:
			a.refreshCacheStats()
			winui.RequestRedraw()
		case ViewSearch:
			a.scraper.ClearCache()
			a.triggerSearch(true)
		default:
			a.loadHome(true)
		}
	case winui.VKF11:
		winui.ToggleFullscreen()
	case winui.VKDown:
		a.targetScrollY += 100
		winui.SetAnimTimer(true)
	case winui.VKUp:
		a.targetScrollY -= 100
		if a.targetScrollY < 0 {
			a.targetScrollY = 0
		}
		winui.SetAnimTimer(true)
	case winui.VKPrior:
		a.targetScrollY -= float32(a.height) * 0.7
		if a.targetScrollY < 0 {
			a.targetScrollY = 0
		}
		winui.SetAnimTimer(true)
	case winui.VKNext:
		a.targetScrollY += float32(a.height) * 0.7
		winui.SetAnimTimer(true)
	}
}

func (a *App) OnChar(r rune) {
	if a.view == ViewSettings && a.cacheInputFocused {
		var digit rune
		switch {
		case r >= '0' && r <= '9':
			digit = r
		case r >= '۰' && r <= '۹':
			digit = '0' + (r - '۰')
		case r >= '٠' && r <= '٩':
			digit = '0' + (r - '٠')
		default:
			return
		}
		if len(a.cacheInputText) < 5 {
			a.cacheInputText += string(digit)
			winui.RequestRedraw()
		}
		return
	}
	if a.view == ViewPlayer || !a.searchFocused {
		return
	}
	if r < 0x20 || r == 0x7F {
		return
	}
	a.searchQuery += string(r)
	a.triggerSearch(false)
	winui.RequestRedraw()
}

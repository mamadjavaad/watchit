//go:build windows

package app

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"
	"watchit/internal/cache"
	"watchit/internal/model"
	"watchit/internal/player"
	"watchit/internal/scraper"
	"watchit/internal/settings"
	"watchit/internal/winui"
)

type ViewKind int

const (
	ViewHome ViewKind = iota
	ViewSearch
	ViewDetail
	ViewPlayer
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

// App coordinates scraping, image caching, Fluent Direct2D UI rendering, and video playback.
type App struct {
	scraper  *scraper.Client
	imgCache *cache.ImageCache
	player   *player.Player

	width    int
	height   int
	dpiScale float32

	settings     settings.Settings
	theme        ThemeState
	settingsOpen bool
	settingsAnim float32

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
	dataMu sync.Mutex

	// Home view
	home        *model.HomePage
	homeLoading bool
	homeErr     string
	heroIdx     int
	heroAutoAt  time.Time

	// Detail view
	detail        *model.MediaDetail
	detailURL     string
	detailLoading bool
	detailErr     string
	detailGen     uint64
	folderItems   map[string][]model.DownloadItem
	folderLoading map[string]bool
	folderErr     map[string]string

	// Player UI state
	playlist        []model.DownloadItem
	playlistIdx     int
	playPrefixTitle string
	qualityOptions  []model.QualityOption
	qualityIdx      int
	qualityMenuOpen bool
	lastVideoSeq    uint64
	videoScratch    []byte
	seekBarRect     winui.Rect
	volBarRect      winui.Rect
	draggingSeek    bool
	draggingVol     bool
	trackMenuOpen   bool
	osdVisibleUntil time.Time

	// Toast
	toastMsg   string
	toastUntil time.Time
}

// NewApp constructs the WatchIt application controller.
func NewApp() *App {
	cfg := settings.Load()
	a := &App{
		scraper:       scraper.NewClient(),
		settings:      cfg,
		theme:         resolveTheme(cfg),
		rowScrollX:    make(map[string]float32),
		rowTargetX:    make(map[string]float32),
		hoverAnim:     make(map[string]float32),
		folderItems:   make(map[string][]model.DownloadItem),
		folderLoading: make(map[string]bool),
		folderErr:     make(map[string]string),
		lastFrameTime: time.Now(),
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

	a.loadHome(false)
	return a
}

// Run launches the Win32/Direct2D window and blocks until closed.
func (a *App) Run() int {
	return winui.Run("WatchIt Cinema", 1340, 840, a)
}

func (a *App) applySettings(s settings.Settings) {
	a.settings = s
	a.theme = resolveTheme(s)
	winui.SetAnimTimer(true)
	winui.RequestRedraw()
	go func(copyS settings.Settings) {
		_ = settings.Save(copyS)
	}(s)
}

func (a *App) OnClose() {
	if a.searchTimer != nil {
		a.searchTimer.Stop()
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

func (a *App) expandFolder(dirURL string) {
	a.dataMu.Lock()
	if a.folderLoading[dirURL] {
		a.dataMu.Unlock()
		return
	}
	a.folderLoading[dirURL] = true
	a.folderErr[dirURL] = ""
	a.dataMu.Unlock()
	winui.SetAnimTimer(true)
	winui.RequestRedraw()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
		defer cancel()
		items, err := a.scraper.FetchDirectoryEpisodes(ctx, dirURL)
		a.dataMu.Lock()
		a.folderLoading[dirURL] = false
		if err != nil {
			a.folderErr[dirURL] = err.Error()
		} else if len(items) == 0 {
			a.folderErr[dirURL] = "No playable video files found in folder."
		} else {
			a.folderItems[dirURL] = items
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

func (a *App) startPlayback(items []model.DownloadItem, idx int, prefixTitle string) {
	if idx < 0 || idx >= len(items) {
		return
	}
	item := items[idx]
	if a.view != ViewPlayer {
		a.pushHistory()
	}
	a.view = ViewPlayer
	a.settingsOpen = false
	a.trackMenuOpen = false
	a.qualityMenuOpen = false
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
	a.lastVideoSeq = 0
	a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)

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
	curPos := a.player.Snapshot().Position
	a.qualityIdx = optIdx
	a.qualityMenuOpen = false
	a.lastVideoSeq = 0
	a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)

	if len(opt.Playlist) > 0 {
		a.playlist = opt.Playlist
		a.playlistIdx = opt.PlaylistIdx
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
	if a.view == ViewPlayer {
		a.trackMenuOpen = false
		a.qualityMenuOpen = false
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

	// Settings drawer slide animation
	drawerTarget := float32(0)
	if a.settingsOpen {
		drawerTarget = 1
	}
	if math.Abs(float64(drawerTarget-a.settingsAnim)) > 0.01 {
		a.settingsAnim += (drawerTarget - a.settingsAnim) * k
		active = true
	} else {
		a.settingsAnim = drawerTarget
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
	a.dataMu.Unlock()

	if loading {
		a.spinAngle += dt * 5.4
		active = true
	}

	if a.view == ViewHome && heroCount > 1 && !a.settingsOpen && time.Now().After(a.heroAutoAt) {
		a.heroIdx = (a.heroIdx + 1) % heroCount
		a.heroAutoAt = time.Now().Add(7 * time.Second)
	}

	if a.view == ViewPlayer {
		snap := a.player.Snapshot()
		if snap.State == player.StateLoading || snap.State == player.StatePlaying {
			a.spinAngle += dt * 5.4
			active = true
		}
		if time.Now().Before(a.osdVisibleUntil) {
			active = true
		}
	}

	if a.searchFocused {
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
		a.renderHome()
		a.renderHeader()
	case ViewSearch:
		a.renderSearch()
		a.renderHeader()
	case ViewDetail:
		a.renderDetail()
		a.renderHeader()
	case ViewPlayer:
		a.renderPlayer()
	}

	if a.view != ViewPlayer && (a.settingsOpen || a.settingsAnim > 0.01) {
		a.renderSettingsDrawer()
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
	if newHover != a.hoverID {
		a.hoverID = newHover
		winui.SetAnimTimer(true)
	}
	winui.SetCursorHand(hand)
}

func (a *App) OnMouseMove(x, y float32) {
	a.pointerX = x
	a.pointerY = y
	a.lastMouseMov = time.Now()

	if a.view == ViewPlayer {
		a.osdVisibleUntil = time.Now().Add(3000 * time.Millisecond)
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
		if a.settingsOpen {
			a.settingsOpen = false
			winui.SetAnimTimer(true)
			winui.RequestRedraw()
		} else {
			a.goBack()
		}
		return
	}

	if button != 0 {
		return
	}

	if !down {
		a.draggingSeek = false
		a.draggingVol = false
		return
	}

	if a.view == ViewPlayer {
		a.osdVisibleUntil = time.Now().Add(3500 * time.Millisecond)
	}

	wasFocused := a.searchFocused
	if a.view != ViewPlayer && !a.settingsOpen && a.searchRect.Contains(x, y) {
		a.searchFocused = true
	} else {
		a.searchFocused = false
	}
	if wasFocused != a.searchFocused {
		winui.RequestRedraw()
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
		if a.trackMenuOpen || a.qualityMenuOpen {
			a.trackMenuOpen = false
			a.qualityMenuOpen = false
		} else {
			a.player.TogglePause()
		}
		winui.RequestRedraw()
	}
}

func (a *App) OnMouseWheel(delta, x, y float32, shift bool) {
	if a.view == ViewPlayer {
		snap := a.player.Snapshot()
		a.player.SetVolume(snap.Volume + delta*0.06)
		a.osdVisibleUntil = time.Now().Add(2500 * time.Millisecond)
		winui.RequestRedraw()
		return
	}

	if a.settingsOpen {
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
			if len(a.player.Snapshot().SubTracks) > 0 {
				if a.player.ToggleSubtitles() {
					a.showToast("زیرنویس: روشن")
				} else {
					a.showToast("زیرنویس: خاموش")
				}
			} else {
				a.showToast("این ویدیو زیرنویس داخلی ندارد")
			}
		case 'Q', 'q':
			a.trackMenuOpen = false
			a.qualityMenuOpen = !a.qualityMenuOpen
		case 'F', 'f', winui.VKF11:
			winui.ToggleFullscreen()
		case winui.VKEscape:
			if a.trackMenuOpen || a.qualityMenuOpen {
				a.trackMenuOpen = false
				a.qualityMenuOpen = false
			} else if winui.IsFullscreen() {
				winui.ToggleFullscreen()
			} else {
				a.goBack()
			}
		}
		winui.RequestRedraw()
		return
	}

	if a.settingsOpen && vk == winui.VKEscape {
		a.settingsOpen = false
		winui.SetAnimTimer(true)
		winui.RequestRedraw()
		return
	}

	if (ctrl && (vk == 'F' || vk == 'f')) || (!a.searchFocused && vk == 0xBF) {
		a.settingsOpen = false
		a.searchFocused = true
		winui.SetAnimTimer(true)
		winui.RequestRedraw()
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

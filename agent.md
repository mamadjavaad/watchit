# WatchIt Cinema — Agent Guide (`agent.md`)

A complete technical map for any AI coding agent or developer adding features, fixing bugs, or maintaining **WatchIt Cinema** across **Windows**, **macOS (Apple Silicon)**, and **Android**.

---

## 1. Project Overview

**WatchIt Cinema** is a native, zero-browser-shell cinema app for streaming movies & TV series from Film2Media mirrors with RTL Persian UI, smart disk caching, multi-track & online subtitles, and automatic GitHub Releases update checking.

- **Repository:** `https://github.com/mamadjavaad/watchit.git` (default branch: `master`)
- **Module:** `watchit` (Go `1.24`, **zero external dependencies** in root `go.mod` — Go stdlib only!)
- **Compiled default version:** `v0.0.3-alpha` in `internal/updater/updater.go` (overridden in CI via `-ldflags "-X watchit/internal/updater.CurrentVersion=<tag>"`; Android `versionCode`/`versionName` live in `android/app/build.gradle.kts`).
- **Two UI frontends sharing one Go core:**
  1. **Desktop UI (Windows & macOS):** Custom immediate-mode GPU canvas built in Go (`internal/app` + `internal/player`) backed by a CGo native renderer (`internal/winui`: Direct2D/DirectWrite on Windows, Cocoa/CoreGraphics/CoreText on macOS).
  2. **Android UI:** Native Jetpack Compose + Media3 ExoPlayer (`android/`) calling the shared Go core via a `gomobile`-compiled AAR (`mobilecore/` → `android/app/libs/watchitcore.aar`).

---

## 2. Core Architecture & Data Flow

```text
                        ┌───────────────────────────────────────┐
                        │        Shared Pure-Go Core            │
                        │  (zero deps, stdlib only, Go 1.24)    │
                        │                                       │
                        │  internal/model      (types, tiers)   │
                        │  internal/scraper    (HTTP, failover) │
                        │  internal/settings   (settings.json)  │
                        │  internal/history    (history.json)   │
                        │  internal/cache      (image cache)    │
                        │  internal/mediacache (256 KiB proxy)  │
                        │  internal/subtitle   (SRT/VTT/online) │
                        │  internal/updater    (GH Releases)    │
                        └───────────────┬───────────────────────┘
                                        │
                 ┌──────────────────────┴───────────────────────┐
                 ▼                                              ▼
┌─────────────────────────────────┐           ┌─────────────────────────────────┐
│  Desktop (Windows & macOS)      │           │  Android (arm64 / arm)          │
│  cmd/watchit/main.go            │           │  mobilecore/bridge.go (gomobile)│
│  internal/app/*     (UI state)  │           │  android/.../*.kt (Compose UI)  │
│  internal/player/*  (FFmpeg)    │           │  Media3 ExoPlayer               │
│  internal/winui/*   (D2D/Cocoa) │           │  WatchItCore wrapper (Models.kt)│
└─────────────────────────────────┘           └─────────────────────────────────┘
```

---

## 3. Repository File Map

### Shared Core (Pure Go, Cross-Platform)
| Path | Purpose |
| :--- | :--- |
| `go.mod` | Root module (`watchit`, Go `1.24`, **keep zero external deps!**). |
| `internal/model/types.go` | Core structs: `HeroItem`, `MediaCard`, `Section`, `HomePage`, `SearchItem`, `DownloadItem`, `QualityTier`, `DownloadGroup`, `SeasonBlock`, `Person`, `MediaDetail` (includes `IMDbID`). |
| `internal/model/quality.go` | `CollectQualityOptions`, `GroupItemsByQualityTier`, `ParseResolution`, `DetectQualityLabel`, `DetectAudioKind`, `CleanEpisodeLabel`. |
| `internal/scraper/client.go` | `Client` with HTTP/2, in-memory TTL cache, `BaseURL` (`https://www.myf2mi.top`), `FallbackBaseURL` (`https://myfilm2mx.top`), `DynamicRedirectURL` (`https://fmdynamic.sidequest.dpdns.org`), `CDNBaseURL` (`https://intocdn.top`), `UserAgent`, `ErrGeoBlocked`. |
| `internal/scraper/domain.go` | Multi-stage domain failover (`primary → fallback → dynamic redirector`), handles HTTP 302, `<meta http-equiv="refresh">`, JS `location.href` redirects, and rewrites stale domains stored in `history.json`. |
| `internal/scraper/home.go` | Parses homepage hero slider & showcase sections (`FetchHome`, `ParseHome`). |
| `internal/scraper/search.go` | Queries `/quick-search` (`Search`, movies & series only). |
| `internal/scraper/detail.go` | Parses detail pages (`FetchDetail`, `ParseDetail`): banner, poster, IMDb rating, **`IMDbID` (`tt\d+`)**, plot, genres, runtime, age rating, country, cast/directors, modern/legacy download groups, directory listings (`FetchDirectoryEpisodes`), and related items. |
| `internal/settings/settings.go` | Atomic JSON persistence for `Settings` (`AccentID`, `GlowLevel`, `SubSize`, `SubColor`, `CacheLimitMB`). Default: `midnight_indigo`, `cinema`, `1.0`, `white`, `500` MB (range `100..10240`). |
| `internal/history/history.go` | Atomic JSON persistence for Continue Watching (`MaxEntries = 20`, newest first). |
| `internal/cache/` | In-memory / image byte cache used by Desktop UI. *(Note: referenced by `internal/app/state.go`.)* |
| `internal/mediacache/cache.go` | Discrete 256 KiB chunk disk cache (`ChunkSize = 256 << 10`) with `meta.json` + `chunks/`, LRU eviction, protected playback window, and exact disk-usage accounting. |
| `internal/mediacache/proxy.go` | Local loopback HTTP streaming proxy: zero-delay progressive streaming (32 KiB immediate flush on miss), aligned 256 KiB disk commits, **single focused read-ahead worker (+24 MiB)** with auto-disable on HTTP `429`/`503`/`509`, EOF-probe guard so MKV Cues / MP4 `moov` probes don't hijack playhead/buffer bar. |
| `internal/subtitle/subtitle.go` | `Cue` struct, `DecodeBytes` (UTF-8 w/ & w/o BOM, UTF-16 LE/BE, full **Windows-1256 Persian ANSI** table), `CleanText` (strips HTML/ASS tags), `ParseBytes`, streaming `ParseStream`, `ActiveAt`. |
| `internal/subtitle/online.go` | Zero-API-key online subtitle engine: `CleanSearchTitle`, `ExtractSeasonEpisode` (S01E02, 1x02, Persian `فصل/قسمت`), 2-tier IMDb ID fallback (`ResolveIMDbID` via `v3.sg.media-imdb.com/suggestion/...`), parallel **Subf2m** (`subf2m.co`, ZIP extraction via stdlib `archive/zip`) + **OpenSubtitles v3** (`opensubtitles-v3.strem.io`, direct `.srt`), Persian-first sorting, `DownloadAndParse`. |
| `internal/updater/updater.go` | GitHub Releases checker (`mamadjavaad/watchit`): queries `/repos/.../releases?per_page=15` (so `-alpha` prereleases are included), SemVer 2.0 + prerelease comparison, picks platform asset (`.zip` / `.dmg` / `.apk`). |

### Desktop Player & Platform Engine (`//go:build windows || darwin`)
| Path | Purpose |
| :--- | :--- |
| `cmd/watchit/main.go` | Entrypoint: calls `runtime.LockOSThread()`, creates `app.NewApp()`, runs UI loop. |
| `cmd/watchit/watchit.rc`, `watchit_windows_amd64.syso` | Windows executable icon/manifest resource. |
| `internal/player/ffmpeg.go` | `FindFFmpeg()` (checks exe dir, macOS `Contents/Resources`, cwd, standard paths, `PATH`), `Probe()` via `ffprobe -print_format json` (case-insensitive tags via `tagCI`, `Default`/`Forced` stream dispositions). |
| `internal/player/subtitle.go` | `IsBitmapSubCodec`, `IsTextSubCodec`, `isPersianTrack`, `PickDefaultSubTrack` (prefers non-forced Persian text track), `ParseSRTStream`. |
| `internal/player/subcache.go` | Lightweight per-track JSON cue disk cache (`<cacheDir>/../subs/<sha256(url)>.json`, capped at 20 MiB, zero extra network downloads) + sorted deduping `mergeSubtitleCue`. |
| `internal/player/player.go` | FFmpeg streaming engine: raw BGRA video pipe + `s16le` 48kHz stereo TCP loopback audio + **simultaneous capture of up to 32 embedded text subtitle tracks** via loopback TCP. Uses `-copyts` + `setpts=%.4f*(PTS-STARTPTS)` + `framePTS := seekSec + float64(frameIdx)*speed/fps` for exact seek/speed sync. Instant 0ms switching between captured text tracks & external/online cues (`SetExternalSubtitleCues`, `LoadExternalSubtitle`). Stall watchdog flips to `StateLoading` after 2.5s freeze. |
| `internal/player/proxy.go` | Fallback local TLS proxy when needed (e.g. macOS static `ffmpeg`/`ffprobe` TLS cert workaround). |
| `internal/player/audio_windows.go`, `audio_darwin.go` | Native audio output (`WaveOut` via WinMM on Windows, CoreAudio on macOS). |
| `internal/player/exec_windows.go`, `exec_darwin.go` | `hideCmdWindow(cmd)` (suppresses console flash on Windows). |
| `internal/winui/winui.go`, `callbacks.go`, `renderer.h` | Go ↔ CGo bridge exposing drawing primitives (`FillRoundedRect`, `FillAngleGradRect`, `FillGrad4Rect`, `DrawRadialGlow`, `DrawSpinner`, `DrawText`, `PushRectClip`, `SetCursorHidden`, vector icons, image upload/evict, video frame blit). |
| `internal/winui/renderer_windows.cpp` | Direct2D / DirectWrite / WIC / Win32 window implementation. |
| `internal/winui/renderer_darwin.cpp` | Objective-C++ Cocoa / CoreGraphics / CoreText / ImageIO implementation. |
| `internal/winui/fonts_embed.go` + `fonts/*.ttf` | Embedded `Vazirmatn` (4 weights) and `Audiowide` fonts. |

### Desktop UI (`internal/app`, `//go:build windows || darwin`)
| Path | Purpose |
| :--- | :--- |
| `internal/app/state.go` | Central `App` struct, navigation (`ViewHome`, `ViewSearch`, `ViewDetail`, `ViewPlayer`, `ViewSettings`), event handlers (`OnRender`, `OnMouseMove`, `OnMouseButton`, `OnMouseWheel`, `OnKeyDown`, `OnChar`, `OnResize`), animation loop (`updateAnimations`), async loaders, updater trigger, external/online subtitle triggers. |
| `internal/app/theme.go` | Color tokens, 8 `AccentPresets` (default `midnight_indigo` gradient), `resolveTheme`, RTL helpers (`hasRTL`, `alignRightEdge`), `drawScaledGlow`, `drawGlassPanel`, `drawGradientCard`, `drawPillButton`, `drawIconCircle`, `drawBadge`, `drawCachedImage`. |
| `internal/app/brand_embed.go`, `brand_logo*.png` | Embedded WatchIt logo images for splash & navbar. |
| `internal/app/os_helpers_windows.go`, `os_helpers_darwin.go` | `openBrowserURL` (`ShellExecuteW` / `open`) and `openSubtitleFileDialog` (`GetOpenFileNameW` w/ `OFN_NOCHANGEDIR` / `osascript`). |
| `internal/app/ui_header.go` | Persistent top navbar (Home/Search) & floating Back button (`renderDetailBackButton`, used on Detail & Settings). |
| `internal/app/ui_splash.go` | Launch splash screen (centered logo + gradient glow + fade out once Home loads). |
| `internal/app/ui_home.go` | Hero slider, update banner, Continue Watching row, showcase horizontal rows. |
| `internal/app/ui_search.go` | Search results grid. |
| `internal/app/ui_detail.go` | Movie/series detail page (backdrop, metadata, plot, cast, seasons/quality tiers, folder expansion, related items). |
| `internal/app/ui_player.go` | Video canvas, OSD, auto-hide mouse cursor, YouTube-style buffered seek bar, volume/fullscreen controls, quality popover, 2-tab track/subtitle settings popover (Persian-first scrollable all-track list), and online subtitle search popover (`renderOnlineSubPopover`). |
| `internal/app/ui_settings.go` | Full-page Settings: header w/ Reset ghost pill (`بازگشت به پیش‌فرض`), Streaming Cache card (`[ −100 \| <input> MB \| +100 ]`), Updates card, Theme/Glow card, Subtitle Defaults card w/ live preview, and animated orbiting gradient-glow creator pill (`Made by mamadjavaad`). |

### Android Bridge & Compose UI
| Path | Purpose |
| :--- | :--- |
| `mobilecore/bridge.go` | `gomobile bind` facade exporting JSON-string-returning functions (`Init`, `InitCache`, `FetchHomeJSON`, `SearchJSON`, `FetchDetailJSON`, `FetchFolderTiersJSON`, `GetQualityOptionsJSON`, `QuickPlayJSON`, `GetHistoryJSON`, `SaveHistoryJSON`, `GetSettingsJSON`, `SaveSettingsJSON`, `SaveSubtitleSettingsJSON`, `SaveCacheLimitMB`, `GetCacheStatsJSON`, `ClearMediaCache`, `ResetSettingsJSON`, `StartStreamProxy`, `StopStreamProxy`, `GetStreamBufferedFraction`, `GetAppVersion`, `CheckUpdateJSON`, `ParseSubtitleJSON`, `SearchOnlineSubtitlesJSON`, `DownloadOnlineSubtitleJSON`). |
| `android/app/build.gradle.kts` | `applicationId = "com.watchit.cinema"`, `minSdk = 24`, `targetSdk = 35`, `compileSdk = 35`, Compose BOM `2024.10.01`, Media3 `1.4.1`, Coil `2.7.0`, keystore env var signing (`WATCHIT_KEYSTORE`, etc.). |
| `android/app/src/main/java/com/watchit/cinema/Models.kt` | Kotlin data classes + `WatchItCore` object wrapping `mobilecore.Mobilecore`. |
| `android/app/src/main/java/com/watchit/cinema/Theme.kt` | Colors, `AccentPresets`, `VazirmatnFontFamily`, `AudiowideFontFamily`, `AccentPillButton`, **VSync-driven `WatchItSpinner(modifier, color, strokeWidth)`** (immune to `ANIMATOR_DURATION_SCALE = 0`). |
| `android/app/src/main/java/com/watchit/cinema/MainActivity.kt` | Navigation backstack (`Route.Home`, `Route.Search`, `Route.Detail`, `Route.Player`, `Route.Settings`), startup splash, update check, `startQuickPlay`, `startPlaylistPlay`, `resumeFromHistory`. |
| `android/app/src/main/java/com/watchit/cinema/HomeAndSearchScreens.kt` | Home (hero, update banner, Continue Watching, sections) & Search UI. |
| `android/app/src/main/java/com/watchit/cinema/DetailScreen.kt` | Detail page with seasons, quality tiers, folder expansion, cast, related. |
| `android/app/src/main/java/com/watchit/cinema/PlayerScreen.kt` | Landscape immersive Media3 ExoPlayer, buffered timeline, double-tap seek, quality picker, 2-tab track/subtitle settings dialog (Persian-first sorted tracks, `onPositionDiscontinuity` cleanup), external `.srt`/`.vtt` picker (`OpenDocument`), and online subtitle search view. |
| `android/app/src/main/java/com/watchit/cinema/SettingsScreen.kt` | Full-page Settings matching Desktop (header Reset chip, editable cache bar, Updates card, Theme/Glow, Subtitle Defaults, orbiting `CreatorSignaturePill`). |

### Tooling & CI/CD
| Path | Purpose |
| :--- | :--- |
| `tools/genicon/main.go` + `source_logo.png` | Generates app icons (`assets/watchit.png`, `assets/watchit_macos.png`, etc.) used by CI for Android drawables & macOS `.icns`. |
| `.github/workflows/build.yml` | Builds **all 3 platforms** on push to `main`/`master`, tags `v*`, or `workflow_dispatch`: Android signed APK (`WatchIt-Android.apk`), macOS arm64 DMG (`WatchIt-macOS-arm64.dmg` w/ bundled static ffmpeg/ffprobe + TLS probe test), Windows amd64 portable ZIP (`WatchIt-Windows-amd64.zip` w/ bundled shared ffmpeg/ffprobe + DLLs). Publishes GitHub Release when tagged `v*` or `release_tag` input is given. |
| `.github/workflows/release.yml` | Publishes a GitHub Release from artifacts of an already-successful `build.yml` run without rebuilding. |

---

## 4. Storage Paths & Runtime Files

| Data | Desktop (Windows) | Desktop (macOS) | Android |
| :--- | :--- | :--- | :--- |
| `settings.json` | `%LOCALAPPDATA%\WatchIt\settings.json` | `~/Library/Application Support/WatchIt/settings.json` | `context.filesDir` (`WATCHIT_DATA_DIR`) |
| `history.json` | `%LOCALAPPDATA%\WatchIt\history.json` | `~/Library/Application Support/WatchIt/history.json` | `context.filesDir` (`WATCHIT_DATA_DIR`) |
| Media disk cache | `<exeDir>\cache\media\` | `<cacheDir>/media/` | `context.cacheDir` (`WATCHIT_CACHE_DIR`) |
| Subtitle cue cache | `<exeDir>\cache\subs\<sha256>.json` | `<cacheDir>/subs/<sha256>.json` | N/A (ExoPlayer handles tracks) |

*(Both `settings` and `history` honor `WATCHIT_DATA_DIR` if set.)*

---

## 5. Critical Invariants & Pitfalls (Read Before Editing!)

1. **Zero external dependencies in root `go.mod`:** Keep root `go.mod` pure stdlib. Only `gomobile` in CI pulls `golang.org/x/mobile/bind` temporarily.
2. **Always update BOTH Desktop AND Android UIs** unless the user explicitly targets one platform. Desktop (`internal/app`) serves both Windows & macOS; Android (`android/`) is separate Jetpack Compose code.
3. **`gomobile` signature rules (`mobilecore/bridge.go`):** Exported functions MUST only use supported primitive types (`string`, `int`, `int64`, `float64`, `bool`, `[]byte`, `error`). Complex structs are always marshaled/unmarshaled as JSON strings.
4. **Never use Material `CircularProgressIndicator` on Android:** Some devices run with `ANIMATOR_DURATION_SCALE = 0`, which freezes Material spinners. Always use `WatchItSpinner(modifier = Modifier.size(...), color = ..., strokeWidth = ...)` (VSync `withFrameNanos`-driven). Note: the first parameter is `modifier`, **not** `size`.
5. **Subtitle seeking on Desktop MUST keep `-copyts`:**
   - Do **not** remove `-copyts` before `-ss` in `internal/player/player.go`. Without it, FFmpeg resets subtitle timestamps to `0` at the nearest keyframe, causing severe drift and truncating crossing cues.
   - Keep `setpts=%.4f*(PTS-STARTPTS)` (relative to `STARTPTS`) and `framePTS := seekSec + float64(frameIdx)*speed/fps`.
   - Do **not** wipe `p.subTrackCues` or `p.extSubCues` on seek, speed change, or audio switch.
6. **Streaming cache (`internal/mediacache/proxy.go`):**
   - Commit completed 256 KiB chunks (`writeChunk`) and call `recordPlaybackProgress` **before** `w.Write` + `flusher.Flush()` so clients reading EOF immediately see accurate `BufferedFraction()` (critical for macOS CI).
   - Keep the EOF-probe guard so MKV Cues / MP4 `moov` reads at the end of a file don't hijack playhead or jump the buffer bar to 100%.
   - Keep only 1 background read-ahead worker and auto-disable it on `429`/`503`/`509` (Iran CDN `limit_conn` protection).
7. **Windows local Go memory cap & PowerShell 5.1:**
   - Run Go commands locally with `$env:GOMAXPROCS="2"` and `-p=2` to avoid Windows virtual memory exhaustion (`errno=1455`).
   - Do **not** use `&&` or `||` in PowerShell 5.1 — use `;` and check `$LASTEXITCODE`.
8. **Android SDK is NOT installed locally** on the Windows dev machine: verify Kotlin edits carefully by checking imports, function signatures (e.g., `WatchItSpinner`), and exact `{}` / `()` balance (`0`), plus cross-compile `./mobilecore` with `GOOS=android GOARCH=arm64 CGO_ENABLED=0`. Full APK compilation runs on GitHub Actions.
9. **Never commit secrets, binaries, or cache:** `watchit.exe`, `cache/`, `dist/`, and keystores are gitignored. Never push unless the user explicitly asks.
10. **Watch out for multi-match `edit_file` targets:** Use plenty of surrounding context lines when editing Go/Kotlin files so closing braces or `winui.PostWake()` blocks never match more than once.
11. **Persian UI copy convention:** Buffering text is **"در حال آماده سازی..."** (not "در حال بافرینگ..."). Use `VazirmatnFontFamily` (Android) / `autoRTL = true` and `alignRightEdge(...)` (Desktop) for Persian labels.

---

## 6. Common Commands (Windows PowerShell 5.1)

### Vet & Test Core + Player
```powershell
$env:GOMAXPROCS="2"
go vet -p=2 ./...
go test -p=2 -v ./internal/subtitle ./internal/scraper ./internal/model ./internal/settings ./internal/history ./internal/mediacache ./internal/updater ./internal/player
```

### Android Pure-Go Cross-Compile Check
```powershell
$env:GOMAXPROCS="2"; $env:GOOS="android"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"
go build -p=2 ./mobilecore
Remove-Item Env:\GOOS, Env:\GOARCH, Env:\CGO_ENABLED
```

### Build Windows Executable & Smoke Test
```powershell
$env:GOMAXPROCS="2"
go build -p=2 -ldflags="-H=windowsgui -s -w" -o watchit.exe ./cmd/watchit
$p = Start-Process -FilePath ".\watchit.exe" -PassThru
Start-Sleep -Seconds 2
"ALIVE=$(-not $p.HasExited) TITLE=$($p.MainWindowTitle)"
if (-not $p.HasExited) { $p.CloseMainWindow() | Out-Null }
```

### Kotlin Brace / Paren Sanity Check
```powershell
foreach ($f in Get-ChildItem "android\app\src\main\java\com\watchit\cinema\*.kt") {
    $t = [System.IO.File]::ReadAllText($f.FullName, [System.Text.Encoding]::UTF8)
    $b = ([regex]::Matches($t, '\{')).Count - ([regex]::Matches($t, '\}')).Count
    $p = ([regex]::Matches($t, '\(')).Count - ([regex]::Matches($t, '\)')).Count
    "$($f.Name): braces=$b parens=$p"
}
```

### Push Fallback (if HTTP 408 occurs)
```powershell
git -c http.version=HTTP/1.1 -c http.postBuffer=524288000 push origin master
```

---

## 7. Playbook: How to Add New Features

### Adding a New Shared Setting
1. Add the field, constant default, and validation/clamp in `internal/settings/settings.go`.
2. Add unit test coverage in `internal/settings/settings_test.go`.
3. Add UI control in `internal/app/ui_settings.go` (calling `a.applySettings(next)`).
4. Expose/save it in `mobilecore/bridge.go` (keep `SaveSettingsJSON` / `SaveSubtitleSettingsJSON` from wiping unrelated fields).
5. Add the field & parser/saver in `android/app/src/main/java/com/watchit/cinema/Models.kt` and render the control in `SettingsScreen.kt` (wire handler in `MainActivity.kt`).

### Adding a New Online Subtitle Provider
1. Add a provider fetcher + HTML/JSON parser in `internal/subtitle/online.go` and invoke it in parallel inside `searchOnlineWithCfg`.
2. Return `OnlineResult` with `Language` (`"fa"` or `"en"`), `LangLabel` (`"فارسی"` or `"انگلیسی"`), `DownloadURL`, `IsZip`, and `EpMatched`.
3. Add an offline `httptest.NewServer` test case in `internal/subtitle/online_test.go`.
4. Both Desktop & Android pick up new providers automatically from `subtitle.SearchOnline`.

### Adding a New Scraper Field
1. Add field to the appropriate struct in `internal/model/types.go`.
2. Extract it in `internal/scraper/{home,search,detail}.go` and add a fixture check in `internal/scraper/scraper_test.go`.
3. Forward it in `mobilecore/bridge.go` (`mobileDetail`, `quickPlayResponse`, etc.) and parse it in `Models.kt`.

### Adding a New Desktop View / Modal
1. Add `ViewKind` constant (if full page) in `internal/app/state.go`, plus `scrollY`/`targetScrollY`/`maxScrollY` wiring.
2. Create `internal/app/ui_<name>.go` using existing helpers from `theme.go` (`drawGlassPanel`, `drawPillButton`, `drawScaledGlow`, `alignRightEdge`).
3. Register hit regions via `a.registerHit(id, rect, cursor, handler)` and handle scroll/keys in `OnMouseWheel` / `OnKeyDown`.
4. Check `ui_header.go` (`renderDetailBackButton`) so the floating Back pill clears page headers cleanly.
5. Mirror the feature in Jetpack Compose under `android/app/src/main/java/com/watchit/cinema/` and wire routes in `MainActivity.kt`.

### Releasing a New Version
1. Push commits to `master` so `.github/workflows/build.yml` builds all 3 platforms.
2. Either push a tag (`git tag v0.0.x-alpha; git push origin v0.0.x-alpha`) to build & release automatically with `-ldflags` version injection, **or** run `.github/workflows/release.yml` manually to publish artifacts from an existing successful `build.yml` run.
3. Update `android/app/build.gradle.kts` (`versionCode` + `versionName`) and `internal/updater/updater.go` (`CurrentVersion`) when bumping versions for local builds.

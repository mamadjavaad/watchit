# WatchIt — Native Windows Cinema App

High-performance, zero-browser-shell Windows desktop cinema application written in Go with native **Direct2D 1.1**, **DirectWrite** (Persian RTL + English LTR), **WIC** GPU texture decoding, **Windows 11 Dark DWM**, and an embedded **FFmpeg + WinMM `waveOut`** video player.

## Features
- **Zero Browser Shell**: Fetches `https://www.myf2mi.top/` HTML and `/quick-search?q=...&sort=modified_at%3Adesc` JSON directly using pooled HTTP/2 requests.
- **Fluent Cinema Glow UI**: Hardware-accelerated Direct2D frosted glass panels, radial cinema glow halos, 60fps smooth scroll & hover interpolation, and 0% idle CPU.
- **Clean Catalog**: Shows only the Hero Spotlight and Movie/TV showcase rows (no footer, no login/signup modals, no notification clutter).
- **Rich Detail Pages**: Displays banner, poster, IMDb rating, genres, plot (`entry-excerpt`), and the `#downloads` section (movies, modern multi-season series, and expandable legacy series directory links).
- **Embedded Video Player**: Streams directly inside the app with real-time Ambilight glow, audio track switching (Dubbed / Original), playback speed control, timeline seeking, volume/mute, Prev/Next episode navigation, and borderless fullscreen (`F` / `F11`).

## Build & Test
```powershell
go test -v ./internal/scraper/... ./internal/player/...
go build -ldflags="-H=windowsgui -s -w" -o watchit.exe ./cmd/watchit
```

> **Note**: Direct media streaming from the site's CDN (`abrtech.top`) may return HTTP 503 if a VPN is active (the site restricts media downloads to Iran IPs).

# PrintDesk

Lightweight, local-first Windows print shop intake & printer routing app built with Go, embedded pure-Go SQLite (`modernc.org/sqlite`), embedded Bangla/English web UI, and native Windows printer APIs (`winspool.drv` + `Windows.Data.Pdf` / `System.Drawing.Printing`).

## Key Features

- **Zero extra drivers or runtimes:** Uses already-installed Windows printers automatically (e.g., `TOSHIBA e-STUDIO2323AM`, `EPSON L3110 Series`), with auto-detected capability probing plus **manual Admin overrides** for Color, Auto-Duplex, and default Paper Size (`A4`).
- **Conditional customer upload page (বাংলা default + EN toggle):**
  - Mobile-first public page with instant `বাংলা / EN` switcher.
  - Duplex (double-sided) option dynamically appears **only** when the selected print option & printer support auto-duplex.
  - Exact odd-page duplex pricing: `copies × (floor(pages / 2) × duplex_rate + (pages % 2) × single_rate)` (e.g., 5 pages at ৳2 single / ৳3 double = `2 duplex + 1 single = ৳8`).
  - Live upload confirmation with pickup code (`#101`), live status polling, **Upload another file** button, and browser-saved previous upload history.
- **Smart file handling:**
  - **PDF & Images (JPG/PNG/WebP/GIF/BMP/TIFF):** Exact page count, instant price quote, true grayscale enforcement when B&W, eligible for auto-print.
  - **Office docs (DOC/DOCX/XLS/XLSX/PPT/PPTX/RTF/TXT):** Accepted with zero extra installs and **automatically queued as `Needs review`** so you can open them in your installed Office app, confirm pages/price, and mark done.
- **Custom Admin-defined Print Options & Pricing:**
  - Add/edit/hide/reorder options with both **Bangla** and **English** labels, assigned installed printer, color mode, 1-sided & 2-sided per-sheet rates, and per-option auto-print eligibility.
- **Strict security separation:**
  - Public customer upload page binds to `0.0.0.0:8080` (configurable).
  - Admin Desk binds strictly to `127.0.0.1:8081` (loopback only) so port forwarding or Cloudflare Tunnel **never** exposes admin controls.
- **Networking / Public Link:**
  - Local LAN Wi-Fi URL + pure-Go generated QR code (`/api/admin/qr.png`).
  - Optional zero-config Cloudflare Quick Tunnel (`cloudflared`) launcher right from the UI.
  - Custom URL override for router port forwarding or named tunnels.
- **Local storage, stats, tray icon & boot auto-start:**
  - SQLite database stored locally (`printdesk-data/printdesk.sqlite`).
  - Uploaded files saved directly to a configurable PC folder organized by date (`YYYY-MM-DD/`), with optional auto-delete retention (`0 = off`).
  - One-click **Pause uploads**, **Sound chime**, **Paid/Unpaid** toggle, queue search, `Needs review` count badge, overflow row menu (`⋯`), and `Today / Last 7 days / All time` stats.
  - Native Windows **system tray icon** (`Open Admin Desk`, `Pause/Resume uploads`, `Copy public link`, `Exit PrintDesk`).
  - Toggleable **Start automatically when Windows boots** (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, no admin rights required, launches minimized with `--background`).
- **In-app updates via GitHub Releases:**
  - Admin Desk checks GitHub Releases (including optional `0.0.x` beta prereleases), verifies `checksums.txt` (SHA256), keeps a `.old` rollback copy, and restarts cleanly.

## Binaries

- **Windows (x64):** `dist/printdesk.exe` (single portable ~12 MB binary, zero installs)
- **Linux preview (x64):** `dist/printdesk-linux` (~11 MB binary for local UI/workflow review)

## Running

### On Windows
1. Download `printdesk.exe` from **GitHub Releases** (when published) or copy `dist/printdesk.exe` to a folder on your shop PC (e.g., `C:\PrintDesk\printdesk.exe`). No Go, Node, npm, git, or drivers required.
2. Double-click `printdesk.exe`. It opens a standalone Admin Desk window via built-in Edge `--app=` mode (no address bar/tabs) and adds a **PrintDesk** icon to the Windows system tray.
3. Open **Printers** to verify detected printers (toggle Manual Override if a driver lies about duplex or color).
4. Open **Options & Pricing** to map your Bangla/English options to your installed printers and rates.
5. Open **Public Link** to share/print your LAN QR code, set a port-forwarding or named tunnel URL (for mobile data), or start a Cloudflare Quick Tunnel (requires optional `cloudflared.exe`).
6. Open **Settings & Stats** to enable **Start automatically when Windows boots** (launches minimized with `--background` and shows the tray icon on sign-in) and check **App updates (GitHub Releases)** when new versions are available.

### Updating PrintDesk
- **From inside the app:** Open **Admin Desk → Settings & Stats → App updates**, click **Check for updates**, then **Download & restart** (verifies SHA256 and keeps `printdesk.exe.old` as backup).
- **Manual fallback:** Exit PrintDesk from the system tray, replace `printdesk.exe`, keep your `printdesk-data/` folder untouched, and launch again.

### Creating a Release (maintainers)
Tag pushes matching `v*` trigger `.github/workflows/release.yml`, which tests, builds `printdesk.exe` + `printdesk-linux` + `checksums.txt`, and publishes a GitHub Release (`v0.0.*` and `*-*` tags are automatically marked as beta prereleases):
```bash
git tag v0.0.1
git push origin v0.0.1
```

### On Linux (review / dev preview)
```bash
./dist/printdesk-linux --no-open
# Public customer page: http://127.0.0.1:8080
# Admin desk:           http://127.0.0.1:8081
```

## Building from Source

```bash
go test -v ./...
go build -ldflags="-s -w" -o dist/printdesk-linux ./cmd/printdesk
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w -H=windowsgui" -o dist/printdesk.exe ./cmd/printdesk
```

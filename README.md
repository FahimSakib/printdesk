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
- **Local storage, stats & boot auto-start:**
  - SQLite database stored locally (`printdesk-data/printdesk.sqlite`).
  - Uploaded files saved directly to a configurable PC folder organized by date (`YYYY-MM-DD/`), with optional auto-delete retention (`0 = off`).
  - One-click **Pause uploads**, **Sound chime**, **Paid/Unpaid** toggle, and `Today / Last 7 days / All time` stats.
  - Toggleable **Start automatically when Windows boots** (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, no admin rights required).

## Binaries

- **Windows (x64):** `dist/printdesk.exe` (single portable ~12 MB binary, zero installs)
- **Linux preview (x64):** `dist/printdesk-linux` (~11 MB binary for local UI/workflow review)

## Running

### On Windows
1. Copy `dist/printdesk.exe` to a folder on your shop PC (e.g., `C:\PrintDesk\printdesk.exe`).
2. Double-click `printdesk.exe`. It launches a full standalone Admin Desk window via Edge `--app=` mode (no address bar/tabs).
3. Open **Printers** to verify detected printers (toggle Manual Override if a driver lies about duplex or color).
4. Open **Options & Pricing** to map your Bangla/English options to your installed printers and rates.
5. Open **Public Link** to share your LAN QR code, set a port-forwarding URL, or start a Cloudflare Quick Tunnel.
6. Optional: run with `--background` (automatically used when you enable "Start automatically when Windows boots" in Settings).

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

# PrintDesk — Project Handoff & Status

This file captures every locked product decision, architecture choice, verification result, and honest remaining gap so you can continue smoothly from the `fahim` profile (and push to `github.com/FahimSakib`).

## 1. Locked Requirements (From User Interview)

- **Target OS:** Windows 10/11 (commercial photocopy / print shop). Linux binary included only for local review/testing.
- **No extra drivers or heavy runtimes:** Lists and uses already-installed Windows printers automatically (no Electron, Node, Python, .NET, or LibreOffice required).
- **Example shop printers:**
  - `TOSHIBA e-STUDIO2323AM` (B&W photocopier, **supports auto-duplex**)
  - `EPSON L3110 Series` (Color inkjet, **NO auto-duplex**)
- **Conditional customer UI:** Options shown on the public web page depend dynamically on the selected print option's effective printer capabilities (auto-detected via `winspool.drv` **plus manual Admin overrides**).
- **Admin-defined Print Options:** Custom list (add/edit/reorder/hide), each mapped to:
  - **Bangla label (`name_bn`)** + **English label (`name_en`)** (plus descriptions)
  - Assigned installed printer
  - Color mode (`bw` forced grayscale / `color`)
  - `price_single` (per 1-sided sheet) & `price_duplex` (per 2-sided physical sheet)
  - Paper size default `A4`
  - `allow_duplex` & `auto_print` eligibility toggles
- **Exact Odd-Page Duplex Billing Formula:**
  - `copies * (floor(pages / 2) * price_duplex + (pages % 2) * price_single)`
  - Example: 5-page PDF duplex at `৳2` single / `৳3` double = `2 duplex sheets + 1 single sheet = ৳8` per copy.
- **Smart File Handling:**
  - **PDF & Images (JPG/PNG/WebP/GIF/BMP/TIFF):** Exact page count, instant price, true grayscale enforcement, eligible for auto-print.
  - **Office docs (DOC/DOCX/XLS/XLSX/PPT/PPTX/RTF/TXT):** Accepted with zero extra installs, **automatically routed to `needs_review`** (`price_pending: true`) for operator manual open/review/pricing.
- **Public Web Page (Bangla default + EN switcher):**
  - Default language: **বাংলা (`bn`)** with one-tap **`বাংলা | EN`** toggle.
  - Pickup code confirmation, live status polling, **Upload another file** button, browser-saved previous upload history.
  - Configurable shop name (bn/en), max upload size (`50 MB` default), price symbol (`৳`).
- **Admin Desk & Storage:**
  - Strictly localhost-only (`127.0.0.1:8081`); public upload server isolated on `0.0.0.0:8080`.
  - Local SQLite DB (`WAL` mode, pure-Go `modernc.org/sqlite`).
  - Uploaded files saved directly to configurable PC folder inside `YYYY-MM-DD/` date subfolders, with optional auto-delete retention days (`0 = off`).
  - Controls: one-click **Pause uploads**, **Sound chime** (Web Audio API), **Paid / Unpaid** toggle, **Global mode** (`Approval queue` vs `Auto-print`).
  - Stats: `Today`, `Last 7 days`, `All time` (jobs, printed, pages, sheets, paid/unpaid totals).
  - Networking: LAN IP + pure-Go QR code PNG, optional `cloudflared` Quick Tunnel launcher, custom URL override for router port forwarding.
  - Windows boot auto-start: `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` registry toggle (no admin rights needed, launches with `--background`).
- **UI/UX Design (`/hallmark` v2.0.0):**
  - Scope: `app` (`--genre editorial`), Theme: **Specimen** (oat paper, warm near-black ink, Bodoni Moda wordmark, Geist + Noto Sans Bengali, Geist Mono tabular figures, square 1px rules, `3px double` ledger rule, one ink-blue signal).

## 2. What Is Complete & Verified

- [x] Go module + embedded web assets + pure-Go SQLite + pure-Go QR code (`dist/printdesk.exe` 12 MB, `dist/printdesk-linux` 11 MB).
- [x] Unit tests passing: `internal/docinfo`, `internal/pricing`, `internal/store`.
- [x] Native Windows System Tray icon implemented (`internal/platform/tray.go`, `tray_windows.go`, `tray_other.go`), wired into `cmd/printdesk/main.go`: custom 16×16 Specimen ink-blue badge icon, left-click opens Admin Desk, right-click menu (`Open Admin Desk`, `Pause/Resume uploads`, `Copy public link`, `Exit PrintDesk`), `TaskbarCreated` recovery, and clean `NIM_DELETE` shutdown. `GOOS=windows GOARCH=amd64 go vet ./...` passes cleanly.
- [x] Live API smoke test verified (conditional duplex gating, odd-page `৳8` quote, PDF upload `#101`, DOCX `needs_review` `#102`, QR PNG `200`, public port `404` blocking `/api/admin/overview`).
- [x] Hallmark `sloplint` on `web/css/app.css`: **`0 FAIL, 0 REFLEX, 0 WARN`**.
- [x] Visual screenshots captured in `docs/upload_loaded.png` and `docs/admin_with_jobs.png`.
- [x] `.gitignore` ready (excludes `printdesk-data/`, uploads, SQLite runtime files).

## 3. Honest Gaps / Next Steps Before Real Shop Deployment

1. **Untested on real Windows hardware:** `internal/printer/printer_windows.go` and `internal/platform/tray_windows.go` cross-compile and pass `GOOS=windows go vet ./...`, but `EnumPrintersW`, `DeviceCapabilitiesW`, `Windows.Data.Pdf`, `System.Drawing.Printing`, and `Shell_NotifyIconW` still need a real test run/print on Windows 10/11 with physical Epson L3110 and Toshiba 2323AM drivers.
2. **Optional future expansion:** Simple POS tab (manual walk-in job entry / quick counter receipt), per-printer fallback routing, or addressing `sloplint --render` warnings on the live UI.
3. **Git commit & push:** Public repo `FahimSakib/printdesk`:
   ```bash
   git init -b main
   git add .
   git commit -m "Initial commit: PrintDesk"
   gh repo create FahimSakib/printdesk --public --source=. --push
   ```
   *(Optionally add `dist/` to `.gitignore` if you prefer uploading `printdesk.exe` to GitHub Releases instead.)*

package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"printdesk/internal/docinfo"
	"printdesk/internal/jobs"
	"printdesk/internal/network"
	"printdesk/internal/platform"
	"printdesk/internal/pricing"
	"printdesk/internal/printer"
	"printdesk/internal/store"
	"printdesk/internal/updater"
)

type publicOptionDTO struct {
	ID             int64   `json:"id"`
	NameBN         string  `json:"name_bn"`
	NameEN         string  `json:"name_en"`
	DescriptionBN  string  `json:"description_bn"`
	DescriptionEN  string  `json:"description_en"`
	ColorMode      string  `json:"color_mode"`
	PriceSingle    float64 `json:"price_single"`
	PriceDuplex    float64 `json:"price_duplex"`
	PaperSize      string  `json:"paper_size"`
	SupportsDuplex bool    `json:"supports_duplex"`
	SupportsColor  bool    `json:"supports_color"`
	AutoPrint      bool    `json:"auto_print"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (a *App) effectivePrinters() ([]printer.Info, error) {
	detected, err := printer.ListInstalled()
	if err != nil {
		return nil, err
	}
	configs, err := a.Store.ListPrinterConfigs()
	if err != nil {
		return nil, err
	}
	merged := printer.MergeConfig(detected, configs)
	a.printerCacheMu.Lock()
	a.printerCache = merged
	a.printerCacheExpiry = time.Now().Add(20 * time.Second)
	a.printerCacheMu.Unlock()
	return merged, nil
}

func (a *App) effectivePrintersCached() ([]printer.Info, error) {
	a.printerCacheMu.Lock()
	if time.Now().Before(a.printerCacheExpiry) && a.printerCache != nil {
		out := a.printerCache
		a.printerCacheMu.Unlock()
		return out, nil
	}
	a.printerCacheMu.Unlock()
	return a.effectivePrinters()
}

func randomHexSuffix(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano()%10000, 10)
	}
	return hex.EncodeToString(b)
}

func (a *App) handlePublicConfig(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.GetSettings()
	if err != nil {
		writeErr(w, 500, "failed to load settings")
		return
	}
	opts, err := a.Store.ListOptions(true)
	if err != nil {
		writeErr(w, 500, "failed to load print options")
		return
	}
	printers, _ := a.effectivePrintersCached()

	dto := make([]publicOptionDTO, 0, len(opts))
	for _, o := range opts {
		sc, sd := printer.EffectiveCapabilities(o, printers)
		dto = append(dto, publicOptionDTO{
			ID:             o.ID,
			NameBN:         o.NameBN,
			NameEN:         o.NameEN,
			DescriptionBN:  o.DescriptionBN,
			DescriptionEN:  o.DescriptionEN,
			ColorMode:      o.ColorMode,
			PriceSingle:    o.PriceSingle,
			PriceDuplex:    o.PriceDuplex,
			PaperSize:      o.PaperSize,
			SupportsDuplex: sd,
			SupportsColor:  sc,
			AutoPrint:      o.AutoPrint && st.GlobalMode == "auto",
		})
	}

	writeJSON(w, 200, map[string]any{
		"shop_name_bn":   st.ShopNameBN,
		"shop_name_en":   st.ShopNameEN,
		"price_unit":     st.PriceUnit,
		"uploads_paused": st.UploadsPaused,
		"max_upload_mb":  st.MaxUploadMB,
		"default_lang":   st.DefaultLang,
		"global_mode":    st.GlobalMode,
		"options":        dto,
	})
}

func (a *App) handlePublicQuote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OptionID   int64  `json:"option_id"`
		TotalPages int    `json:"total_pages"`
		PageRange  string `json:"page_range"`
		Copies     int    `json:"copies"`
		Duplex     bool   `json:"duplex"`
		IsOffice   bool   `json:"is_office"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	opt, err := a.Store.GetOption(body.OptionID)
	if err != nil || !opt.Enabled {
		writeErr(w, 404, "print option not found")
		return
	}
	printers, _ := a.effectivePrinters()
	_, supportsDuplex := printer.EffectiveCapabilities(opt, printers)
	res, err := pricing.Calculate(pricing.QuoteInput{
		TotalPages:     body.TotalPages,
		PageRange:      body.PageRange,
		Copies:         body.Copies,
		Duplex:         body.Duplex,
		SupportsDuplex: supportsDuplex,
		PriceSingle:    opt.PriceSingle,
		PriceDuplex:    opt.PriceDuplex,
		IsOfficeReview: body.IsOffice,
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

var reUnsafeName = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)

func sanitizeFilename(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	base = reUnsafeName.ReplaceAllString(base, "_")
	base = strings.Trim(base, "._")
	if base == "" {
		base = "document"
	}
	if len(base) > 120 {
		ext := filepath.Ext(base)
		base = base[:120-len(ext)] + ext
	}
	return base
}

func (a *App) handlePublicUpload(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.GetSettings()
	if err != nil {
		writeErr(w, 500, "settings unavailable")
		return
	}
	if st.UploadsPaused {
		writeErr(w, 503, "Uploads are temporarily paused by the shop operator.")
		return
	}

	maxBytes := int64(st.MaxUploadMB) * 1024 * 1024
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+1024*1024)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeErr(w, 413, fmt.Sprintf("File exceeds the %d MB limit.", st.MaxUploadMB))
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "Please attach a file to print.")
		return
	}
	defer file.Close()

	if header.Size > maxBytes {
		writeErr(w, 413, fmt.Sprintf("File exceeds the %d MB limit.", st.MaxUploadMB))
		return
	}

	if !docinfo.AllowedExtension(header.Filename) {
		writeErr(w, 400, "Supported formats: PDF, Images (JPG/PNG/WebP), and Office documents (DOC/DOCX/XLS/XLSX/PPT/PPTX/RTF/TXT).")
		return
	}

	optID, err := strconv.ParseInt(r.FormValue("option_id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "Please choose a print option.")
		return
	}
	opt, err := a.Store.GetOption(optID)
	if err != nil || !opt.Enabled {
		writeErr(w, 400, "Selected print option is not available.")
		return
	}

	copies, _ := strconv.Atoi(r.FormValue("copies"))
	if copies < 1 {
		copies = 1
	}
	if copies > 500 {
		writeErr(w, 400, "Maximum 500 copies per upload.")
		return
	}
	duplexReq := r.FormValue("duplex") == "true" || r.FormValue("duplex") == "1" || r.FormValue("duplex") == "on"
	pageRange := strings.TrimSpace(r.FormValue("page_range"))

	// Save directly into <upload_dir>/<YYYY-MM-DD>/
	dateFolder := time.Now().Format("2006-01-02")
	destDir := filepath.Join(st.UploadDir, dateFolder)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		writeErr(w, 500, "Could not create upload folder on PC.")
		return
	}
	safeName := sanitizeFilename(header.Filename)
	storedName := fmt.Sprintf("%s_%s_%s", time.Now().Format("150405.000"), randomHexSuffix(3), safeName)
	storedPath := filepath.Join(destDir, storedName)

	dst, err := os.Create(storedPath)
	if err != nil {
		writeErr(w, 500, "Could not save file on PC.")
		return
	}
	written, copyErr := io.Copy(dst, file)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(storedPath)
		writeErr(w, 500, "Failed while writing uploaded file.")
		return
	}

	info := docinfo.Inspect(storedPath, header.Filename)
	printers, _ := a.effectivePrintersCached()
	_, supportsDuplex := printer.EffectiveCapabilities(opt, printers)

	quote, qErr := pricing.Calculate(pricing.QuoteInput{
		TotalPages:     info.PageCount,
		PageRange:      pageRange,
		Copies:         copies,
		Duplex:         duplexReq,
		SupportsDuplex: supportsDuplex,
		PriceSingle:    opt.PriceSingle,
		PriceDuplex:    opt.PriceDuplex,
		IsOfficeReview: info.NeedsReview && info.PageCount == 0,
	})
	if qErr != nil {
		_ = os.Remove(storedPath)
		writeErr(w, 400, qErr.Error())
		return
	}

	status := "queued"
	note := ""
	shouldAutoPrint := false
	if info.NeedsReview {
		status = "needs_review"
		note = info.ReasonEN
	} else if st.GlobalMode == "auto" && opt.AutoPrint && info.AutoPrintable {
		if reasons := autoApprovalReasons(st, info.Kind, copies, quote.TotalSheets, quote.TotalPrice); len(reasons) > 0 {
			status = "needs_review"
			note = "Held for approval: " + strings.Join(reasons, ", ")
		} else {
			status = "queued"
			note = "Auto-print queued"
			shouldAutoPrint = true
		}
	} else {
		status = "queued"
		note = "Waiting for operator approval"
	}

	job, err := a.Store.CreateJob(store.Job{
		OriginalName:          filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/")),
		StoredPath:            storedPath,
		FileKind:              string(info.Kind),
		FileSize:              written,
		TotalPages:            info.PageCount,
		PageRange:             pageRange,
		SelectedPageCount:     quote.SelectedPageCount,
		Copies:                copies,
		DuplexRequested:       duplexReq,
		DuplexApplied:         quote.DuplexApplied,
		OptionID:              opt.ID,
		OptionNameBN:          opt.NameBN,
		OptionNameEN:          opt.NameEN,
		PrinterName:           opt.PrinterName,
		ColorMode:             opt.ColorMode,
		PaperSize:             opt.PaperSize,
		FullDuplexSheets:      quote.FullDuplexSheets,
		RemainderSingleSheets: quote.RemainderSingleSheet,
		TotalSheets:           quote.TotalSheets,
		PriceSingle:           opt.PriceSingle,
		PriceDuplex:           opt.PriceDuplex,
		TotalPrice:            quote.TotalPrice,
		PricePending:          quote.PricePending,
		Status:                status,
		StatusNote:            note,
		Paid:                  false,
	})
	if err != nil {
		_ = os.Remove(storedPath)
		writeErr(w, 500, "Failed to record print job.")
		return
	}

	a.Worker.Broadcast(jobs.Event{Type: "job_created", Job: job})
	platform.Notify("New Print Job "+job.Code, fmt.Sprintf("%s — %s", job.OriginalName, opt.NameEN))

	if shouldAutoPrint {
		a.Worker.Enqueue(job.ID)
	}

	pub, _ := a.Store.GetJobByToken(job.Token)
	writeJSON(w, 201, map[string]any{
		"job":   pub,
		"quote": quote,
	})
}

func (a *App) handlePublicJobStatus(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if len(token) < 16 {
		writeErr(w, 400, "invalid token")
		return
	}
	pub, err := a.Store.GetJobByToken(token)
	if err != nil {
		writeErr(w, 404, "job not found")
		return
	}
	writeJSON(w, 200, pub)
}

func (a *App) handlePublicJobsBatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	if len(body.Tokens) > 30 {
		body.Tokens = body.Tokens[:30]
	}
	results := make([]store.PublicJobStatus, 0, len(body.Tokens))
	for _, tok := range body.Tokens {
		if pub, err := a.Store.GetJobByToken(tok); err == nil {
			results = append(results, pub)
		}
	}
	writeJSON(w, 200, map[string]any{"jobs": results})
}

// --- Admin handlers ---

func (a *App) handleAdminEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := a.Worker.Subscribe()
	defer a.Worker.Unsubscribe(ch)

	fmt.Fprintf(w, "data: %s\n\n", jobs.MarshalEvent(jobs.Event{Type: "ping"}))
	flusher.Flush()

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", jobs.MarshalEvent(ev))
			flusher.Flush()
		case <-heartbeat.C:
			fmt.Fprintf(w, "data: %s\n\n", jobs.MarshalEvent(jobs.Event{Type: "ping"}))
			flusher.Flush()
		}
	}
}

func (a *App) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.GetSettings()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	st.AutostartEnabled = platform.IsAutostartEnabled() || st.AutostartEnabled
	stats, _ := a.Store.GetStats()
	jobList, _ := a.Store.ListJobs("all", 200)
	opts, _ := a.Store.ListOptions(false)
	printers, _ := a.effectivePrinters()
	netStatus := a.networkStatus(st)

	writeJSON(w, 200, map[string]any{
		"settings":   st,
		"stats":      stats,
		"jobs":       nonNilSlice(jobList),
		"options":    nonNilSlice(opts),
		"printers":   nonNilSlice(printers),
		"network":    netStatus,
		"pdf_engine": printer.GetPDFEngineStatus(),
	})
}

func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func (a *App) handleAdminListJobs(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	list, err := a.Store.ListJobs(status, 200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"jobs": nonNilSlice(list)})
}

func parseID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

func (a *App) handleAdminPrintJob(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid job id")
		return
	}
	job, err := a.Store.GetJob(id)
	if err != nil {
		writeErr(w, 404, "job not found")
		return
	}
	if job.FileKind != "pdf" && job.FileKind != "image" {
		writeErr(w, 400, "Office documents must be opened in your installed Office app and printed manually.")
		return
	}
	_ = a.Store.UpdateJobStatus(id, "queued", "Approved by operator")
	a.Worker.Enqueue(id)
	updated, _ := a.Store.GetJob(id)
	a.Worker.Broadcast(jobs.Event{Type: "job_updated", Job: updated})
	writeJSON(w, 200, updated)
}

func (a *App) handleAdminMarkPrinted(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid job id")
		return
	}
	_ = a.Store.UpdateJobStatus(id, "printed", "Marked printed by operator")
	if st, sErr := a.Store.GetSettings(); sErr == nil && st.AutoMarkPaid {
		_ = a.Store.SetJobPaid(id, true)
	}
	updated, _ := a.Store.GetJob(id)
	a.Worker.Broadcast(jobs.Event{Type: "job_updated", Job: updated})
	writeJSON(w, 200, updated)
}

func (a *App) handleAdminCancelJob(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid job id")
		return
	}
	_ = a.Store.UpdateJobStatus(id, "cancelled", "Cancelled by operator")
	updated, _ := a.Store.GetJob(id)
	a.Worker.Broadcast(jobs.Event{Type: "job_updated", Job: updated})
	writeJSON(w, 200, updated)
}

func (a *App) handleAdminPaidJob(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid job id")
		return
	}
	var body struct {
		Paid bool `json:"paid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	if err := a.Store.SetJobPaid(id, body.Paid); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	updated, _ := a.Store.GetJob(id)
	a.Worker.Broadcast(jobs.Event{Type: "job_updated", Job: updated})
	writeJSON(w, 200, updated)
}

func (a *App) handleAdminReviewJob(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid job id")
		return
	}
	var body struct {
		Pages       int     `json:"pages"`
		TotalSheets int     `json:"total_sheets"`
		TotalPrice  float64 `json:"total_price"`
		Note        string  `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	if err := a.Store.UpdateJobManualReview(id, body.Pages, body.TotalSheets, body.TotalPrice, body.Note); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	updated, _ := a.Store.GetJob(id)
	a.Worker.Broadcast(jobs.Event{Type: "job_updated", Job: updated})
	writeJSON(w, 200, updated)
}

func (a *App) handleAdminOpenJob(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid job id")
		return
	}
	job, err := a.Store.GetJob(id)
	if err != nil {
		writeErr(w, 404, "job not found")
		return
	}
	if job.StoredPath == "" {
		writeErr(w, 404, "file was already deleted")
		return
	}
	if err := printer.OpenFile(job.StoredPath); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"status": "opened"})
}

func (a *App) handleAdminDeleteJob(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid job id")
		return
	}
	job, err := a.Store.GetJob(id)
	if err != nil {
		writeErr(w, 404, "job not found")
		return
	}
	if job.Status == "printing" {
		writeErr(w, 409, "Cannot delete a job while it is actively printing. Wait for it to finish or cancel it first.")
		return
	}
	path, err := a.Store.DeleteJob(id)
	if err != nil {
		writeErr(w, 404, "job not found")
		return
	}
	if path != "" {
		_ = os.Remove(path)
	}
	a.Worker.Broadcast(jobs.Event{Type: "job_updated"})
	writeJSON(w, 200, map[string]string{"status": "deleted"})
}

func (a *App) handleAdminListPrinters(w http.ResponseWriter, r *http.Request) {
	list, err := a.effectivePrinters()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"printers":   nonNilSlice(list),
		"pdf_engine": printer.GetPDFEngineStatus(),
	})
}

func (a *App) handleAdminDownloadPDFium(w http.ResponseWriter, r *http.Request) {
	dest, err := printer.DownloadPDFium(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	st := printer.GetPDFEngineStatus()
	a.Worker.Broadcast(jobs.Event{Type: "settings_updated"})
	writeJSON(w, 200, map[string]any{
		"ok":         true,
		"path":       dest,
		"pdf_engine": st,
	})
}

func (a *App) handleAdminSavePrinter(w http.ResponseWriter, r *http.Request) {
	var cfg store.PrinterConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	if cfg.PrinterName == "" {
		writeErr(w, 400, "printer_name required")
		return
	}
	if err := a.Store.SavePrinterConfig(cfg); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	list, _ := a.effectivePrinters()
	a.Worker.Broadcast(jobs.Event{Type: "settings_updated"})
	writeJSON(w, 200, map[string]any{"printers": nonNilSlice(list)})
}

func (a *App) handleAdminListOptions(w http.ResponseWriter, r *http.Request) {
	opts, err := a.Store.ListOptions(false)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"options": nonNilSlice(opts)})
}

func (a *App) handleAdminCreateOption(w http.ResponseWriter, r *http.Request) {
	var o store.PrintOption
	if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	if strings.TrimSpace(o.NameBN) == "" && strings.TrimSpace(o.NameEN) == "" {
		writeErr(w, 400, "Enter a Bangla or English option name.")
		return
	}
	if strings.TrimSpace(o.PrinterName) == "" {
		writeErr(w, 400, "Select a target printer.")
		return
	}
	id, err := a.Store.CreateOption(o)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	o.ID = id
	a.Worker.Broadcast(jobs.Event{Type: "settings_updated"})
	writeJSON(w, 201, o)
}

func (a *App) handleAdminUpdateOption(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid option id")
		return
	}
	var o store.PrintOption
	if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	o.ID = id
	if err := a.Store.UpdateOption(o); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	a.Worker.Broadcast(jobs.Event{Type: "settings_updated"})
	writeJSON(w, 200, o)
}

func (a *App) handleAdminDeleteOption(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, 400, "invalid option id")
		return
	}
	if err := a.Store.DeleteOption(id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	a.Worker.Broadcast(jobs.Event{Type: "settings_updated"})
	writeJSON(w, 200, map[string]string{"status": "deleted"})
}

func (a *App) handleAdminGetSettings(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.GetSettings()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	st.AutostartEnabled = platform.IsAutostartEnabled() || st.AutostartEnabled
	writeJSON(w, 200, st)
}

func (a *App) handleAdminSaveSettings(w http.ResponseWriter, r *http.Request) {
	var st store.Settings
	if err := json.NewDecoder(r.Body).Decode(&st); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	if err := platform.SetAutostart(st.AutostartEnabled); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if err := a.Store.SaveSettings(st); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	a.Worker.Broadcast(jobs.Event{Type: "settings_updated"})
	writeJSON(w, 200, st)
}

func (a *App) handleAdminPickFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		InitialDir string `json:"initial_dir"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	picked, err := platform.PickFolder(strings.TrimSpace(body.InitialDir))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"path":      picked,
		"cancelled": picked == "",
	})
}

func (a *App) handleAdminPause(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paused bool `json:"paused"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	if err := a.Store.SetPaused(body.Paused); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	a.Worker.Broadcast(jobs.Event{Type: "settings_updated"})
	writeJSON(w, 200, map[string]bool{"uploads_paused": body.Paused})
}

func (a *App) handleAdminPrune(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.GetSettings()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if st.RetentionDays <= 0 {
		writeJSON(w, 200, map[string]any{"removed": 0, "message": "Auto-delete is off (0 days). Set retention days first."})
		return
	}
	n, err := a.Store.PruneOldFiles(st.RetentionDays)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"removed": n})
}

func (a *App) networkStatus(st store.Settings) network.Status {
	var tsSt network.TsnetStatus
	if a.Tsnet != nil {
		tsSt = a.Tsnet.Status()
	}
	return a.Tunnel.Status(st.PublicPort, st.NetworkMode, st.PublicURLOverride, tsSt)
}

func (a *App) handleAdminNetwork(w http.ResponseWriter, r *http.Request) {
	st, _ := a.Store.GetSettings()
	writeJSON(w, 200, a.networkStatus(st))
}

func (a *App) handleAdminTunnelStart(w http.ResponseWriter, r *http.Request) {
	st, _ := a.Store.GetSettings()
	if err := a.Tunnel.Start(st.PublicPort); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	st.NetworkMode = "tunnel"
	_ = a.Store.SaveSettings(st)
	writeJSON(w, 200, a.networkStatus(st))
}

func (a *App) handleAdminTunnelStop(w http.ResponseWriter, r *http.Request) {
	a.Tunnel.Stop()
	st, _ := a.Store.GetSettings()
	writeJSON(w, 200, a.networkStatus(st))
}

func (a *App) handleAdminTailscaleStart(w http.ResponseWriter, r *http.Request) {
	if a.Tsnet == nil || a.PublicHandler == nil {
		writeErr(w, 500, "embedded Tailscale Funnel is not initialized")
		return
	}
	var body struct {
		Hostname string `json:"hostname"`
		AuthKey  string `json:"auth_key"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := a.Tsnet.Start(body.Hostname, body.AuthKey, a.PublicHandler); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	st, _ := a.Store.GetSettings()
	st.NetworkMode = "tailscale"
	if strings.TrimSpace(body.Hostname) != "" {
		st.TailscaleHostname = strings.TrimSpace(body.Hostname)
	}
	_ = a.Store.SaveSettings(st)
	writeJSON(w, 200, a.networkStatus(st))
}

func (a *App) handleAdminTailscaleStop(w http.ResponseWriter, r *http.Request) {
	if a.Tsnet != nil {
		a.Tsnet.Stop()
	}
	st, _ := a.Store.GetSettings()
	if st.NetworkMode == "tailscale" {
		st.NetworkMode = "lan"
		_ = a.Store.SaveSettings(st)
	}
	writeJSON(w, 200, a.networkStatus(st))
}

func (a *App) handleAdminQR(w http.ResponseWriter, r *http.Request) {
	st, _ := a.Store.GetSettings()
	urlStr := r.URL.Query().Get("url")
	if urlStr == "" {
		ns := a.networkStatus(st)
		urlStr = ns.EffectivePublicURL
	}
	png, err := network.GenerateQRPNG(urlStr, 320)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(png)
}

func (a *App) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	stats, err := a.Store.GetStats()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, stats)
}

func (a *App) handleAdminUpdateCheck(w http.ResponseWriter, r *http.Request) {
	includePre := r.URL.Query().Get("prerelease") != "0" && r.URL.Query().Get("prerelease") != "false"
	res, err := updater.Check(r.Context(), includePre)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, res)
}

func (a *App) handleAdminUpdateApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IncludePrerelease bool `json:"include_prerelease"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	res, err := updater.DownloadAndApply(r.Context(), body.IncludePrerelease)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":             true,
		"restarting":     true,
		"latest_version": res.LatestVersion,
	})
	if a.OnRestart != nil {
		go func() {
			time.Sleep(400 * time.Millisecond)
			a.OnRestart()
		}()
	}
}

func autoApprovalReasons(st store.Settings, kind docinfo.Kind, copies, totalSheets int, totalPrice float64) []string {
	var reasons []string
	if st.AutoHoldImages && kind == docinfo.KindImage {
		reasons = append(reasons, "image requires approval")
	}
	if st.AutoMaxSheets > 0 && totalSheets > st.AutoMaxSheets {
		reasons = append(reasons, fmt.Sprintf("%d sheets > %d max", totalSheets, st.AutoMaxSheets))
	}
	if st.AutoMaxPrice > 0 && totalPrice > st.AutoMaxPrice {
		unit := st.PriceUnit
		if unit == "" {
			unit = "৳"
		}
		reasons = append(reasons, fmt.Sprintf("%s%.0f > %s%.0f max", unit, totalPrice, unit, st.AutoMaxPrice))
	}
	if st.AutoMaxCopies > 0 && copies > st.AutoMaxCopies {
		reasons = append(reasons, fmt.Sprintf("%d copies > %d max", copies, st.AutoMaxCopies))
	}
	return reasons
}

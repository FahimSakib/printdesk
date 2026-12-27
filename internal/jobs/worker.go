package jobs

import (
	"encoding/json"
	"log"
	"strings"
	"sync"
	"time"

	"printdesk/internal/printer"
	"printdesk/internal/store"
)

// Event is pushed over Server-Sent Events (SSE) to live Admin windows.
type Event struct {
	Type string `json:"type"` // "job_created" | "job_updated" | "settings_updated" | "ping"
	Job  any    `json:"job,omitempty"`
}

// Worker processes queued print jobs sequentially and broadcasts real-time updates to Admin tabs.
type Worker struct {
	st       *store.Store
	queue    chan int64
	stopCh   chan struct{}
	stopOnce sync.Once

	mu   sync.RWMutex
	subs map[chan Event]struct{}
}

// NewWorker creates a background Worker bound to the given SQLite store.
func NewWorker(st *store.Store) *Worker {
	return &Worker{
		st:     st,
		queue:  make(chan int64, 256),
		stopCh: make(chan struct{}),
		subs:   make(map[chan Event]struct{}),
	}
}

// Start launches the sequential print dispatch loop and daily retention pruner.
func (w *Worker) Start() {
	go w.runPrintLoop()
	go w.runRetentionLoop()
}

// Stop signals background loops to exit cleanly (safe to call multiple times).
func (w *Worker) Stop() {
	w.stopOnce.Do(func() { close(w.stopCh) })
}

// Enqueue schedules a job ID for immediate printing on its target printer.
func (w *Worker) Enqueue(jobID int64) {
	select {
	case w.queue <- jobID:
	default:
		go func() { w.queue <- jobID }()
	}
}

// Subscribe registers an SSE client channel.
func (w *Worker) Subscribe() chan Event {
	ch := make(chan Event, 32)
	w.mu.Lock()
	w.subs[ch] = struct{}{}
	w.mu.Unlock()
	return ch
}

// Unsubscribe removes and closes an SSE client channel.
func (w *Worker) Unsubscribe(ch chan Event) {
	w.mu.Lock()
	delete(w.subs, ch)
	w.mu.Unlock()
	close(ch)
}

// Broadcast notifies all connected Admin windows of a state change.
func (w *Worker) Broadcast(ev Event) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	for ch := range w.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// MarshalEvent serializes an Event as JSON for SSE output.
func MarshalEvent(ev Event) string {
	b, _ := json.Marshal(ev)
	return string(b)
}

func (w *Worker) runPrintLoop() {
	for {
		select {
		case <-w.stopCh:
			return
		case jobID := <-w.queue:
			w.processJob(jobID)
		}
	}
}

func (w *Worker) processJob(jobID int64) {
	job, err := w.st.GetJob(jobID)
	if err != nil {
		log.Printf("[worker] missing job %d: %v", jobID, err)
		return
	}
	if job.Status == "cancelled" || job.Status == "printed" {
		return
	}
	if job.FileKind != "pdf" && job.FileKind != "image" {
		_ = w.st.UpdateJobStatus(job.ID, "needs_review", "Office document requires manual open & print")
		updated, _ := w.st.GetJob(job.ID)
		w.Broadcast(Event{Type: "job_updated", Job: updated})
		return
	}

	_ = w.st.UpdateJobStatus(job.ID, "printing", "Sending to "+job.PrinterName)
	if updated, err := w.st.GetJob(job.ID); err == nil {
		w.Broadcast(Event{Type: "job_updated", Job: updated})
	}

	printerSupportsColor := false
	if detected, lErr := printer.ListInstalled(); lErr == nil {
		cfgs, _ := w.st.ListPrinterConfigs()
		merged := printer.MergeConfig(detected, cfgs)
		for _, p := range merged {
			if strings.EqualFold(p.Name, job.PrinterName) {
				printerSupportsColor = p.EffectiveColor
				break
			}
		}
	}

	engine, err := printer.Print(printer.Request{
		PrinterName:          job.PrinterName,
		FilePath:             job.StoredPath,
		FileKind:             job.FileKind,
		ColorMode:            job.ColorMode,
		PrinterSupportsColor: printerSupportsColor,
		Duplex:               job.DuplexApplied,
		Copies:               job.Copies,
		PageRange:            job.PageRange,
		PaperSize:            job.PaperSize,
		TotalPages:           job.TotalPages,
	})
	if err != nil {
		log.Printf("[worker] print failed for job %s: %v", job.Code, err)
		_ = w.st.UpdateJobStatus(job.ID, "failed", err.Error())
	} else {
		note := "Printed on " + job.PrinterName
		if engine != "" {
			note += " (" + engine + ")"
		}
		_ = w.st.UpdateJobStatus(job.ID, "printed", note)
		if st, sErr := w.st.GetSettings(); sErr == nil && st.AutoMarkPaid {
			_ = w.st.SetJobPaid(job.ID, true)
		}
	}
	if updated, err := w.st.GetJob(job.ID); err == nil {
		w.Broadcast(Event{Type: "job_updated", Job: updated})
	}
}

func (w *Worker) runRetentionLoop() {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			settings, err := w.st.GetSettings()
			if err != nil || settings.RetentionDays <= 0 {
				continue
			}
			if n, err := w.st.PruneOldFiles(settings.RetentionDays); err == nil && n > 0 {
				log.Printf("[retention] pruned %d old uploaded file(s)", n)
			}
		}
	}
}

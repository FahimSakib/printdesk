package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Settings holds all persistent application configuration.
type Settings struct {
	ShopNameBN        string `json:"shop_name_bn"`
	ShopNameEN        string `json:"shop_name_en"`
	PriceUnit         string `json:"price_unit"`
	GlobalMode        string `json:"global_mode"` // "approval" | "auto"
	UploadsPaused     bool   `json:"uploads_paused"`
	SoundEnabled      bool   `json:"sound_enabled"`
	UploadDir         string `json:"upload_dir"`
	MaxUploadMB       int    `json:"max_upload_mb"`
	RetentionDays     int    `json:"retention_days"`
	PublicPort        int    `json:"public_port"`
	AdminPort         int    `json:"admin_port"`
	NetworkMode       string `json:"network_mode"` // "lan" | "tunnel" | "tailscale" | "port_forward"
	PublicURLOverride string `json:"public_url_override"`
	TailscaleHostname string `json:"tailscale_hostname"`
	AutostartEnabled  bool    `json:"autostart_enabled"`
	DefaultLang       string  `json:"default_lang"` // "bn" | "en"
	AutoMaxSheets     int     `json:"auto_max_sheets"`
	AutoMaxPrice      float64 `json:"auto_max_price"`
	AutoMaxCopies     int     `json:"auto_max_copies"`
	AutoHoldImages    bool    `json:"auto_hold_images"`
	AutoMarkPaid      bool    `json:"auto_mark_paid"`
}

// PrinterConfig stores optional manual capability overrides for an installed printer.
type PrinterConfig struct {
	PrinterName     string `json:"printer_name"`
	OverrideEnabled bool   `json:"override_enabled"`
	SupportsColor   bool   `json:"supports_color"`
	SupportsDuplex  bool   `json:"supports_duplex"`
	PaperSize       string `json:"paper_size"`
	Notes           string `json:"notes"`
}

// PrintOption is an admin-defined customer choice mapped to a printer and pricing.
type PrintOption struct {
	ID            int64   `json:"id"`
	NameBN        string  `json:"name_bn"`
	NameEN        string  `json:"name_en"`
	DescriptionBN string  `json:"description_bn"`
	DescriptionEN string  `json:"description_en"`
	PrinterName   string  `json:"printer_name"`
	ColorMode     string  `json:"color_mode"` // "bw" | "color"
	PriceSingle   float64 `json:"price_single"`
	PriceDuplex   float64 `json:"price_duplex"`
	PaperSize     string  `json:"paper_size"`
	AllowDuplex   bool    `json:"allow_duplex"`
	AutoPrint     bool    `json:"auto_print"`
	SortOrder     int     `json:"sort_order"`
	Enabled       bool    `json:"enabled"`
}

// Job represents one uploaded print request.
type Job struct {
	ID                    int64   `json:"id"`
	Code                  string  `json:"code"`
	Token                 string  `json:"token"`
	OriginalName          string  `json:"original_name"`
	StoredPath            string  `json:"stored_path"`
	FileKind              string  `json:"file_kind"`
	FileSize              int64   `json:"file_size"`
	TotalPages            int     `json:"total_pages"`
	PageRange             string  `json:"page_range"`
	SelectedPageCount     int     `json:"selected_page_count"`
	Copies                int     `json:"copies"`
	DuplexRequested       bool    `json:"duplex_requested"`
	DuplexApplied         bool    `json:"duplex_applied"`
	OptionID              int64   `json:"option_id"`
	OptionNameBN          string  `json:"option_name_bn"`
	OptionNameEN          string  `json:"option_name_en"`
	PrinterName           string  `json:"printer_name"`
	ColorMode             string  `json:"color_mode"`
	PaperSize             string  `json:"paper_size"`
	FullDuplexSheets      int     `json:"full_duplex_sheets"`
	RemainderSingleSheets int     `json:"remainder_single_sheets"`
	TotalSheets           int     `json:"total_sheets"`
	PriceSingle           float64 `json:"price_single"`
	PriceDuplex           float64 `json:"price_duplex"`
	TotalPrice            float64 `json:"total_price"`
	PricePending          bool    `json:"price_pending"`
	Status                string  `json:"status"` // queued | needs_review | printing | printed | failed | cancelled
	StatusNote            string  `json:"status_note"`
	Paid                  bool    `json:"paid"`
	CreatedAt             string  `json:"created_at"`
	UpdatedAt             string  `json:"updated_at"`
	PrintedAt             string  `json:"printed_at"`
}

// PublicJobStatus is the safe subset exposed to customers polling their own job token.
type PublicJobStatus struct {
	Code                  string  `json:"code"`
	Token                 string  `json:"token"`
	OriginalName          string  `json:"original_name"`
	FileKind              string  `json:"file_kind"`
	OptionNameBN          string  `json:"option_name_bn"`
	OptionNameEN          string  `json:"option_name_en"`
	Copies                int     `json:"copies"`
	PageRange             string  `json:"page_range"`
	SelectedPageCount     int     `json:"selected_page_count"`
	DuplexApplied         bool    `json:"duplex_applied"`
	FullDuplexSheets      int     `json:"full_duplex_sheets"`
	RemainderSingleSheets int     `json:"remainder_single_sheets"`
	TotalSheets           int     `json:"total_sheets"`
	TotalPrice            float64 `json:"total_price"`
	PricePending          bool    `json:"price_pending"`
	Status                string  `json:"status"`
	StatusNote            string  `json:"status_note"`
	Paid                  bool    `json:"paid"`
	CreatedAt             string  `json:"created_at"`
}

// BucketStats holds job & page totals for a time window.
type BucketStats struct {
	Jobs         int     `json:"jobs"`
	PrintedJobs  int     `json:"printed_jobs"`
	Pages        int     `json:"pages"`
	Sheets       int     `json:"sheets"`
	PaidTotal    float64 `json:"paid_total"`
	UnpaidTotal  float64 `json:"unpaid_total"`
	PendingCount int     `json:"pending_count"`
}

// Stats groups Today, Week, and All-Time totals plus open queue counts.
type Stats struct {
	Today      BucketStats `json:"today"`
	Week       BucketStats `json:"week"`
	AllTime    BucketStats `json:"all_time"`
	QueuedNow  int         `json:"queued_now"`
	ReviewNow  int         `json:"review_now"`
	FailedNow  int         `json:"failed_now"`
	PrintingNow int        `json:"printing_now"`
}

// Store wraps a pure-Go SQLite database handle.
type Store struct {
	db      *sql.DB
	baseDir string
}

// Open opens (or creates) the SQLite database in WAL mode and runs schema migrations.
func Open(dbPath string, defaultUploadDir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(defaultUploadDir, 0o755); err != nil {
		return nil, err
	}

	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	s := &Store{db: db, baseDir: filepath.Dir(dbPath)}
	if err := s.migrate(defaultUploadDir); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database handle cleanly.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(defaultUploadDir string) error {
	schema := `
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS printer_configs (
	printer_name TEXT PRIMARY KEY,
	override_enabled INTEGER NOT NULL DEFAULT 0,
	supports_color INTEGER NOT NULL DEFAULT 0,
	supports_duplex INTEGER NOT NULL DEFAULT 0,
	paper_size TEXT NOT NULL DEFAULT 'A4',
	notes TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS print_options (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name_bn TEXT NOT NULL,
	name_en TEXT NOT NULL,
	description_bn TEXT NOT NULL DEFAULT '',
	description_en TEXT NOT NULL DEFAULT '',
	printer_name TEXT NOT NULL,
	color_mode TEXT NOT NULL DEFAULT 'bw',
	price_single REAL NOT NULL DEFAULT 2,
	price_duplex REAL NOT NULL DEFAULT 3,
	paper_size TEXT NOT NULL DEFAULT 'A4',
	allow_duplex INTEGER NOT NULL DEFAULT 0,
	auto_print INTEGER NOT NULL DEFAULT 1,
	sort_order INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS jobs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	code TEXT UNIQUE NOT NULL,
	token TEXT UNIQUE NOT NULL,
	original_name TEXT NOT NULL,
	stored_path TEXT NOT NULL,
	file_kind TEXT NOT NULL,
	file_size INTEGER NOT NULL DEFAULT 0,
	total_pages INTEGER NOT NULL DEFAULT 0,
	page_range TEXT NOT NULL DEFAULT '',
	selected_page_count INTEGER NOT NULL DEFAULT 0,
	copies INTEGER NOT NULL DEFAULT 1,
	duplex_requested INTEGER NOT NULL DEFAULT 0,
	duplex_applied INTEGER NOT NULL DEFAULT 0,
	option_id INTEGER NOT NULL,
	option_name_bn TEXT NOT NULL,
	option_name_en TEXT NOT NULL,
	printer_name TEXT NOT NULL,
	color_mode TEXT NOT NULL,
	paper_size TEXT NOT NULL DEFAULT 'A4',
	full_duplex_sheets INTEGER NOT NULL DEFAULT 0,
	remainder_single_sheets INTEGER NOT NULL DEFAULT 0,
	total_sheets INTEGER NOT NULL DEFAULT 0,
	price_single REAL NOT NULL DEFAULT 0,
	price_duplex REAL NOT NULL DEFAULT 0,
	total_price REAL NOT NULL DEFAULT 0,
	price_pending INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL,
	status_note TEXT NOT NULL DEFAULT '',
	paid INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	printed_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_jobs_created_at ON jobs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}

	defaults := map[string]string{
		"shop_name_bn":        "প্রিন্ট ডেস্ক",
		"shop_name_en":        "PrintDesk",
		"price_unit":          "৳",
		"global_mode":         "approval",
		"uploads_paused":      "0",
		"sound_enabled":       "1",
		"upload_dir":          defaultUploadDir,
		"max_upload_mb":       "50",
		"retention_days":      "0",
		"public_port":         "8080",
		"admin_port":          "8081",
		"network_mode":        "lan",
		"public_url_override": "",
		"tailscale_hostname":  "printdesk",
		"autostart_enabled":   "0",
		"default_lang":        "bn",
		"auto_max_sheets":     "20",
		"auto_max_price":      "100",
		"auto_max_copies":     "5",
		"auto_hold_images":    "1",
		"auto_mark_paid":      "1",
	}
	for k, v := range defaults {
		if _, err := s.db.Exec(`INSERT OR IGNORE INTO settings(key, value) VALUES(?, ?)`, k, v); err != nil {
			return err
		}
	}

	// Seed default print options once if empty (shop owner edits printer mapping to match their PC).
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM print_options`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		seeds := []PrintOption{
			{
				NameBN:        "সাদাকালো (সাধারণ)",
				NameEN:        "B&W (Standard)",
				DescriptionBN: "A4 সাদাকালো ফটোকপি বা প্রিন্ট — উভয় পৃষ্ঠা সাপোর্ট করে",
				DescriptionEN: "A4 grayscale copy or print — supports auto duplex",
				PrinterName:   "TOSHIBA e-STUDIO2323AM",
				ColorMode:     "bw",
				PriceSingle:   2,
				PriceDuplex:   3,
				PaperSize:     "A4",
				AllowDuplex:   true,
				AutoPrint:     true,
				SortOrder:     1,
				Enabled:       true,
			},
			{
				NameBN:        "সাদাকালো (ভারী / স্পষ্ট)",
				NameEN:        "B&W (Heavy / Sharp)",
				DescriptionBN: "A4 ঘন কালি বা ডকুমেন্ট প্রিন্ট",
				DescriptionEN: "A4 dense ink or sharp document print",
				PrinterName:   "TOSHIBA e-STUDIO2323AM",
				ColorMode:     "bw",
				PriceSingle:   5,
				PriceDuplex:   8,
				PaperSize:     "A4",
				AllowDuplex:   true,
				AutoPrint:     false,
				SortOrder:     2,
				Enabled:       true,
			},
			{
				NameBN:        "রঙিন প্রিন্ট",
				NameEN:        "Color Print",
				DescriptionBN: "A4 রঙিন ইঙ্কজেট — শুধু এক-পৃষ্ঠা (অটো ডুপ্লেক্স নেই)",
				DescriptionEN: "A4 color inkjet — single-sided only (no auto duplex)",
				PrinterName:   "EPSON L3110 Series",
				ColorMode:     "color",
				PriceSingle:   10,
				PriceDuplex:   0,
				PaperSize:     "A4",
				AllowDuplex:   false,
				AutoPrint:     false,
				SortOrder:     3,
				Enabled:       true,
			},
		}
		for _, opt := range seeds {
			if _, err := s.CreateOption(opt); err != nil {
				return err
			}
		}
	}

	return nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func intToBool(i int) bool {
	return i != 0
}

func nowISO() string {
	return time.Now().Format(time.RFC3339)
}

func randomToken(bytesLen int) (string, error) {
	b := make([]byte, bytesLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GetSettings loads the full settings object.
func (s *Store) GetSettings() (Settings, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return Settings{}, err
	}
	defer rows.Close()
	m := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return Settings{}, err
		}
		m[k] = v
	}

	parseInt := func(k string, fallback int) int {
		if raw, ok := m[k]; ok && raw != "" {
			if n, err := strconv.Atoi(raw); err == nil {
				return n
			}
		}
		return fallback
	}
	parseFloat := func(k string, fallback float64) float64 {
		if raw, ok := m[k]; ok && raw != "" {
			if f, err := strconv.ParseFloat(raw, 64); err == nil {
				return f
			}
		}
		return fallback
	}

	return Settings{
		ShopNameBN:        m["shop_name_bn"],
		ShopNameEN:        m["shop_name_en"],
		PriceUnit:         m["price_unit"],
		GlobalMode:        m["global_mode"],
		UploadsPaused:     m["uploads_paused"] == "1",
		SoundEnabled:      m["sound_enabled"] != "0",
		UploadDir:         m["upload_dir"],
		MaxUploadMB:       parseInt("max_upload_mb", 50),
		RetentionDays:     parseInt("retention_days", 0),
		PublicPort:        parseInt("public_port", 8080),
		AdminPort:         parseInt("admin_port", 8081),
		NetworkMode:       m["network_mode"],
		PublicURLOverride: m["public_url_override"],
		TailscaleHostname: m["tailscale_hostname"],
		AutostartEnabled:  m["autostart_enabled"] == "1",
		DefaultLang:       m["default_lang"],
		AutoMaxSheets:     parseInt("auto_max_sheets", 20),
		AutoMaxPrice:      parseFloat("auto_max_price", 100),
		AutoMaxCopies:     parseInt("auto_max_copies", 5),
		AutoHoldImages:    m["auto_hold_images"] != "0",
		AutoMarkPaid:      m["auto_mark_paid"] != "0",
	}, nil
}

// SaveSettings persists all settings atomically.
func (s *Store) SaveSettings(st Settings) error {
	if st.GlobalMode != "auto" {
		st.GlobalMode = "approval"
	}
	if st.NetworkMode != "tunnel" && st.NetworkMode != "tailscale" && st.NetworkMode != "port_forward" {
		st.NetworkMode = "lan"
	}
	if st.DefaultLang != "en" {
		st.DefaultLang = "bn"
	}
	if st.MaxUploadMB < 1 {
		st.MaxUploadMB = 1
	}
	if st.MaxUploadMB > 500 {
		st.MaxUploadMB = 500
	}
	if st.RetentionDays < 0 {
		st.RetentionDays = 0
	}
	if st.AutoMaxSheets < 0 {
		st.AutoMaxSheets = 0
	}
	if st.AutoMaxPrice < 0 {
		st.AutoMaxPrice = 0
	}
	if st.AutoMaxCopies < 0 {
		st.AutoMaxCopies = 0
	}
	if st.PriceUnit == "" {
		st.PriceUnit = "৳"
	}
	if st.UploadDir != "" {
		if err := os.MkdirAll(st.UploadDir, 0o755); err != nil {
			return fmt.Errorf("create upload dir: %w", err)
		}
	}

	pairs := map[string]string{
		"shop_name_bn":        st.ShopNameBN,
		"shop_name_en":        st.ShopNameEN,
		"price_unit":          st.PriceUnit,
		"global_mode":         st.GlobalMode,
		"uploads_paused":      strconv.Itoa(boolToInt(st.UploadsPaused)),
		"sound_enabled":       strconv.Itoa(boolToInt(st.SoundEnabled)),
		"upload_dir":          st.UploadDir,
		"max_upload_mb":       strconv.Itoa(st.MaxUploadMB),
		"retention_days":      strconv.Itoa(st.RetentionDays),
		"public_port":         strconv.Itoa(st.PublicPort),
		"admin_port":          strconv.Itoa(st.AdminPort),
		"network_mode":        st.NetworkMode,
		"public_url_override": st.PublicURLOverride,
		"tailscale_hostname":  strings.TrimSpace(st.TailscaleHostname),
		"autostart_enabled":   strconv.Itoa(boolToInt(st.AutostartEnabled)),
		"default_lang":        st.DefaultLang,
		"auto_max_sheets":     strconv.Itoa(st.AutoMaxSheets),
		"auto_max_price":      strconv.FormatFloat(st.AutoMaxPrice, 'f', -1, 64),
		"auto_max_copies":     strconv.Itoa(st.AutoMaxCopies),
		"auto_hold_images":    strconv.Itoa(boolToInt(st.AutoHoldImages)),
		"auto_mark_paid":      strconv.Itoa(boolToInt(st.AutoMarkPaid)),
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for k, v := range pairs {
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetPaused flips only the one-click pause flag.
func (s *Store) SetPaused(paused bool) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES('uploads_paused', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, strconv.Itoa(boolToInt(paused)))
	return err
}

// ListPrinterConfigs returns all stored printer overrides keyed by printer name.
func (s *Store) ListPrinterConfigs() (map[string]PrinterConfig, error) {
	rows, err := s.db.Query(`SELECT printer_name, override_enabled, supports_color, supports_duplex, paper_size, notes FROM printer_configs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]PrinterConfig)
	for rows.Next() {
		var c PrinterConfig
		var ov, col, dup int
		if err := rows.Scan(&c.PrinterName, &ov, &col, &dup, &c.PaperSize, &c.Notes); err != nil {
			return nil, err
		}
		c.OverrideEnabled = intToBool(ov)
		c.SupportsColor = intToBool(col)
		c.SupportsDuplex = intToBool(dup)
		out[c.PrinterName] = c
	}
	return out, nil
}

// SavePrinterConfig inserts or updates manual capability overrides for a printer.
func (s *Store) SavePrinterConfig(c PrinterConfig) error {
	if c.PaperSize == "" {
		c.PaperSize = "A4"
	}
	_, err := s.db.Exec(`
INSERT INTO printer_configs(printer_name, override_enabled, supports_color, supports_duplex, paper_size, notes)
VALUES(?, ?, ?, ?, ?, ?)
ON CONFLICT(printer_name) DO UPDATE SET
	override_enabled=excluded.override_enabled,
	supports_color=excluded.supports_color,
	supports_duplex=excluded.supports_duplex,
	paper_size=excluded.paper_size,
	notes=excluded.notes`,
		c.PrinterName, boolToInt(c.OverrideEnabled), boolToInt(c.SupportsColor), boolToInt(c.SupportsDuplex), c.PaperSize, c.Notes)
	return err
}

// ListOptions returns all print options ordered by sort_order, id.
func (s *Store) ListOptions(onlyEnabled bool) ([]PrintOption, error) {
	q := `SELECT id, name_bn, name_en, description_bn, description_en, printer_name, color_mode, price_single, price_duplex, paper_size, allow_duplex, auto_print, sort_order, enabled FROM print_options`
	if onlyEnabled {
		q += ` WHERE enabled = 1`
	}
	q += ` ORDER BY sort_order ASC, id ASC`

	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []PrintOption
	for rows.Next() {
		var o PrintOption
		var ad, ap, en int
		if err := rows.Scan(&o.ID, &o.NameBN, &o.NameEN, &o.DescriptionBN, &o.DescriptionEN, &o.PrinterName, &o.ColorMode, &o.PriceSingle, &o.PriceDuplex, &o.PaperSize, &ad, &ap, &o.SortOrder, &en); err != nil {
			return nil, err
		}
		o.AllowDuplex = intToBool(ad)
		o.AutoPrint = intToBool(ap)
		o.Enabled = intToBool(en)
		list = append(list, o)
	}
	return list, nil
}

// GetOption fetches one print option by ID.
func (s *Store) GetOption(id int64) (PrintOption, error) {
	var o PrintOption
	var ad, ap, en int
	err := s.db.QueryRow(`SELECT id, name_bn, name_en, description_bn, description_en, printer_name, color_mode, price_single, price_duplex, paper_size, allow_duplex, auto_print, sort_order, enabled FROM print_options WHERE id = ?`, id).
		Scan(&o.ID, &o.NameBN, &o.NameEN, &o.DescriptionBN, &o.DescriptionEN, &o.PrinterName, &o.ColorMode, &o.PriceSingle, &o.PriceDuplex, &o.PaperSize, &ad, &ap, &o.SortOrder, &en)
	if err != nil {
		return PrintOption{}, err
	}
	o.AllowDuplex = intToBool(ad)
	o.AutoPrint = intToBool(ap)
	o.Enabled = intToBool(en)
	return o, nil
}

// CreateOption inserts a new print option.
func (s *Store) CreateOption(o PrintOption) (int64, error) {
	if o.ColorMode != "color" {
		o.ColorMode = "bw"
	}
	if o.PaperSize == "" {
		o.PaperSize = "A4"
	}
	if o.NameEN == "" {
		o.NameEN = o.NameBN
	}
	if o.NameBN == "" {
		o.NameBN = o.NameEN
	}
	res, err := s.db.Exec(`
INSERT INTO print_options(name_bn, name_en, description_bn, description_en, printer_name, color_mode, price_single, price_duplex, paper_size, allow_duplex, auto_print, sort_order, enabled)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		o.NameBN, o.NameEN, o.DescriptionBN, o.DescriptionEN, o.PrinterName, o.ColorMode, o.PriceSingle, o.PriceDuplex, o.PaperSize, boolToInt(o.AllowDuplex), boolToInt(o.AutoPrint), o.SortOrder, boolToInt(o.Enabled))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateOption edits an existing print option.
func (s *Store) UpdateOption(o PrintOption) error {
	if o.ColorMode != "color" {
		o.ColorMode = "bw"
	}
	if o.PaperSize == "" {
		o.PaperSize = "A4"
	}
	res, err := s.db.Exec(`
UPDATE print_options SET
	name_bn=?, name_en=?, description_bn=?, description_en=?,
	printer_name=?, color_mode=?, price_single=?, price_duplex=?,
	paper_size=?, allow_duplex=?, auto_print=?, sort_order=?, enabled=?
WHERE id=?`,
		o.NameBN, o.NameEN, o.DescriptionBN, o.DescriptionEN, o.PrinterName, o.ColorMode, o.PriceSingle, o.PriceDuplex, o.PaperSize, boolToInt(o.AllowDuplex), boolToInt(o.AutoPrint), o.SortOrder, boolToInt(o.Enabled), o.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteOption deletes a print option.
func (s *Store) DeleteOption(id int64) error {
	_, err := s.db.Exec(`DELETE FROM print_options WHERE id = ?`, id)
	return err
}

// CreateJob inserts a new print job with a unique short pickup code and secret polling token.
func (s *Store) CreateJob(j Job) (Job, error) {
	tok, err := randomToken(16)
	if err != nil {
		return Job{}, err
	}
	now := nowISO()
	j.Token = tok
	j.CreatedAt = now
	j.UpdatedAt = now

	tx, err := s.db.Begin()
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback()

	var nextNum int
	// Use sqlite_sequence when present so deleting the latest job never reuses a pickup code.
	if err := tx.QueryRow(`SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name='jobs'), 0) + 101`).Scan(&nextNum); err != nil {
		_ = tx.QueryRow(`SELECT COALESCE(MAX(id), 0) + 101 FROM jobs`).Scan(&nextNum)
	}
	j.Code = fmt.Sprintf("#%d", nextNum)

	res, err := tx.Exec(`
INSERT INTO jobs(
	code, token, original_name, stored_path, file_kind, file_size,
	total_pages, page_range, selected_page_count, copies,
	duplex_requested, duplex_applied, option_id, option_name_bn, option_name_en,
	printer_name, color_mode, paper_size, full_duplex_sheets, remainder_single_sheets,
	total_sheets, price_single, price_duplex, total_price, price_pending,
	status, status_note, paid, created_at, updated_at, printed_at
) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '')`,
		j.Code, j.Token, j.OriginalName, j.StoredPath, j.FileKind, j.FileSize,
		j.TotalPages, j.PageRange, j.SelectedPageCount, j.Copies,
		boolToInt(j.DuplexRequested), boolToInt(j.DuplexApplied), j.OptionID, j.OptionNameBN, j.OptionNameEN,
		j.PrinterName, j.ColorMode, j.PaperSize, j.FullDuplexSheets, j.RemainderSingleSheets,
		j.TotalSheets, j.PriceSingle, j.PriceDuplex, j.TotalPrice, boolToInt(j.PricePending),
		j.Status, j.StatusNote, boolToInt(j.Paid), j.CreatedAt, j.UpdatedAt)
	if err != nil {
		return Job{}, err
	}
	j.ID, err = res.LastInsertId()
	if err != nil {
		return Job{}, err
	}
	if err := tx.Commit(); err != nil {
		return Job{}, err
	}
	return j, nil
}

func scanJob(sc interface{ Scan(...any) error }) (Job, error) {
	var j Job
	var dr, da, pp, paid int
	err := sc.Scan(
		&j.ID, &j.Code, &j.Token, &j.OriginalName, &j.StoredPath, &j.FileKind, &j.FileSize,
		&j.TotalPages, &j.PageRange, &j.SelectedPageCount, &j.Copies,
		&dr, &da, &j.OptionID, &j.OptionNameBN, &j.OptionNameEN,
		&j.PrinterName, &j.ColorMode, &j.PaperSize, &j.FullDuplexSheets, &j.RemainderSingleSheets,
		&j.TotalSheets, &j.PriceSingle, &j.PriceDuplex, &j.TotalPrice, &pp,
		&j.Status, &j.StatusNote, &paid, &j.CreatedAt, &j.UpdatedAt, &j.PrintedAt,
	)
	if err != nil {
		return Job{}, err
	}
	j.DuplexRequested = intToBool(dr)
	j.DuplexApplied = intToBool(da)
	j.PricePending = intToBool(pp)
	j.Paid = intToBool(paid)
	return j, nil
}

const jobCols = `id, code, token, original_name, stored_path, file_kind, file_size, total_pages, page_range, selected_page_count, copies, duplex_requested, duplex_applied, option_id, option_name_bn, option_name_en, printer_name, color_mode, paper_size, full_duplex_sheets, remainder_single_sheets, total_sheets, price_single, price_duplex, total_price, price_pending, status, status_note, paid, created_at, updated_at, printed_at`

// ListJobs returns recent jobs, optionally filtered by status.
func (s *Store) ListJobs(status string, limit int) ([]Job, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var rows *sql.Rows
	var err error
	if status == "" || status == "all" {
		rows, err = s.db.Query(`SELECT `+jobCols+` FROM jobs ORDER BY id DESC LIMIT ?`, limit)
	} else {
		rows, err = s.db.Query(`SELECT `+jobCols+` FROM jobs WHERE status = ? ORDER BY id DESC LIMIT ?`, status, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, j)
	}
	return list, nil
}

// GetJob fetches one job by ID.
func (s *Store) GetJob(id int64) (Job, error) {
	return scanJob(s.db.QueryRow(`SELECT `+jobCols+` FROM jobs WHERE id = ?`, id))
}

// GetJobByToken fetches the safe public view of one job by secret token.
func (s *Store) GetJobByToken(token string) (PublicJobStatus, error) {
	j, err := scanJob(s.db.QueryRow(`SELECT `+jobCols+` FROM jobs WHERE token = ?`, token))
	if err != nil {
		return PublicJobStatus{}, err
	}
	return PublicJobStatus{
		Code:                  j.Code,
		Token:                 j.Token,
		OriginalName:          j.OriginalName,
		FileKind:              j.FileKind,
		OptionNameBN:          j.OptionNameBN,
		OptionNameEN:          j.OptionNameEN,
		Copies:                j.Copies,
		PageRange:             j.PageRange,
		SelectedPageCount:     j.SelectedPageCount,
		DuplexApplied:         j.DuplexApplied,
		FullDuplexSheets:      j.FullDuplexSheets,
		RemainderSingleSheets: j.RemainderSingleSheets,
		TotalSheets:           j.TotalSheets,
		TotalPrice:            j.TotalPrice,
		PricePending:          j.PricePending,
		Status:                j.Status,
		StatusNote:            j.StatusNote,
		Paid:                  j.Paid,
		CreatedAt:             j.CreatedAt,
	}, nil
}

// UpdateJobStatus transitions a job's status and optional note.
func (s *Store) UpdateJobStatus(id int64, status string, note string) error {
	now := nowISO()
	printedAt := ""
	if status == "printed" {
		printedAt = now
	}
	if printedAt != "" {
		_, err := s.db.Exec(`UPDATE jobs SET status=?, status_note=?, updated_at=?, printed_at=? WHERE id=?`, status, note, now, printedAt, id)
		return err
	}
	_, err := s.db.Exec(`UPDATE jobs SET status=?, status_note=?, updated_at=? WHERE id=?`, status, note, now, id)
	return err
}

// SetJobPaid updates the paid toggle on a job.
func (s *Store) SetJobPaid(id int64, paid bool) error {
	_, err := s.db.Exec(`UPDATE jobs SET paid=?, updated_at=? WHERE id=?`, boolToInt(paid), nowISO(), id)
	return err
}

// UpdateJobManualReview lets the shop owner set page count, sheets, and price on Office/reviewed jobs.
// If the job was awaiting review, it moves to queued so the review badge clears cleanly.
func (s *Store) UpdateJobManualReview(id int64, pages int, totalSheets int, totalPrice float64, note string) error {
	if pages < 0 || totalSheets < 0 || totalPrice < 0 {
		return errors.New("values must be non-negative")
	}
	_, err := s.db.Exec(`UPDATE jobs SET selected_page_count=?, total_sheets=?, total_price=?, price_pending=0, status=CASE WHEN status='needs_review' THEN 'queued' ELSE status END, status_note=?, updated_at=? WHERE id=?`,
		pages, totalSheets, totalPrice, note, nowISO(), id)
	return err
}

// DeleteJob removes a job row (caller decides whether to remove file on disk).
func (s *Store) DeleteJob(id int64) (string, error) {
	var path string
	if err := s.db.QueryRow(`SELECT stored_path FROM jobs WHERE id = ?`, id).Scan(&path); err != nil {
		return "", err
	}
	_, err := s.db.Exec(`DELETE FROM jobs WHERE id = ?`, id)
	return path, err
}

// PruneOldFiles removes stored files older than retentionDays (preserving SQLite stats rows).
func (s *Store) PruneOldFiles(retentionDays int) (int, error) {
	if retentionDays <= 0 {
		return 0, nil
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays).Format(time.RFC3339)
	rows, err := s.db.Query(`SELECT id, stored_path FROM jobs WHERE created_at < ? AND stored_path != '' AND status IN ('printed','cancelled','failed')`, cutoff)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type item struct {
		id   int64
		path string
	}
	var targets []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.path); err != nil {
			return 0, err
		}
		targets = append(targets, it)
	}
	removed := 0
	touchedDirs := make(map[string]struct{})
	for _, it := range targets {
		if err := os.Remove(it.path); err == nil || os.IsNotExist(err) {
			_, _ = s.db.Exec(`UPDATE jobs SET stored_path='' WHERE id=?`, it.id)
			removed++
			touchedDirs[filepath.Dir(it.path)] = struct{}{}
		}
	}
	for dir := range touchedDirs {
		// os.Remove only succeeds when the directory is completely empty.
		_ = os.Remove(dir)
	}
	return removed, nil
}

// GetStats aggregates today, last 7 days, and all-time job/page totals.
func (s *Store) GetStats() (Stats, error) {
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Format(time.RFC3339)
	weekStart := time.Date(now.Year(), now.Month(), now.Day()-6, 0, 0, 0, 0, now.Location()).Format(time.RFC3339)

	var st Stats
	var err error
	st.Today, err = s.queryBucket(todayStart)
	if err != nil {
		return Stats{}, err
	}
	st.Week, err = s.queryBucket(weekStart)
	if err != nil {
		return Stats{}, err
	}
	st.AllTime, err = s.queryBucket("")
	if err != nil {
		return Stats{}, err
	}

	_ = s.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE status='queued'`).Scan(&st.QueuedNow)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE status='needs_review'`).Scan(&st.ReviewNow)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE status='failed'`).Scan(&st.FailedNow)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE status='printing'`).Scan(&st.PrintingNow)
	return st, nil
}

func (s *Store) queryBucket(sinceISO string) (BucketStats, error) {
	where := `WHERE status != 'cancelled'`
	var args []any
	if sinceISO != "" {
		where += ` AND created_at >= ?`
		args = append(args, sinceISO)
	}
	q := `
SELECT
	COUNT(*),
	COALESCE(SUM(CASE WHEN status='printed' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status='printed' THEN selected_page_count * copies ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status='printed' THEN total_sheets ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN paid=1 AND price_pending=0 THEN total_price ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN paid=0 AND price_pending=0 THEN total_price ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN price_pending=1 THEN 1 ELSE 0 END), 0)
FROM jobs ` + where

	var b BucketStats
	err := s.db.QueryRow(q, args...).Scan(&b.Jobs, &b.PrintedJobs, &b.Pages, &b.Sheets, &b.PaidTotal, &b.UnpaidTotal, &b.PendingCount)
	return b, err
}

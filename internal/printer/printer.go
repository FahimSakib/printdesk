package printer

import "printdesk/internal/store"

// Info represents an installed OS printer plus effective capabilities after applying admin overrides.
type Info struct {
	Name             string `json:"name"`
	Port             string `json:"port"`
	Driver           string `json:"driver"`
	Status           string `json:"status"`
	IsDefault        bool   `json:"is_default"`
	IsVirtualPreview bool   `json:"is_virtual_preview"`
	DetectedColor    bool   `json:"detected_color"`
	DetectedDuplex   bool   `json:"detected_duplex"`
	OverrideEnabled  bool   `json:"override_enabled"`
	EffectiveColor   bool   `json:"effective_color"`
	EffectiveDuplex  bool   `json:"effective_duplex"`
	PaperSize        string `json:"paper_size"`
	Notes            string `json:"notes"`
}

// Request describes a single print job dispatched to an installed printer.
type Request struct {
	PrinterName          string
	FilePath             string
	FileKind             string // "pdf" | "image"
	ColorMode            string // "bw" | "color"
	PrinterSupportsColor bool   // true when the target printer is color-capable
	Duplex               bool
	Copies               int
	PageRange            string // "" means all pages, or "1-3, 5"
	PaperSize            string
	TotalPages           int
}

// MergeConfig applies stored admin capability overrides onto detected OS printer metadata.
func MergeConfig(detected []Info, configs map[string]store.PrinterConfig) []Info {
	out := make([]Info, 0, len(detected))
	for _, p := range detected {
		p.EffectiveColor = p.DetectedColor
		p.EffectiveDuplex = p.DetectedDuplex
		p.PaperSize = "A4"
		if cfg, ok := configs[p.Name]; ok {
			p.OverrideEnabled = cfg.OverrideEnabled
			p.Notes = cfg.Notes
			if cfg.PaperSize != "" {
				p.PaperSize = cfg.PaperSize
			}
			if cfg.OverrideEnabled {
				p.EffectiveColor = cfg.SupportsColor
				p.EffectiveDuplex = cfg.SupportsDuplex
			}
		}
		out = append(out, p)
	}
	return out
}

// EffectiveCapabilities resolves whether a specific print option supports duplex/color on its target printer.
func EffectiveCapabilities(opt store.PrintOption, printers []Info) (supportsColor bool, supportsDuplex bool) {
	found := false
	for _, p := range printers {
		if p.Name == opt.PrinterName {
			supportsColor = p.EffectiveColor
			supportsDuplex = p.EffectiveDuplex && opt.AllowDuplex
			found = true
			break
		}
	}
	if !found {
		supportsColor = opt.ColorMode == "color"
		supportsDuplex = opt.AllowDuplex
	}
	return supportsColor, supportsDuplex
}

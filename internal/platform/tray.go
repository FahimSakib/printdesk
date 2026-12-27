package platform

// TrayConfig supplies callbacks for the native system tray icon (Windows).
type TrayConfig struct {
	Tooltip       string
	OnOpenAdmin   func()
	IsPaused      func() bool
	OnTogglePause func()
	GetPublicURL  func() string
	OnExit        func()
}

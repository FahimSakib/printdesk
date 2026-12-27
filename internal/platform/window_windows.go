//go:build windows

package platform

import (
	"os/exec"
	"syscall"
)

// OpenAdminWindow opens the Admin dashboard as a clean, full standalone desktop window using built-in Edge --app= mode.
// Falls back to Chrome --app= mode, then default browser.
func OpenAdminWindow(url string) {
	candidates := []struct {
		name string
		args []string
	}{
		{"msedge", []string{"--app=" + url, "--window-size=1260,820"}},
		{`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`, []string{"--app=" + url, "--window-size=1260,820"}},
		{`C:\Program Files\Microsoft\Edge\Application\msedge.exe`, []string{"--app=" + url, "--window-size=1260,820"}},
		{"chrome", []string{"--app=" + url, "--window-size=1260,820"}},
		{"rundll32", []string{"url.dll,FileProtocolHandler", url}},
	}
	for _, c := range candidates {
		cmd := exec.Command(c.name, c.args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Start(); err == nil {
			return
		}
	}
}

// Notify shows a lightweight Windows toast notification via PowerShell when running minimized.
func Notify(title, message string) {
	ps := `
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml('<toast><visual><binding template="ToastText02"><text id="1">' + [System.Security.SecurityElement]::Escape($args[0]) + '</text><text id="2">' + [System.Security.SecurityElement]::Escape($args[1]) + '</text></binding></visual></toast>')
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('PrintDesk').Show($toast)
`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps, title, message)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Start()
}

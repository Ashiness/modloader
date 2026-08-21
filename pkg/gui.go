package pkg

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

var appBinary []byte

func Gui() {
	var mw *walk.MainWindow
	var statusLabel *walk.Label
	var progressBar *walk.ProgressBar
	var installBtn *walk.PushButton

	targetDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "MyApp")
	targetExe := filepath.Join(targetDir, "myapp.exe")

	MainWindow{
		AssignTo: &mw,
		Title:    "Установка MyApp",
		MinSize:  Size{Width: 400, Height: 180},
		Layout:   VBox{},
		Children: []Widget{
			Label{
				AssignTo: &statusLabel,
				Text:     "Press INSTALL to proceed.",
			},
			ProgressBar{
				AssignTo: &progressBar,
				MinValue: 0,
				MaxValue: 100,
			},
			PushButton{
				AssignTo: &installBtn,
				Text:     "Install",
				OnClicked: func() {
					installBtn.SetEnabled(false)
					go install(mw, statusLabel, progressBar, installBtn, targetDir, targetExe)
				},
			},
		},
	}.Run()
}

func install(
	mw *walk.MainWindow,
	status *walk.Label,
	progress *walk.ProgressBar,
	btn *walk.PushButton,
	targetDir, targetExe string,
) {
	updateUI(mw, status, progress, "Creating directody...", 10)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		showError(mw, status, btn, fmt.Sprintf("Error: %v", err))
		return
	}
	time.Sleep(300 * time.Millisecond)

	updateUI(mw, status, progress, "Copying...", 40)
	if err := os.WriteFile(targetExe, appBinary, 0755); err != nil {
		showError(mw, status, btn, fmt.Sprintf("Copying error: %v", err))
		return
	}
	time.Sleep(300 * time.Millisecond)

	updateUI(mw, status, progress, "Creating icon...", 70)
	desktop := filepath.Join(os.Getenv("USERPROFILE"), "Desktop", "MyApp.lnk")
	if err := createShortcut(targetExe, desktop); err != nil {
		status.SetText("Warning: failed to create desktop shortcut")
	}
	time.Sleep(300 * time.Millisecond)

	updateUI(mw, status, progress, "Write in registry...", 90)
	if err := writeUninstallRegistry("MyApp", targetExe); err != nil {
		status.SetText("Warning: failed to write uninstall registry")
		return
	}

	updateUI(mw, status, progress, "Done!", 100)
	btn.SetEnabled(true)
}

func updateUI(
	mw *walk.MainWindow,
	status *walk.Label,
	progress *walk.ProgressBar,
	text string,
	value int,
) {
	mw.Synchronize(func() {
		status.SetText(text)
		progress.SetValue(value)
	})
}

func showError(mw *walk.MainWindow, status *walk.Label, btn *walk.PushButton, msg string) {
	mw.Synchronize(func() {
		status.SetText(msg)
		btn.SetEnabled(true)
	})
}

func createShortcut(target, shortcutPath string) error {
	ps := fmt.Sprintf(
		`$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut('%s'); $s.TergetPath = '%s'; $s.Save()`,
		shortcutPath, target)
	cmd := exec.Command("powershell", "-NoProfile", "-Command", ps)
	return cmd.Run()
}

func writeUninstallRegistry(appName, targetExe string) error {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall` + appName
	cmds := [][]string{
		{"reg", "add", key, "/v", "DisplayName", "/d", appName, "/f"},
		{"reg", "add", key, "/v", "DisplayIcon", "/d", targetExe, "/f"},
		{"reg", "add", key, "/v", "InstallLocation", "/d", filepath.Dir(targetExe), "/f"},
		{"reg", "add", key, "/v", "UninstallString", "/d", targetExe + " --uninstall", "/f"},
	}
	for _, c := range cmds {
		if err := exec.Command(c[0], c[1:]...).Run(); err != nil {
			return err
		}
	}
	return nil
}

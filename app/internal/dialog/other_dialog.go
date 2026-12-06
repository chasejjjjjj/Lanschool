//go:build !windows

package dialog

import (
	"os/exec"
	"runtime"
)

// AskConsent shows a Yes/No prompt via zenity (Linux) or osascript (macOS).
// Returns false when no dialog tool is available.
func AskConsent(viewer string) bool {
	text := viewer + " wants to view your screen. Allow?"
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("osascript", "-e",
			`display dialog "`+text+`" with title "Screen share request" buttons {"Deny","Allow"} default button "Deny"`)
		return cmd.Run() == nil
	default:
		if _, err := exec.LookPath("zenity"); err == nil {
			return exec.Command("zenity", "--question", "--text="+text,
				"--title=Screen share request", "--default-cancel").Run() == nil
		}
		return false
	}
}

// StartIndicator shows a persistent notice. The returned func dismisses it.
func StartIndicator(viewer string) (stop func()) {
	stop = func() {}
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("osascript", "-e",
			`display dialog "Your screen is being viewed by: `+viewer+`" with title "SCREEN IS BEING SHARED" buttons {"Stop sharing"} default button 1 giving up after 3600`)
		go func() { _ = cmd.Run() }()
		return func() { _ = cmd.Process.Kill() }
	default:
		if _, err := exec.LookPath("zenity"); err == nil {
			cmd := exec.Command("zenity", "--warning", "--no-wrap",
				"--text=Your screen is being viewed by: "+viewer+"\n\nClick OK to stop sharing.",
				"--title=SCREEN IS BEING SHARED")
			go func() { _ = cmd.Run() }()
			return func() { _ = cmd.Process.Kill() }
		}
		return stop
	}
}

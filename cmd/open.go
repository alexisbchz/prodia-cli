package cmd

import (
	"os/exec"
	"runtime"
)

// openFile tries to open a file in the OS's default viewer. Best-effort —
// errors are swallowed because this is purely a nicety.
func openFile(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

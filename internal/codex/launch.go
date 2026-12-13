package codex

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

const desktopApp = "/Applications/ChatGPT.app"

// Desktop selects its transport at startup. Reopening its existing window
// silently ignores the launch environment.
func desktopCLI() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("the Desktop launcher requires macOS")
	}
	if os.Getenv("CODEX_APP_SERVER_FORCE_CLI") == "1" || os.Getenv("CODEX_CLI_PATH") != "" || os.Getenv("CODEX_APP_SERVER_WS_URL") != "" {
		return "", errors.New("Desktop transport override configured; use a clean shell")
	}
	if err := exec.Command("/usr/bin/pgrep", "-x", "ChatGPT").Run(); err == nil {
		return "", errors.New("quit ChatGPT before launching Desktop with the shared server")
	} else if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		return "", fmt.Errorf("cannot check whether ChatGPT is running: %w", err)
	}
	return exec.LookPath(filepath.Join(desktopApp, "Contents/Resources/codex-cli/bin/codex"))
}

func startServer(binary string) error {
	output, err := exec.Command(binary, "app-server", "daemon", "start").Output()
	if err != nil {
		return fmt.Errorf("start Codex App Server: %w", err)
	}
	var status struct{ CLIVersion, AppServerVersion, SocketPath string }
	if err = json.Unmarshal(output, &status); err != nil {
		return fmt.Errorf("read daemon status: %w", err)
	}
	if status.CLIVersion == "" || status.CLIVersion != status.AppServerVersion {
		return errors.New("Codex and the running App Server must have matching versions")
	}
	path, err := socketPath()
	if err != nil {
		return err
	}
	if path != status.SocketPath {
		return errors.New("unexpected Codex daemon socket")
	}
	return Check("")
}

// Launch uses Codex's own local daemon. It never stops or replaces a server.
func Launch(desktop bool) error {
	if os.Getenv("CACHE_KEEPER_CODEX_SOCKET") != "" {
		return errors.New("unset CACHE_KEEPER_CODEX_SOCKET for shared launch or connect to your custom socket directly")
	}
	var binary string
	var err error
	if desktop {
		binary, err = desktopCLI()
	} else {
		binary, err = exec.LookPath("codex")
	}
	if err != nil {
		return err
	}
	if err = startServer(binary); err != nil {
		return err
	}
	if !desktop {
		return syscall.Exec(binary, []string{binary, "--remote", "unix://"}, os.Environ())
	}
	args := []string{"--env", "CODEX_APP_SERVER_USE_LOCAL_DAEMON=1"}
	if home := os.Getenv("CODEX_HOME"); home != "" {
		args = append(args, "--env", "CODEX_HOME="+home)
	}
	return exec.Command("/usr/bin/open", append(args, desktopApp)...).Run()
}

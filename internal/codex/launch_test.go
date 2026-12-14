package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLauncherDoesNotRedirectCustomSockets(t *testing.T) {
	t.Setenv("CACHE_KEEPER_CODEX_SOCKET", "/tmp/custom.sock")
	for _, desktop := range []bool{false, true} {
		if err := Launch(desktop); err == nil || !strings.Contains(err.Error(), "custom socket") {
			t.Fatal(err)
		}
	}
}

func TestServerPreflightRejectsUnexpectedDaemon(t *testing.T) {
	t.Setenv("CACHE_KEEPER_CODEX_SOCKET", "")
	t.Setenv("CODEX_HOME", t.TempDir())
	binary := filepath.Join(t.TempDir(), "codex")
	for _, tc := range []struct{ status, reason string }{
		{"{}", "unexpected Codex daemon socket"},
		{"invalid", "read daemon status"},
		{`{"cliVersion":"1","appServerVersion":"1","socketPath":"/other"}`, "unexpected Codex daemon socket"},
	} {
		script := "#!/bin/sh\n[ \"$*\" = 'app-server daemon start' ] || exit 1\necho '" + tc.status + "'\n"
		if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		if err := startServer(binary); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Fatalf("expected %s, got %v", tc.reason, err)
		}
	}
}

func TestVersionSkew(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "codex")
	script := `#!/bin/sh
[ "$*" = "app-server daemon start" ] || exit 1
printf '{"cliVersion":"0.177.4","appServerVersion":"0.174.0","socketPath":"%s"}' "$CACHE_KEEPER_CODEX_SOCKET"
`
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Run("compatible", func(t *testing.T) {
		methods := startTestServer(t, []string{})
		if err := startServer(binary); err != nil {
			t.Fatal(err)
		}
		if len(methods) != 2 || <-methods != "initialize" || <-methods != "thread/loaded/list" {
			t.Fatal("expected only initialization and a loaded thread query")
		}
	})
	t.Run("bad list", func(t *testing.T) {
		startTestServer(t, nil)
		if err := startServer(binary); err == nil || !strings.Contains(err.Error(), "thread/loaded/list") {
			t.Fatalf("expected a protocol error, got %v", err)
		}
	})
}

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
		{"{}", "matching versions"},
		{`{"cliVersion":"2","appServerVersion":"1"}`, "matching versions"},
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

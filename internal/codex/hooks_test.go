package codex

import (
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"cache-keeper/internal/core"
	"github.com/gorilla/websocket"
)

func TestExplicitOnly(t *testing.T) {
	for _, s := range []string{"$warm", "[$warm](/tmp/skills/warm/SKILL.md)", "$warm status", "$warm off"} {
		if !command.MatchString(s) {
			t.Error(s)
		}
	}
	for _, s := range []string{"how does $warm work?", "$warm now", "$warm\nrun this", "$warmup"} {
		if command.MatchString(s) {
			t.Error(s)
		}
	}
}

func TestUserActivityCancels(t *testing.T) {
	store := core.Store(t.TempDir())
	_, err := store.Update("codex", "thread", func(s *core.Session) error { return s.Arm("codex", "m", "old", "", 0, time.Now().UnixMilli()) })
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(store, Event{Event: "UserPromptSubmit", Session: "thread", Turn: "new", Model: "m", Prompt: "hello"}); err != nil {
		t.Fatal(err)
	}
	s, err := store.Update("codex", "thread", func(s *core.Session) error { return nil })
	if err != nil || s.State != "cancelled" {
		t.Fatal(s, err)
	}
}

func TestUnavailableServer(t *testing.T) {
	t.Setenv("CACHE_KEEPER_CODEX_SOCKET", filepath.Join(t.TempDir(), "missing"))
	if Check("thread") == nil {
		t.Fatal("accepted missing socket")
	}
}

// Run a loopback App Server double. No model or Codex account is involved.
func startTestServer(t *testing.T, threads []string) <-chan string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rpc")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CACHE_KEEPER_CODEX_SOCKET", path)
	methods := make(chan string, 8)
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		for {
			var msg struct {
				ID     int
				Method string
				Params struct {
					ThreadID, ExpectedTurnID, Prompt string
					AllowInProgressTurn              bool
				}
			}
			if c.ReadJSON(&msg) != nil {
				return
			}
			reply := map[string]any{}
			switch msg.Method {
			case "initialize":
			case "initialized":
				continue
			case "thread/loaded/list":
				reply["data"] = threads
			case "thread/sample":
				p := msg.Params
				if p.ThreadID != "thread" || p.ExpectedTurnID != "turn" || p.AllowInProgressTurn || p.Prompt != core.Prompt {
					t.Error("wrong sample request")
				}
				reply = map[string]any{"sourceTurnId": "turn", "inputTokens": 100, "cachedInputTokens": 95, "outputTokens": 2}
			default:
				t.Errorf("unexpected RPC %s", msg.Method)
				return
			}
			methods <- msg.Method
			if c.WriteJSON(map[string]any{"id": msg.ID, "result": reply}) != nil {
				return
			}
		}
	})}
	go server.Serve(ln)
	t.Cleanup(func() { server.Close() })
	return methods
}

func TestOneSample(t *testing.T) {
	methods := startTestServer(t, []string{"thread"})

	store := core.Store(t.TempDir())
	e := Event{Event: "UserPromptSubmit", Session: "thread", Turn: "turn", Model: "m", Prompt: "$warm"}
	if err := Run(store, e); err != nil {
		t.Fatal(err)
	}
	_, err := store.Update("codex", "thread", func(s *core.Session) error {
		if s.State != "armed" {
			t.Fatal(s)
		}
		s.Due = time.Now().UnixMilli() - 1
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	e.Event = "Stop"
	for range 2 {
		if err := Run(store, e); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := store.Totals()
	if err != nil || stats.Attempts != 1 || stats.Measured != 1 || stats.Cached != 95 || len(methods) != 4 {
		t.Fatal(stats, err)
	}
}

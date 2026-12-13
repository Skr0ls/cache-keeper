package claude

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"cache-keeper/internal/core"
)

func TestClaudeBridge(t *testing.T) {
	for _, provider := range []string{"ccr", "claude"} {
		t.Run(provider, func(t *testing.T) {
			store := core.Store(t.TempDir())
			now := time.Now().UnixMilli()
			req := map[string]any{
				"session": "test", "model": "test-model", "provider": provider,
				"lastRequest": now, "expires": now + 300000, "ttl": "5m",
			}
			send := func(action string) (core.Session, string) {
				t.Helper()
				req["action"] = action
				b, err := json.Marshal(req)
				if err != nil {
					t.Fatal(err)
				}
				var out bytes.Buffer
				if err = Run(store, bytes.NewReader(b), &out); err != nil {
					t.Fatal(err)
				}
				var result struct {
					core.Session
					Prompt string
				}
				if err = json.Unmarshal(out.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				return result.Session, result.Prompt
			}
			ticket, _ := send("arm")
			minutes := int64(4)
			if provider == "ccr" {
				minutes = 25
			}
			if ticket.Due != now+minutes*60000 || ticket.Key == "" {
				t.Fatal(ticket)
			}
			req["key"] = ticket.Key
			if _, prompt := send("claim"); prompt != "" {
				t.Fatal("early dispatch")
			}
			_, err := store.Update("claude", "test", func(s *core.Session) error { s.Due = now; return nil })
			if err != nil {
				t.Fatal(err)
			}
			if _, prompt := send("claim"); prompt != core.Prompt {
				t.Fatal("no sample")
			}
			if _, prompt := send("claim"); prompt != "" {
				t.Fatal("duplicate sample")
			}
			req["usage"] = core.Usage{Input: 100, Cached: 95, Output: 1}
			result, _ := send("record")
			if result.Stats.Cached != 95 || result.Stats.Measured != 1 {
				t.Fatal(result)
			}
		})
	}
}

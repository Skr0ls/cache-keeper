package codex

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"cache-keeper/internal/core"
)

type Event struct {
	Event      string `json:"hook_event_name"`
	Session    string `json:"session_id"`
	Turn       string `json:"turn_id"`
	Model      string `json:"model"`
	Prompt     string `json:"prompt"`
	Agent      string `json:"agent_id"`
	StopActive bool   `json:"stop_hook_active"`
}

// Only an explicit, standalone invocation can authorize a ping.
var command = regexp.MustCompile(`^(?:\$warm|\[\$warm\]\([^\n]*?/warm/SKILL\.md\))(?: (off|status))?$`)

func Run(store core.Store, e Event) error {
	if e.Agent != "" || e.StopActive {
		return nil
	}
	if e.Session == "" || e.Turn == "" || e.Model == "" {
		return errors.New("missing Codex session, turn or model")
	}
	update := func(fn func(*core.Session) error) (core.Session, error) {
		return store.Update("codex", e.Session, fn)
	}
	if e.Event == "UserPromptSubmit" {
		prompt := strings.TrimSpace(e.Prompt)
		match := command.FindStringSubmatch(prompt)
		current, err := update(func(s *core.Session) error {
			s.Expire(time.Now().UnixMilli())
			s.Cancel()
			return nil
		})
		if err != nil {
			return err
		}
		if prompt == "$cache-stats" || (strings.HasPrefix(prompt, "[$cache-stats](") && strings.HasSuffix(prompt, "/cache-stats/SKILL.md)")) {
			stats, err := store.Totals()
			if err != nil {
				return err
			}
			return inform(fmt.Sprintf("Local warm-up totals: %+v. This is measured usage, not savings.", stats))
		}
		if match == nil {
			return nil
		}
		if match[1] != "" {
			return inform(fmt.Sprintf("State: %s. Any new prompt cancels a pending ping. Session totals: %+v", current.State, current.Stats))
		}
		if err := Check(e.Session); err != nil {
			return inform("Not armed: " + err.Error())
		}
		s, err := update(func(s *core.Session) error {
			return s.Arm("codex", e.Model, e.Turn, "", 0, time.Now().UnixMilli())
		})
		if err != nil {
			return err
		}
		return inform("One attempt scheduled for " + time.UnixMilli(s.Due).Format(time.RFC3339) + ". New activity cancels it.")
	}
	if e.Event != "Stop" {
		return nil
	}
	for {
		claimed := false
		s, err := update(func(s *core.Session) error {
			claimed = s.Claim(e.Turn, e.Model, time.Now().UnixMilli())
			return nil
		})
		if err != nil {
			return err
		}
		if claimed {
			break
		}
		if s.State != "armed" || s.Key != e.Turn {
			return nil
		}
		time.Sleep(min(time.Until(time.UnixMilli(s.Due)), 10*time.Second))
	}
	usage, requestErr := sample(e.Session, e.Turn)
	_, err := update(func(s *core.Session) error { return s.Record(e.Turn, usage) })
	return errors.Join(requestErr, err)
}

func inform(message string) error {
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "UserPromptSubmit", "additionalContext": "Cache Keeper: " + message}})
}

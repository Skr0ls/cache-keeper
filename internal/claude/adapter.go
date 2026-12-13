package claude

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"time"

	"cache-keeper/internal/core"
)

// Run accepts only session metadata and token counters from the Claude mod.
func Run(store core.Store, in io.Reader, out io.Writer) error {
	var req struct {
		Action, Session, Provider, Model, Key, TTL string
		Expires, LastRequest                       int64
		Usage                                      *core.Usage
	}
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return err
	}
	prompt := ""
	s, err := store.Update("claude", req.Session, func(s *core.Session) error {
		now := time.Now().UnixMilli()
		s.Expire(now)
		switch req.Action {
		case "arm":
			if req.Provider != "claude" && req.Provider != "ccr" {
				return errors.New("unknown Claude route")
			}
			if req.Provider == "ccr" {
				req.Expires = req.LastRequest + core.OAuthWindow.Milliseconds()
			}
			return s.Arm(req.Provider, req.Model, rand.Text(), req.TTL, req.Expires, now)
		case "claim":
			if s.Claim(req.Key, req.Model, now) {
				prompt = core.Prompt
			}
		case "cancel":
			if req.Key == "" || req.Key == s.Key {
				s.Cancel()
			}
		case "record":
			return s.Record(req.Key, req.Usage)
		case "status":
		default:
			return errors.New("unknown adapter action")
		}
		return nil
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(struct {
		core.Session
		Prompt string `json:"prompt,omitempty"`
	}{s, prompt})
}

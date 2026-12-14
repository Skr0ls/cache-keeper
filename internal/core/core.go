// Package core owns the one-shot policy shared by all hosts.
package core

import (
	"errors"
	"time"
)

// Cut off delayed OAuth attempts before they are likely to need a full prompt.
const OAuthWindow = 25 * time.Minute
const Prompt = "Reply only OK. Do not call tools."

type Plan struct {
	Due     int64 `json:"due"`
	Expires int64 `json:"expires"`
}

// Schedule uses Unix milliseconds so hosts can use their native timers.
func Schedule(provider, ttl string, expires, now int64) (Plan, error) {
	var lifetime, lead time.Duration
	switch provider {
	case "codex", "ccr":
		lifetime, lead = OAuthWindow, 2*time.Minute
		if provider == "codex" {
			expires = now + lifetime.Milliseconds()
		}
	case "claude":
		switch ttl {
		case "1h":
			lifetime, lead = time.Hour, 5*time.Minute
		case "5m":
			lifetime, lead = 5*time.Minute, time.Minute
		default:
			return Plan{}, errors.New("unknown Claude cache lifetime")
		}
	default:
		return Plan{}, errors.New("unknown provider")
	}
	if expires <= now || expires > now+lifetime.Milliseconds() {
		return Plan{}, errors.New("cache deadline missing, expired or inconsistent")
	}
	due := expires - lead.Milliseconds()
	if due <= now {
		return Plan{}, errors.New("too late to arm this cache window")
	}
	return Plan{Due: due, Expires: expires}, nil
}

type Usage struct {
	Input  int64 `json:"input"`
	Cached int64 `json:"cached"`
	Output int64 `json:"output"`
}

type Stats struct {
	Attempts int `json:"attempts"`
	Measured int `json:"measured"`
	Usage
}

func (s *Stats) Add(other Stats) {
	s.Attempts += other.Attempts
	s.Measured += other.Measured
	s.Input += other.Input
	s.Cached += other.Cached
	s.Output += other.Output
}

type Session struct {
	Plan
	Key      string `json:"key,omitempty"`
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
	State    string `json:"state"`
	Stats    Stats  `json:"stats"`
}

func (s *Session) Arm(provider, model, key, ttl string, expires, now int64) error {
	if key == "" || model == "" {
		return errors.New("missing activation or model")
	}
	plan, err := Schedule(provider, ttl, expires, now)
	if err != nil {
		return err
	}
	*s = Session{Provider: provider, Model: model, Key: key, Plan: plan, State: "armed", Stats: s.Stats}
	return nil
}

func (s *Session) Cancel() {
	if s.State == "armed" {
		s.State = "cancelled"
	}
}

func (s *Session) Expire(now int64) {
	if s.State == "armed" && now >= s.Expires {
		s.State = "expired"
	}
}

// Consume the ticket before I/O. A lost response must never cause a retry.
func (s *Session) Claim(key, model string, now int64) bool {
	s.Expire(now)
	if s.State != "armed" || s.Key != key || now < s.Due {
		return false
	}
	if model != s.Model {
		s.Cancel()
		return false
	}
	s.State = "attempted"
	s.Stats.Attempts++
	return true
}

func (s *Session) Record(key string, u *Usage) error {
	if key != s.Key || s.State != "attempted" {
		return errors.New("no matching attempt")
	}
	if u == nil {
		s.State = "unmeasured"
		return nil
	}
	if u.Input <= 0 || u.Output < 0 || u.Cached < 0 || u.Cached > u.Input {
		return errors.New("invalid usage")
	}
	s.Stats.Add(Stats{Measured: 1, Usage: *u})
	s.State = "measured"
	return nil
}

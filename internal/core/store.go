package core

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

type Store string

func read(path string) (Session, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Session{State: "off"}, nil
	}
	if err != nil {
		return Session{}, err
	}
	var s Session
	err = json.Unmarshal(data, &s)
	return s, err
}

// One short transaction across hosts. Never hold the lock over a timer or RPC.
func (d Store) Update(host, id string, fn func(*Session) error) (Session, error) {
	if id == "" || (host != "claude" && host != "codex") {
		return Session{}, errors.New("invalid host or session")
	}
	dir := string(d)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Session{}, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return Session{}, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return Session{}, err
	}

	path := filepath.Join(dir, fmt.Sprintf("%s-%x.json", host, sha256.Sum256([]byte(id))))
	s, err := read(path)
	if err != nil {
		return Session{}, err
	}
	before := s
	if err = fn(&s); err != nil {
		return Session{}, err
	}
	if before == s {
		return s, nil
	}

	f, err := os.CreateTemp(dir, ".state-")
	if err != nil {
		return Session{}, err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	closeErr := f.Close()
	if err != nil {
		return Session{}, err
	}
	if closeErr != nil {
		return Session{}, closeErr
	}
	return s, os.Rename(f.Name(), path)
}

func (d Store) Totals() (Stats, error) {
	var total Stats
	entries, err := os.ReadDir(string(d))
	if errors.Is(err, os.ErrNotExist) {
		return total, nil
	}
	if err != nil {
		return total, err
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" || !entry.Type().IsRegular() {
			continue
		}
		s, err := read(filepath.Join(string(d), entry.Name()))
		if err != nil {
			return total, err
		}
		total.Add(s.Stats)
	}
	return total, nil
}

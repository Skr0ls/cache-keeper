package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"cache-keeper/internal/claude"
	"cache-keeper/internal/codex"
	"cache-keeper/internal/core"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("usage: cache-keeper stats | check-codex | codex-cli | codex-desktop | codex-hook | claude")
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	store := core.Store(filepath.Join(dir, "cache-keeper"))
	switch os.Args[1] {
	case "codex-cli", "codex-desktop":
		return codex.Launch(os.Args[1] == "codex-desktop")
	case "check-codex":
		if err := codex.Check(""); err != nil {
			return err
		}
		fmt.Println("Connected to Codex App Server. Sampling still requires a loaded thread.")
		return nil
	case "stats":
		s, err := store.Totals()
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(s)
	case "codex-hook":
		var e codex.Event
		if err := json.NewDecoder(os.Stdin).Decode(&e); err != nil {
			return err
		}
		return codex.Run(store, e)
	case "claude":
		return claude.Run(store, os.Stdin, os.Stdout)
	default:
		return errors.New("unknown command")
	}
}

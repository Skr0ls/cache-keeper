package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"time"

	"cache-keeper/internal/core"
	"github.com/gorilla/websocket"
)

func socketPath() (string, error) {
	if path := os.Getenv("CACHE_KEEPER_CODEX_SOCKET"); path != "" {
		if !filepath.IsAbs(path) {
			return "", errors.New("expected an absolute Codex socket path")
		}
		return path, nil
	}
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		dir, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home = filepath.Join(dir, ".codex")
	}
	return filepath.Join(home, "app-server-control", "app-server-control.sock"), nil
}

// Both calls use the owning App Server. Never start, resume or edit a thread.
func call(method string, params any, result any) error {
	path, err := socketPath()
	if err != nil {
		return err
	}
	d := websocket.Dialer{HandshakeTimeout: 3 * time.Second, NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	c, _, err := d.Dial("ws://localhost/", nil)
	if err != nil {
		return errors.New("Codex App Server unavailable. Check CACHE_KEEPER_CODEX_SOCKET")
	}
	defer c.Close()
	c.SetReadLimit(8 << 20)
	limit := time.Now().Add(5 * time.Second)
	if method == "thread/sample" {
		limit = time.Now().Add(60 * time.Second)
	}
	c.SetReadDeadline(limit)
	c.SetWriteDeadline(limit)
	rpc := func(id int, name string, p any, out any) error {
		if err := c.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": id, "method": name, "params": p}); err != nil {
			return err
		}
		for {
			var msg struct {
				ID     int
				Result json.RawMessage
				Error  *struct{ Code int }
			}
			if err := c.ReadJSON(&msg); err != nil {
				return err
			}
			if msg.ID != id {
				continue
			}
			if msg.Error != nil {
				return fmt.Errorf("%s refused (%d)", name, msg.Error.Code)
			}
			if out == nil {
				return nil
			}
			return json.Unmarshal(msg.Result, out)
		}
	}
	init := map[string]any{
		"clientInfo":   map[string]string{"name": "cache-keeper", "version": "0.1.2"},
		"capabilities": map[string]bool{"experimentalApi": true},
	}
	if err := rpc(1, "initialize", init, nil); err != nil {
		return err
	}
	if err := c.WriteJSON(map[string]string{"jsonrpc": "2.0", "method": "initialized"}); err != nil {
		return err
	}
	return rpc(2, method, params, result)
}

func Check(thread string) error {
	var loaded struct{ Data []string }
	if err := call("thread/loaded/list", struct{}{}, &loaded); err != nil {
		return err
	}
	if loaded.Data == nil {
		return errors.New("incompatible Codex App Server: thread/loaded/list returned no data array")
	}
	if thread != "" && !slices.Contains(loaded.Data, thread) {
		return errors.New("thread not loaded on this Codex App Server")
	}
	return nil
}

func sample(thread, turn string) (*core.Usage, error) {
	var resp struct {
		SourceTurnID                                 string
		InputTokens, CachedInputTokens, OutputTokens *int64
	}
	err := call("thread/sample", map[string]any{
		"threadId":            thread,
		"expectedTurnId":      turn,
		"prompt":              core.Prompt,
		"allowInProgressTurn": false,
		"disableMcp":          true,
	}, &resp)
	if err != nil {
		return nil, err
	}
	if resp.SourceTurnID != turn {
		return nil, errors.New("sample source changed")
	}
	if resp.InputTokens == nil || resp.CachedInputTokens == nil || resp.OutputTokens == nil {
		return nil, nil
	}
	return &core.Usage{Input: *resp.InputTokens, Cached: *resp.CachedInputTokens, Output: *resp.OutputTokens}, nil
}

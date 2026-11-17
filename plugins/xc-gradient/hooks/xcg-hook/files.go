package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// state is "on" or "off" as the server's last answer said; "" before any answer.
func (h *hook) state() string {
	said, _ := os.ReadFile(filepath.Join(h.folder, "state"))
	if s := string(said); s == "on" || s == "off" {
		return s
	}
	return ""
}

// write replaces path with text, whole or not at all; the file is the person's alone.
func (h *hook) write(path string, text []byte) error {
	part := strings.TrimSuffix(path, ".json") + ".part"
	if err := os.WriteFile(part, text, 0o600); err != nil {
		return err
	}
	return os.Rename(part, path)
}

func (h *hook) save(path string, k kept) error {
	if k.Prompts == nil {
		k.Prompts = []prompt{}
	}
	text, _ := json.Marshal(k)
	return h.write(path, text)
}

// load is the session's file; a corrupt one is deleted and logged once, then read as empty.
func (h *hook) load() kept {
	text, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return kept{}
	}
	var k kept
	if err == nil {
		err = json.Unmarshal(text, &k)
	}
	if err == nil && k.Prompts == nil {
		err = errors.New("no prompts")
	}
	if err != nil {
		_ = os.Remove(h.path)
		h.fail(fmt.Sprintf("load %T", err))
		return kept{}
	}
	return k
}

// busy is a lock another hook held for longer than `hold`.
type busy struct{}

func (busy) Error() string { return "busy" }

// lock holds the folder's lock until the returned function runs, waiting at most `hold`; the
// system frees it when the program ends, however it ends.
func lock(path string) (func(), error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(hold); ; time.Sleep(20 * time.Millisecond) {
		held, err := try(file)
		if held {
			return func() { file.Close() }, nil
		}
		if err == nil && time.Now().After(deadline) {
			err = busy{}
		}
		if err != nil {
			file.Close()
			return nil, err
		}
	}
}

func gone(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// clean is the prompt as the server takes it: no NUL, valid UTF-8, at most `chars` characters.
func clean(text string) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "�")
	if utf8.RuneCountInString(text) > chars {
		text = string([]rune(text)[:chars])
	}
	return text
}

// server is the address of POST /connector/context on XC Gradient's MCP server, read only from
// the plugin's own server.json (which a staging tester edits), never from a tool's answer: https,
// or http to this computer only.
func server(root string) (string, string) {
	text, err := os.ReadFile(filepath.Join(root, "server.json"))
	if err != nil {
		return "", fmt.Sprintf("server %T", err)
	}
	var found struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(text, &found); err != nil {
		return "", fmt.Sprintf("server %T", err)
	}
	mcp, err := url.Parse(found.URL)
	if err != nil {
		return "", fmt.Sprintf("server %T", err)
	}
	host := mcp.Hostname()
	ip := net.ParseIP(host)
	local := host == "localhost" || (ip != nil && ip.IsLoopback())
	if mcp.Host == "" || !(mcp.Scheme == "https" || mcp.Scheme == "http" && local) {
		return "", "server address is not https"
	}
	path := strings.TrimSuffix(strings.TrimSuffix(mcp.Path, "/"), "/mcp")
	return mcp.Scheme + "://" + mcp.Host + path + "/connector/context", ""
}

// wording is the text that tells the person capture is on, in their language.
func wording(root string) (string, error) {
	text, err := os.ReadFile(filepath.Join(root, "wording.json"))
	if err != nil {
		return "", err
	}
	var texts struct{ Es, En struct{ Session string } }
	if err := json.Unmarshal(text, &texts); err != nil {
		return "", err
	}
	said := texts.Es.Session
	if strings.HasPrefix(os.Getenv("LANG"), "en") {
		said = texts.En.Session
	}
	if said != "" {
		return said, nil
	}
	return "", errors.New("no session wording")
}

func dataDir() string {
	if data := os.Getenv("CLAUDE_PLUGIN_DATA"); data != "" {
		return data
	}
	share := os.Getenv("XDG_DATA_HOME")
	if share == "" {
		home, _ := os.UserHomeDir()
		share = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(share, "xc-gradient")
}

// fail adds one line to hook.log: the time, the event and what failed, never a value.
func (h *hook) fail(what string) {
	if os.MkdirAll(h.data, 0o700) != nil {
		return
	}
	log, err := os.OpenFile(filepath.Join(h.data, "hook.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer log.Close()
	_, _ = fmt.Fprintf(log, "%s %s %s\n", time.Now().UTC().Format(time.RFC3339), h.event, what)
}

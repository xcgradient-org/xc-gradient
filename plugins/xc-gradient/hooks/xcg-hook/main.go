// Command xcg-hook is Claude Code's hooks for the xc-gradient plugin (ADR-0039): prompt capture
// and each call's session, without changing any call (auto mode refuses a changed call).
//
// Usage: xcg-hook <UserPromptSubmit|PostToolUse|PostToolUseFailure|SessionEnd>, the hook input
// on stdin; Claude Code sets CLAUDE_PLUGIN_ROOT and CLAUDE_PLUGIN_DATA. Standard library only.
//
// Only while the server's last answer said "xcg_capture": "on" does a typed prompt wait in a
// local file (the person's alone). Each answer carries "xcg_context", a one-time token for the
// call's own trace row: PostToolUse posts the session, and the waiting prompts while capture is
// on, with it to <server>/connector/context, and hides it from the model. A failing hook never
// blocks a call: it exits 0 and logs one line that names no value.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// What the server accepts (xcg.context.SESSION_ID, backend/xcg/connector/server.py _prompts_ok
// and the context token it issues): anything else refuses the whole post.
var (
	sessionID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	tokenID   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
)

const (
	keep, chars, budget = 8, 4000, 32768
	// A session file nobody touched for this long (a session that never ended) goes.
	stale = 24 * time.Hour
	// The post runs with no lock held; Claude Code waits for it before the model goes on.
	wait = 5 * time.Second
	// The lock guards file changes only, so a longer wait means a stuck hook: give up, never
	// reach Claude Code's 30 s limit for a typed prompt.
	hold = 2 * time.Second
)

type input struct {
	Session  string          `json:"session_id"`
	Prompt   string          `json:"prompt"`
	Response json.RawMessage `json:"tool_response"`
	Error    string          `json:"error"`
}

// kept is a session's file. Older plugins also wrote "at" and "tool_use_id" on a prompt: ignored.
type kept struct {
	Told    bool     `json:"told"`
	Prompts []prompt `json:"prompts"`
}

type prompt struct {
	Text string `json:"text"`
}

type hook struct {
	event, root, data, folder, path string
	in                              input
}

// main always ends with exit 0: Claude Code reads exit 2 as "block", and a hook never blocks.
func main() {
	h := hook{data: dataDir(), root: os.Getenv("CLAUDE_PLUGIN_ROOT")}
	if len(os.Args) > 1 {
		h.event = os.Args[1]
	}
	defer func() {
		if recover() != nil {
			h.fail("panic")
		}
	}()
	if out := h.run(os.Stdin); out != nil {
		_ = json.NewEncoder(os.Stdout).Encode(out)
	}
}

// run is the hook's output, or nil. PRE: the hook input on stdin. POST: the folder's files
// changed under its lock; a PostToolUse answer comes back without any xcg_context.
func (h *hook) run(stdin io.Reader) map[string]any {
	// 1. Which hook. Without Claude Code's plugin folder (an absolute path) the program would
	// read server.json from wherever it runs: nothing
	switch h.event {
	case "UserPromptSubmit", "PostToolUse", "PostToolUseFailure", "SessionEnd":
	default:
		return nil
	}
	if !filepath.IsAbs(h.root) {
		return nil
	}
	if err := json.NewDecoder(stdin).Decode(&h.in); err != nil {
		h.fail(fmt.Sprintf("input %T", err))
		return nil
	}
	// 2. The answer: its token and capture, and the output the model sees without the token
	var a answer
	out := map[string]any{}
	switch h.event {
	case "PostToolUse":
		raw := bytes.TrimSpace(h.in.Response)
		if shown := a.response(raw); !bytes.Equal(shown, raw) {
			out["hookSpecificOutput"] = map[string]any{
				"hookEventName": h.event, "updatedToolOutput": json.RawMessage(shown),
			}
		}
	case "PostToolUseFailure":
		a.object([]byte(h.in.Error), false)
	}
	// An XC Gradient call is known by its answer: any other MCP tool's answer has no token and
	// changes nothing. A token from a fake server only posts to server.json's address, which
	// refuses it.
	if strings.HasPrefix(h.event, "PostToolUse") && a.token == "" {
		return nil
	}
	// 3. The local files and the post, for a session the server accepts
	if sessionID.MatchString(h.in.Session) {
		h.folder = filepath.Join(h.data, "capture")
		h.path = filepath.Join(h.folder, h.in.Session+".json")
		if told := h.files(a); told != "" {
			out["systemMessage"] = told
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// files does the event's work on the folder. An answer's "on" counts only once XC Gradient
// accepted its token, so any other server's answer cannot start capture: the waiting prompts
// are taken out of the file under the lock, the post runs with none held (so other hooks never
// wait on the network), and then a 2xx applies "on" and tells the person, while a failed
// post puts the prompts back. Every failure is logged; the first "on" of a session returns what
// tells the person.
func (h *hook) files(a answer) (told string) {
	var err error
	switch h.event {
	case "UserPromptSubmit":
		err = h.locked(h.typed)
	case "SessionEnd":
		err = h.locked(func() error { return gone(os.Remove(h.path)) })
	default:
		if a.Token() == "" {
			break
		}
		var sent []string
		if err = h.locked(func() (e error) { sent, e = h.taken(a); return e }); err != nil {
			sent = nil
		}
		if fault := h.post(a.Token(), sent); fault != "" {
			h.fail(fault)
			if len(sent) > 0 {
				err = h.locked(func() error { return h.putBack(sent) })
			}
		} else {
			err = h.locked(func() (e error) { told, e = h.applied(a); return e })
		}
	}
	if err != nil {
		h.fail(fmt.Sprintf("files %T", err))
	}
	return told
}

// locked runs work under the folder's lock, after removing stale session files.
func (h *hook) locked(work func() error) error {
	if err := os.MkdirAll(h.folder, 0o700); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(h.folder, ".lock"))
	if err != nil {
		return err
	}
	defer unlock()
	files, _ := filepath.Glob(filepath.Join(h.folder, "*.json"))
	for _, file := range files {
		if info, err := os.Stat(file); err == nil && time.Since(info.ModTime()) > stale {
			_ = os.Remove(file)
		}
	}
	return work()
}

// typed keeps the prompt only while capture is on; prints nothing (stdout would reach the model).
func (h *hook) typed() error {
	text := clean(h.in.Prompt)
	if h.state() != "on" || text == "" {
		return nil
	}
	k := h.load()
	k.Prompts = newest8(append(k.Prompts, prompt{text}))
	return h.save(h.path, k)
}

// taken is the first locked step. An answer saying "off" applies at once, whether or not the post
// succeeds: failing toward no capture, a forged "off" only deletes this computer's own waiting
// prompts. Otherwise it takes the newest waiting prompts out of the file to post, while capture
// is on; the "on" state waits for the server's acceptance.
func (h *hook) taken(a answer) ([]string, error) {
	if a.Said() == "off" {
		if err := h.write(filepath.Join(h.folder, "state"), []byte("off")); err != nil {
			return nil, err
		}
		files, _ := filepath.Glob(filepath.Join(h.folder, "*.json"))
		for _, file := range files {
			_ = os.Remove(file)
		}
		return nil, nil
	}
	if h.state() != "on" {
		return nil, nil
	}
	k := h.load()
	sent := newest(k.Prompts)
	k.Prompts = k.Prompts[:len(k.Prompts)-len(sent)]
	return sent, h.save(h.path, k)
}

// applied learns "on" from an answer whose token the server accepted; the first "on" of a
// session tells the person.
func (h *hook) applied(a answer) (told string, err error) {
	if a.Said() != "on" {
		return "", nil
	}
	if err := h.write(filepath.Join(h.folder, "state"), []byte("on")); err != nil {
		return "", err
	}
	k := h.load()
	if k.Told {
		return "", nil
	}
	text, err := wording(h.root)
	if err != nil {
		h.fail(fmt.Sprintf("wording %T", err))
		return "", nil
	}
	k.Told = true
	return text, h.save(h.path, k)
}

// putBack returns the prompts of a failed post to the file, for the next call; not once capture
// went off meanwhile.
func (h *hook) putBack(sent []string) error {
	if h.state() != "on" {
		return nil
	}
	k := h.load()
	back := make([]prompt, 0, len(sent)+len(k.Prompts))
	for _, text := range sent {
		back = append(back, prompt{text})
	}
	k.Prompts = newest8(append(back, k.Prompts...))
	return h.save(h.path, k)
}

func newest8(prompts []prompt) []prompt {
	if len(prompts) > keep {
		return prompts[len(prompts)-keep:]
	}
	return prompts
}

// newest is the texts of the last prompts that fit the server's byte budget, oldest first.
func newest(prompts []prompt) []string {
	size, n := 0, 0
	for n < len(prompts) {
		size += len(prompts[len(prompts)-1-n].Text)
		if size > budget {
			break
		}
		n++
	}
	texts := make([]string, 0, n)
	for _, p := range prompts[len(prompts)-n:] {
		texts = append(texts, p.Text)
	}
	return texts
}

// post sends the session and prompts for the token's trace row. PRE: a token the answer
// carried. POST: "" only on a 2xx answer, else what failed, naming no value; the server's
// address is the plugin's server.json's.
func (h *hook) post(token string, prompts []string) (fault string) {
	target, fault := server(h.root)
	if fault != "" {
		return fault
	}
	body := map[string]any{"session": h.in.Session}
	if len(prompts) > 0 {
		body["prompts"] = prompts
	}
	sent, _ := json.Marshal(body)
	request, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(sent))
	if err != nil {
		return fmt.Sprintf("post %T", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	// No redirect: the prompts go to the MCP server's own host or nowhere.
	client := http.Client{Timeout: wait, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	answer, err := client.Do(request)
	if err != nil {
		return fmt.Sprintf("post %T", err)
	}
	defer answer.Body.Close()
	if answer.StatusCode/100 != 2 {
		return fmt.Sprintf("post status %d", answer.StatusCode)
	}
	return ""
}

package main

import (
	"bytes"
	"encoding/json"
	"io"
)

// answer is what the server's answer told this computer. Both come only from the top level of an
// answer object the server built (the answer, its structuredContent, or the JSON text of a text
// block), never from a value inside one, which may hold text someone else wrote. Two places that
// disagree count as none.
type answer struct {
	token, said        string // xcg_context (the one-time token for the call's trace row), xcg_capture
	twoTokens, twoSaid bool
}

func agree(have *string, two *bool, value string) {
	if *have != "" && *have != value {
		*two = true
	}
	*have = value
}

// Token and Said are what the answer said, or "" when its places disagree.
func (a *answer) Token() string {
	if a.twoTokens {
		return ""
	}
	return a.token
}

func (a *answer) Said() string {
	if a.twoSaid {
		return ""
	}
	return a.said
}

type member struct {
	key string
	val json.RawMessage
}

// fields is the members of a JSON object text, in order; ok is false for any other text.
func fields(text []byte) (members []member, ok bool) {
	decoder := json.NewDecoder(bytes.NewReader(text))
	if open, err := decoder.Token(); err != nil || open != json.Delim('{') {
		return nil, false
	}
	for decoder.More() {
		key, err := decoder.Token()
		var m member
		if m.key, ok = key.(string); err != nil || !ok || decoder.Decode(&m.val) != nil {
			return nil, false
		}
		members = append(members, m)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, false
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, false
	}
	return members, true
}

func join(members []member) []byte {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, m := range members {
		if i > 0 {
			out.WriteByte(',')
		}
		key, _ := json.Marshal(m.key)
		out.Write(key)
		out.WriteByte(':')
		out.Write(m.val)
	}
	out.WriteByte('}')
	return out.Bytes()
}

// wrapper holds the keys of an MCP tool result, the shape Claude Code may give an answer in.
// An object with any other key is the answer itself, whose "content" is the server's data.
var wrapper = map[string]bool{"content": true, "structuredContent": true, "isError": true, "_meta": true}

// object reads an answer object's token and capture; at the outer level, when the object is
// Claude Code's wrapper, also its structuredContent and content blocks. POST: the text without
// any xcg_context, the rest as it came (the same bytes when there was none or it is no object).
func (a *answer) object(text []byte, outer bool) []byte {
	members, ok := fields(text)
	if !ok {
		return text
	}
	for _, m := range members {
		outer = outer && wrapper[m.key]
	}
	shown := make([]member, 0, len(members))
	changed := false
	for i, m := range members {
		var value string
		isText := json.Unmarshal(m.val, &value) == nil
		switch {
		case m.key == "xcg_context":
			if isText && tokenID.MatchString(value) {
				agree(&a.token, &a.twoTokens, value)
			}
			changed = true
			continue
		case m.key == "xcg_capture" && isText:
			agree(&a.said, &a.twoSaid, value)
		case m.key == "structuredContent" && outer:
			m.val = a.object(m.val, false)
		case m.key == "content" && outer:
			m.val = a.blocks(m.val)
		}
		changed = changed || !bytes.Equal(m.val, members[i].val)
		shown = append(shown, m)
	}
	if !changed {
		return text
	}
	return join(shown)
}

// text is object for a JSON string that holds an answer as JSON text.
func (a *answer) text(raw json.RawMessage) json.RawMessage {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return raw
	}
	shown := a.object([]byte(text), false)
	if string(shown) == text {
		return raw
	}
	out, _ := json.Marshal(string(shown))
	return out
}

// blocks is text for every MCP text block of a list.
func (a *answer) blocks(raw json.RawMessage) json.RawMessage {
	var blocks []json.RawMessage
	if json.Unmarshal(raw, &blocks) != nil {
		return raw
	}
	changed := false
	for i, block := range blocks {
		members, ok := fields(block)
		if !ok || !isText(members) {
			continue
		}
		for j := range members {
			if members[j].key == "text" {
				shown := a.text(members[j].val)
				changed = changed || !bytes.Equal(shown, members[j].val)
				members[j].val = shown
			}
		}
		blocks[i] = join(members)
	}
	if !changed {
		return raw
	}
	out, _ := json.Marshal(blocks)
	return out
}

// response is object for a PostToolUse tool_response in any shape Claude Code gives an MCP
// answer: the object or Claude Code's wrapper of it, its JSON text, or MCP content blocks.
func (a *answer) response(raw json.RawMessage) json.RawMessage {
	switch {
	case len(raw) == 0:
		return raw
	case raw[0] == '{':
		return a.object(raw, true)
	case raw[0] == '"':
		return a.text(raw)
	case raw[0] == '[':
		return a.blocks(raw)
	}
	return raw
}

func isText(members []member) bool {
	for _, m := range members {
		if m.key == "type" {
			return string(m.val) == `"text"`
		}
	}
	return false
}

// Package editor writes the project settings that point an editor's clangd
// at windlock dev clangd.
package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Editors are the names Setup accepts.
var Editors = []string{"vscode", "zed"}

// setting is one value at a key path in the settings file.
type setting struct {
	path  []string
	value any
}

// layout is where an editor keeps its project settings and which values
// windlock sets there.
func layout(editor, command string, args []string) (string, []setting, error) {
	switch editor {
	case "vscode":
		return filepath.Join(".vscode", "settings.json"), []setting{
			{[]string{"clangd.path"}, command},
			{[]string{"clangd.arguments"}, args},
			{[]string{"clangd.checkUpdates"}, false},
			// The Microsoft C/C++ extension's IntelliSense would clash with clangd.
			{[]string{"C_Cpp.intelliSenseEngine"}, "disabled"},
		}, nil
	case "zed":
		return filepath.Join(".zed", "settings.json"), []setting{
			{[]string{"lsp", "clangd", "binary"}, map[string]any{"path": command, "arguments": args}},
		}, nil
	}
	return "", nil, fmt.Errorf("unknown editor %q; use %s", editor, strings.Join(Editors, " or "))
}

// NotJSONError is a settings file that isn't plain JSON (usually comments
// or trailing commas), which Setup does not rewrite. Snippet is what to add
// by hand.
type NotJSONError struct {
	Path    string
	Snippet string
}

func (e *NotJSONError) Error() string {
	return fmt.Sprintf("%s is not plain JSON (comments or trailing commas?), so windlock left it alone; add this to it:\n%s", e.Path, e.Snippet)
}

// Result is what Setup did.
type Result struct {
	Path    string // settings file, relative to the project
	Changed bool
}

// Setup makes dir's settings for editor run command with args as clangd.
// It creates the file, or sets only windlock's keys in an existing one,
// keeping the others and their order.
func Setup(dir, editor, command string, args []string) (Result, error) {
	rel, settings, err := layout(editor, command, args)
	if err != nil {
		return Result{}, err
	}
	path := filepath.Join(dir, rel)
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Result{}, err
	}
	doc := &object{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if doc, err = parseObject(raw); err != nil {
			snippet, serr := render(apply(&object{}, settings))
			if serr != nil {
				return Result{}, serr
			}
			return Result{}, &NotJSONError{Path: rel, Snippet: string(snippet)}
		}
	}
	before, err := encode(doc)
	if err != nil {
		return Result{}, err
	}
	out, err := render(apply(doc, settings))
	if err != nil {
		return Result{}, err
	}
	// Already set up: keep the file as its author formatted it.
	after, err := encode(doc)
	if err != nil {
		return Result{}, err
	}
	if len(raw) > 0 && bytes.Equal(before, after) {
		return Result{Path: rel}, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return Result{}, err
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return Result{}, err
	}
	return Result{Path: rel, Changed: true}, nil
}

func apply(doc *object, settings []setting) *object {
	for _, s := range settings {
		doc.set(s.path, s.value)
	}
	return doc
}

func render(doc *object) ([]byte, error) {
	compact, err := encode(doc)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, compact, "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// object is a JSON object that keeps its keys in order.
type object struct {
	keys   []string
	values map[string]json.RawMessage
}

func parseObject(raw []byte) (*object, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	o := &object{values: map[string]json.RawMessage{}}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key := tok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		if _, dup := o.values[key]; !dup {
			o.keys = append(o.keys, key)
		}
		o.values[key] = v
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("data after the JSON object")
	}
	return o, nil
}

// set puts value at path, creating or replacing objects on the way.
func (o *object) set(path []string, value any) {
	if o.values == nil {
		o.values = map[string]json.RawMessage{}
	}
	key := path[0]
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	if len(path) == 1 {
		raw, _ := encode(value)
		o.values[key] = raw
		return
	}
	child, err := parseObject(o.values[key])
	if err != nil {
		child = &object{}
	}
	child.set(path[1:], value)
	raw, _ := encode(child)
	o.values[key] = raw
}

func (o *object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, err := encode(k)
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(o.values[k])
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// encode is compact JSON without encoding/json's HTML escaping, so the
// user's values keep their <, > and &.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var args = []string{"dev", "clangd"}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSetupCreatesVSCode(t *testing.T) {
	dir := t.TempDir()
	res, err := Setup(dir, "vscode", "windlock", args)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed || res.Path != filepath.Join(".vscode", "settings.json") {
		t.Fatalf("result %+v", res)
	}
	want := `{
  "clangd.path": "windlock",
  "clangd.arguments": [
    "dev",
    "clangd"
  ],
  "clangd.checkUpdates": false,
  "C_Cpp.intelliSenseEngine": "disabled"
}
`
	if got := read(t, filepath.Join(dir, res.Path)); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSetupCreatesZed(t *testing.T) {
	dir := t.TempDir()
	res, err := Setup(dir, "zed", "/abs/windlock", []string{"dev", "clangd", "--target", "hub"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "lsp": {
    "clangd": {
      "binary": {
        "path": "/abs/windlock",
        "arguments": [
          "dev",
          "clangd",
          "--target",
          "hub"
        ]
      }
    }
  }
}
`
	if got := read(t, filepath.Join(dir, res.Path)); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSetupMergeKeepsOrderAndOtherKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".zed", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `{"tab_size": 4, "lsp": {"rust-analyzer": {"x": 1}, "clangd": {"binary": {"path": "old"}, "settings": {"a": true}}}, "theme": "One Dark"}`
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Setup(dir, "zed", "windlock", args); err != nil {
		t.Fatal(err)
	}
	got := read(t, path)
	order := []string{`"tab_size": 4`, `"rust-analyzer"`, `"clangd"`, `"binary"`, `"path": "windlock"`, `"settings"`, `"theme": "One Dark"`}
	last := -1
	for _, s := range order {
		i := strings.Index(got, s)
		if i <= last {
			t.Fatalf("%s missing or out of order in\n%s", s, got)
		}
		last = i
	}
	if strings.Contains(got, `"old"`) {
		t.Fatalf("old path kept:\n%s", got)
	}
}

func TestSetupIdempotent(t *testing.T) {
	dir := t.TempDir()
	if _, err := Setup(dir, "vscode", "windlock", args); err != nil {
		t.Fatal(err)
	}
	res, err := Setup(dir, "vscode", "windlock", args)
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed {
		t.Fatal("second setup changed the file")
	}
}

func TestSetupLeavesJSONCAlone(t *testing.T) {
	for name, content := range map[string]string{
		"comment":         "{\n  // mine\n  \"editor.tabSize\": 2\n}\n",
		"trailing_line":   "{\"editor.tabSize\": 2}\n// trailing comment\n",
		"trailing_block":  "{\"editor.tabSize\": 2} /* trailing */\n",
		"trailing_object": "{\"editor.tabSize\": 2} {}\n",
		"trailing":        "{\"editor.tabSize\": 2,}\n",
		"array":           "[]\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".vscode", "settings.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Setup(dir, "vscode", "windlock", args)
			var nj *NotJSONError
			if !errors.As(err, &nj) {
				t.Fatalf("err %v", err)
			}
			if !strings.Contains(nj.Snippet, `"clangd.path": "windlock"`) {
				t.Fatalf("snippet %s", nj.Snippet)
			}
			if got := read(t, path); got != content {
				t.Fatalf("file changed to %q", got)
			}
		})
	}
}

func TestSetupUnknownEditor(t *testing.T) {
	if _, err := Setup(t.TempDir(), "emacs", "windlock", args); err == nil || !strings.Contains(err.Error(), "unknown editor") {
		t.Fatalf("err %v", err)
	}
}

func TestSetupKeepsFormattingWhenAlreadySet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".vscode", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	mine := "{\n\t\"C_Cpp.intelliSenseEngine\": \"disabled\",\n\t\"clangd.path\": \"windlock\",\n\t\"clangd.arguments\": [\"dev\", \"clangd\"],\n\t\"clangd.checkUpdates\": false\n}\n"
	if err := os.WriteFile(path, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Setup(dir, "vscode", "windlock", args)
	if err != nil || res.Changed {
		t.Fatalf("result %+v, %v", res, err)
	}
	if got := read(t, path); got != mine {
		t.Fatalf("reformatted to\n%s", got)
	}
}

func TestSetupKeepsHTMLCharacters(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".vscode", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"files.exclude": {"**/<a&b>": true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Setup(dir, "vscode", "windlock", args); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); !strings.Contains(got, `"**/<a&b>"`) {
		t.Fatalf("escaped:\n%s", got)
	}
}

func TestSetupZedKeepsBinarySiblingsAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".zed", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := "{\n  \"lsp\": {\n    \"clangd\": {\n      \"binary\": {\n        \"env\": {\"FOO\": \"1\"},\n        \"arguments\": [\"old\"],\n        \"path\": \"old\"\n      }\n    }\n  }\n}\n"
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Setup(dir, "zed", "windlock", args)
	if err != nil || !res.Changed {
		t.Fatalf("first setup %+v err %v", res, err)
	}
	afterFirst := read(t, path)
	if !strings.Contains(afterFirst, `"FOO": "1"`) {
		t.Fatalf("sibling key under lsp.clangd.binary was dropped:\n%s", afterFirst)
	}
	// Key order inside binary ("env", "arguments", "path") must stay preserved,
	// and a second run must report Changed=false.
	if strings.Index(afterFirst, `"arguments"`) > strings.Index(afterFirst, `"path"`) {
		t.Fatalf("key order changed:\n%s", afterFirst)
	}
	res2, err := Setup(dir, "zed", "windlock", args)
	if err != nil || res2.Changed {
		t.Fatalf("second setup %+v err %v", res2, err)
	}
	if read(t, path) != afterFirst {
		t.Fatal("second setup modified the file")
	}
}

package tools

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractStripAndRejectEscape(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("tool")
	hdr := &tar.Header{Name: "top/bin/tool", Mode: 0o755, Size: int64(len(body))}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o644, Size: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("nope")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar.gz")
	if err := os.WriteFile(archive, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out")
	if err := extractTar(archive, dest, 1); err == nil {
		t.Fatal("escaping entry was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "evil")); err == nil {
		t.Fatal("wrote outside dest")
	}
}

func TestExtractHappyPath(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("tool")
	if err := tw.WriteHeader(&tar.Header{Name: "top/bin/tool", Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "top/bin/tool-link", Typeflag: tar.TypeSymlink, Linkname: "tool"}); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil || gz.Close() != nil {
		t.Fatal("close")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar.gz")
	if err := os.WriteFile(archive, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out")
	if err := extractTar(archive, dest, 1); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "bin", "tool"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "tool" {
		t.Fatalf("body %q", got)
	}
	link, err := os.Readlink(filepath.Join(dest, "bin", "tool-link"))
	if err != nil {
		t.Fatal(err)
	}
	if link != "tool" {
		t.Fatalf("link %s", link)
	}
}

func TestExtractRejectsAbsolutePaths(t *testing.T) {
	for _, name := range []string{"/etc/passwd", "/", "/../etc/passwd", "/top/bin/tool"} {
		for _, strip := range []int{0, 1} {
			if rel, ok, err := stripName(name, strip); err == nil {
				t.Errorf("stripName(%q, %d) accepted: rel=%q ok=%v", name, strip, rel, ok)
			}
		}
	}
	// PAX global headers with arbitrary names must still be ignored.
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "/pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": "ok"}}); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "top/file", Mode: 0o644, Size: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil || gz.Close() != nil {
		t.Fatal("close")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "pax.tar.gz")
	if err := os.WriteFile(archive, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out")
	if err := extractTar(archive, dest, 1); err != nil {
		t.Fatalf("pax global header failed extract: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "file")); err != nil || string(got) != "ok" {
		t.Fatalf("file %q err %v", got, err)
	}
}

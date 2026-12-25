package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two uploads with the same stem (the clock's, on a fast machine) must not
// overwrite each other.
func TestSaveUploadNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	a, err := saveUpload(dir, "editor", "1-42", "x.png", strings.NewReader("first"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := saveUpload(dir, "editor", "1-42", "x.png", strings.NewReader("second"))
	if err != nil {
		t.Fatal(err)
	}
	if a == b || a != "editor/1-42.png" || b != "editor/1-42-1.png" {
		t.Fatalf("names: %q %q", a, b)
	}
	got, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(a)))
	if string(got) != "first" {
		t.Fatalf("first file overwritten: %q", got)
	}
}

// A browser keeps a picture it has seen (its name is never used for another
// file); what isn't there is asked for again.
func TestUploadsAreKeptByTheBrowser(t *testing.T) {
	mgr, h := newTestServer(t)
	id := createStoryDirect(t, mgr, "Pictures")
	dir := filepath.Join(mgr.uploadsFor(id), "gallery")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "1-1.png"), []byte("picture"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := get(h, "/uploads/s/"+id+"/gallery/1-1.png", nil)
	if cc := rec.Header().Get("Cache-Control"); rec.Code != 200 || cc != "private, max-age=31536000, immutable" {
		t.Errorf("a picture: %d %q", rec.Code, cc)
	}
	if rec.Header().Get("Content-Security-Policy") != "sandbox" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("still sandboxed: %v", rec.Header())
	}
	rec = get(h, "/uploads/s/"+id+"/gallery/2-2.png", nil)
	if cc := rec.Header().Get("Cache-Control"); rec.Code != 404 || cc != "" {
		t.Errorf("no such picture: %d %q", rec.Code, cc)
	}
}

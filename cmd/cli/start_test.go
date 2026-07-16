package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExpandTilde(t *testing.T) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("failed to get home dir: %v", err)
	}

	tests := []struct {
		input string
		want  string
	}{
		{"~/foo", filepath.Join(home, "foo")},
		{"~/foo/bar", filepath.Join(home, "foo/bar")},
		{"~", home},
		{"/absolute/path", "/absolute/path"},
		{"relative/path", "relative/path"},
		{"~other/path", "~other/path"}, // ~user syntax not supported
	}

	for _, tt := range tests {
		got := expandTilde(tt.input)
		if got != tt.want {
			t.Errorf("expandTilde(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestEnsureIssueFile_WritesMarker(t *testing.T) {
	dir := t.TempDir()
	if err := ensureIssueFile(dir, "issues-1"); err != nil {
		t.Fatalf("ensureIssueFile() error = %v", err)
	}
	content, err := os.ReadFile(filepath.Join(dir, ".issue"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got := string(content); got != "issues-1\n" {
		t.Fatalf("marker content = %q, want %q", got, "issues-1\n")
	}
}

func TestEnsureIssueFile_PreservesMarker(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".issue")
	if err := os.WriteFile(path, []byte("existing\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := ensureIssueFile(dir, "existing"); err != nil {
		t.Fatalf("ensureIssueFile() error = %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got := string(content); got != "existing\n" {
		t.Fatalf("marker content = %q, want %q", got, "existing\n")
	}
}

func TestEnsureIssueFile_RejectsMismatchedMarker(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".issue")
	if err := os.WriteFile(path, []byte("issues-1\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := ensureIssueFile(dir, "issues-2"); err == nil {
		t.Fatal("ensureIssueFile() error = nil for mismatched marker")
	}
}

func TestEnsureIssueFile_WriteFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if err := ensureIssueFile(missing, "issues-1"); err == nil {
		t.Fatal("ensureIssueFile() error = nil, want write failure")
	}
}

func TestEnsureIssueFile_RejectsDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".issue"), 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	if err := ensureIssueFile(dir, "issues-1"); err == nil {
		t.Fatal("ensureIssueFile() error = nil for directory marker")
	}
}

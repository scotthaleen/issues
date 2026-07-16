package main

import (
	"errors"
	"testing"
)

func TestExecuteCleanup(t *testing.T) {
	candidates := []cleanupCandidate{{path: "/tmp/worktree", branch: "issues-1", id: "issues-1", title: "Test"}}
	removed, err := executeCleanup(
		"/repo",
		candidates,
		false,
		func(repoRoot, path string, force bool) error {
			if repoRoot != "/repo" || path != "/tmp/worktree" || force {
				t.Fatalf("removeWorktree args = %q, %q, %v", repoRoot, path, force)
			}
			return nil
		},
		func(repoRoot, branch string) error {
			if repoRoot != "/repo" || branch != "issues-1" {
				t.Fatalf("deleteBranch args = %q, %q", repoRoot, branch)
			}
			return nil
		},
	)
	if err != nil || removed != 1 {
		t.Fatalf("executeCleanup() = %d, %v, want 1, nil", removed, err)
	}
}

func TestExecuteCleanup_WorktreeFailure(t *testing.T) {
	wantErr := errors.New("remove failed")
	branchCalled := false
	removed, err := executeCleanup(
		"/repo",
		[]cleanupCandidate{{path: "/tmp/worktree", branch: "issues-1", id: "issues-1"}},
		true,
		func(string, string, bool) error { return wantErr },
		func(string, string) error {
			branchCalled = true
			return nil
		},
	)
	if !errors.Is(err, wantErr) || removed != 0 {
		t.Fatalf("executeCleanup() = %d, %v, want 0 and remove error", removed, err)
	}
	if branchCalled {
		t.Fatal("branch deletion called after worktree removal failed")
	}
}

func TestExecuteCleanup_BranchFailureContinues(t *testing.T) {
	wantErr := errors.New("delete failed")
	removeCalls := 0
	deleteCalls := 0
	candidates := []cleanupCandidate{
		{path: "/tmp/one", branch: "issues-1", id: "issues-1"},
		{path: "/tmp/two", branch: "issues-2", id: "issues-2"},
	}
	removed, err := executeCleanup(
		"/repo",
		candidates,
		false,
		func(string, string, bool) error {
			removeCalls++
			return nil
		},
		func(_ string, branch string) error {
			deleteCalls++
			if branch == "issues-1" {
				return wantErr
			}
			return nil
		},
	)
	if !errors.Is(err, wantErr) || removed != 2 {
		t.Fatalf("executeCleanup() = %d, %v, want 2 and delete error", removed, err)
	}
	if removeCalls != 2 || deleteCalls != 2 {
		t.Fatalf("calls = remove %d, delete %d, want 2 each", removeCalls, deleteCalls)
	}
}

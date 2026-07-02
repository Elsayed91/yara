package git

import "testing"

// TestGetDiffBetween_InvalidRevisionReturnsError guards against the bug where
// git errors were swallowed and reported back as an empty, successful diff.
func TestGetDiffBetween_InvalidRevisionReturnsError(t *testing.T) {
	dir := initTestRepo(t)
	if _, err := GetDiffBetween(dir, "does-not-exist", "also-not-real"); err == nil {
		t.Error("expected error for invalid revisions, got nil")
	}
}

// TestGetDiffStats_InvalidRevisionReturnsError guards against the bug where
// git errors were swallowed and reported back as zero changes.
func TestGetDiffStats_InvalidRevisionReturnsError(t *testing.T) {
	dir := initTestRepo(t)
	if _, _, _, err := GetDiffStats(dir, "does-not-exist", "also-not-real"); err == nil {
		t.Error("expected error for invalid revisions, got nil")
	}
}

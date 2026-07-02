package git

import (
	"strconv"
	"strings"
)

// GetDiffBetween returns the unified diff between two git refs.
func GetDiffBetween(workDir, fromRef, toRef string) (string, error) {
	out, err := RunGit(workDir, "diff", fromRef+".."+toRef, "--patch")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// GetDiffStats returns insertion/deletion counts between two refs.
func GetDiffStats(workDir, fromRef, toRef string) (filesChanged, insertions, deletions int, err error) {
	out, err := RunGit(workDir, "diff", fromRef+".."+toRef, "--numstat")
	if err != nil {
		return 0, 0, 0, err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}
		// Binary files show "-" for insertions/deletions
		ins, insErr := strconv.Atoi(parts[0])
		del, delErr := strconv.Atoi(parts[1])
		if insErr == nil {
			insertions += ins
		}
		if delErr == nil {
			deletions += del
		}
		filesChanged++
	}
	return filesChanged, insertions, deletions, nil
}

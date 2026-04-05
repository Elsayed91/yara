package tasks

import (
	"strings"
	"testing"
)

func TestCreateTaskSource_Markdown(t *testing.T) {
	src, err := CreateTaskSource(TaskSourceOptions{
		Type:     TaskSourceMarkdown,
		FilePath: "tasks.md",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if src.Type() != TaskSourceMarkdown {
		t.Errorf("got type %q, want %q", src.Type(), TaskSourceMarkdown)
	}
}

func TestCreateTaskSource_MarkdownFolder(t *testing.T) {
	src, err := CreateTaskSource(TaskSourceOptions{
		Type:     TaskSourceMarkdownFolder,
		FilePath: "tasks/",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if src.Type() != TaskSourceMarkdownFolder {
		t.Errorf("got type %q, want %q", src.Type(), TaskSourceMarkdownFolder)
	}
}

func TestCreateTaskSource_YAML(t *testing.T) {
	src, err := CreateTaskSource(TaskSourceOptions{
		Type:     TaskSourceYAML,
		FilePath: "tasks.yaml",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if src.Type() != TaskSourceYAML {
		t.Errorf("got type %q, want %q", src.Type(), TaskSourceYAML)
	}
}

func TestCreateTaskSource_JSON(t *testing.T) {
	src, err := CreateTaskSource(TaskSourceOptions{
		Type:     TaskSourceJSON,
		FilePath: "tasks.json",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if src.Type() != TaskSourceJSON {
		t.Errorf("got type %q, want %q", src.Type(), TaskSourceJSON)
	}
}

func TestCreateTaskSource_GitHub(t *testing.T) {
	src, err := CreateTaskSource(TaskSourceOptions{
		Type:  TaskSourceGitHub,
		Repo:  "owner/repo",
		Label: "bug",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if src.Type() != TaskSourceGitHub {
		t.Errorf("got type %q, want %q", src.Type(), TaskSourceGitHub)
	}
}

func TestCreateTaskSource_MissingFilePath(t *testing.T) {
	tests := []struct {
		name    string
		srcType TaskSourceType
	}{
		{"markdown", TaskSourceMarkdown},
		{"markdown-folder", TaskSourceMarkdownFolder},
		{"yaml", TaskSourceYAML},
		{"json", TaskSourceJSON},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CreateTaskSource(TaskSourceOptions{Type: tt.srcType})
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			want := "filePath is required for " + tt.name + " task source"
			if err.Error() != want {
				t.Errorf("got error %q, want %q", err.Error(), want)
			}
		})
	}
}

func TestCreateTaskSource_MissingRepo(t *testing.T) {
	_, err := CreateTaskSource(TaskSourceOptions{Type: TaskSourceGitHub})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	want := "repo is required for github task source"
	if err.Error() != want {
		t.Errorf("got error %q, want %q", err.Error(), want)
	}
}

func TestCreateTaskSource_InvalidRepoFormat(t *testing.T) {
	_, err := CreateTaskSource(TaskSourceOptions{
		Type: TaskSourceGitHub,
		Repo: "invalid",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "Invalid repo format") {
		t.Errorf("got error %q, want it to contain %q", err.Error(), "Invalid repo format")
	}
}

func TestCreateTaskSource_UnknownType(t *testing.T) {
	_, err := CreateTaskSource(TaskSourceOptions{Type: "unknown"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	want := "Unknown task source type: unknown"
	if err.Error() != want {
		t.Errorf("got error %q, want %q", err.Error(), want)
	}
}

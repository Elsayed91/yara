package tasks

import "fmt"

// TaskSourceOptions configures which TaskSource to create.
type TaskSourceOptions struct {
	Type     TaskSourceType
	FilePath string // File path for markdown/yaml/json sources.
	Repo     string // Repo path (owner/repo) for GitHub source.
	Label    string // Label filter for GitHub source.
}

// CreateTaskSource creates a TaskSource based on the given options.
func CreateTaskSource(opts TaskSourceOptions) (TaskSource, error) {
	switch opts.Type {
	case TaskSourceMarkdown:
		if opts.FilePath == "" {
			return nil, fmt.Errorf("filePath is required for markdown task source")
		}
		return NewMarkdownTaskSource(opts.FilePath), nil

	case TaskSourceMarkdownFolder:
		if opts.FilePath == "" {
			return nil, fmt.Errorf("filePath is required for markdown-folder task source")
		}
		return NewMarkdownFolderTaskSource(opts.FilePath), nil

	case TaskSourceYAML:
		if opts.FilePath == "" {
			return nil, fmt.Errorf("filePath is required for yaml task source")
		}
		return NewYamlTaskSource(opts.FilePath), nil

	case TaskSourceJSON:
		if opts.FilePath == "" {
			return nil, fmt.Errorf("filePath is required for json task source")
		}
		return NewJsonTaskSource(opts.FilePath), nil

	case TaskSourceGitHub:
		if opts.Repo == "" {
			return nil, fmt.Errorf("repo is required for github task source")
		}
		return NewGitHubTaskSource(opts.Repo, opts.Label)

	default:
		return nil, fmt.Errorf("unknown task source type: %s", opts.Type)
	}
}

package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/Elsayed91/yara/internal/selfupdate"
	"github.com/Elsayed91/yara/internal/ui"
	"github.com/Elsayed91/yara/internal/version"
)

// RunUpdate checks GitHub Releases for a newer yara build and, if one exists,
// downloads it and replaces the running binary in place.
func RunUpdate(_ string) error {
	current := version.VERSION

	ui.LogInfo("Checking for the latest yara release...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	rel, err := selfupdate.FetchLatest(ctx)
	if err != nil {
		return fmt.Errorf("checking latest release: %w", err)
	}

	if !selfupdate.IsNewer(current, rel.TagName) {
		ui.LogSuccess(fmt.Sprintf("yara is already up to date (%s)", current))
		return nil
	}

	ui.LogInfo(fmt.Sprintf("Updating %s → %s ...", current, rel.TagName))
	if err := selfupdate.Apply(ctx, rel); err != nil {
		return fmt.Errorf("applying update: %w", err)
	}

	ui.LogSuccess(fmt.Sprintf("Updated to %s. Run `yara --version` to confirm.", rel.TagName))
	return nil
}

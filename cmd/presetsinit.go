// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/config"
)

// PresetsInitResult is what adding the starter presets did.
type PresetsInitResult struct {
	Directory string   `json:"directory"`
	Added     []string `json:"added"`
	Different []string `json:"different"`
}

func newPresetsInitCommand() sealeye.CommandOrGroup {
	return &sealeye.Command[sealeye.None, PresetsInitResult]{
		Name:  "init",
		Short: "add the starter presets",
		Long: `add the starter presets

This writes the presets that come with groundhog into the presets directory, and creates the directory if
needed. It never overwrites a file. It names those of yours that differ from the ones that come with
groundhog; to get one of those back, rename yours and run this again.

Jobs only use the files in the directory, so change them as you like.`,
		Examples: []string{"presets init"},
		Run: func(_ context.Context, streams *sealeye.IO, _ sealeye.None) (PresetsInitResult, error) {
			return initPresets(streams)
		},
	}
}

func initPresets(streams *sealeye.IO) (PresetsInitResult, error) {
	settings, err := config.Load(streams.Files, streams.Getenv)
	if err != nil {
		return PresetsInitResult{}, err
	}

	result, err := settings.InitPresets(streams.Files)
	if err != nil {
		return PresetsInitResult{}, err
	}

	// Empty lists, because nil would be null in JSON.
	return PresetsInitResult{
		Directory: settings.PresetsDir,
		Added:     append([]string{}, result.Added...),
		Different: append([]string{}, result.Different...),
	}, nil
}

// WriteText says which files were added, and which of the user's differ.
func (r PresetsInitResult) WriteText(w io.Writer) error {
	var text strings.Builder

	directory := printable(r.Directory)

	if len(r.Added) > 0 {
		fmt.Fprintf(&text, "Added %s to %s\n", strings.Join(r.Added, ", "), directory)
	}

	for _, name := range r.Different {
		fmt.Fprintf(&text, "Kept your %s, which differs from the one that comes with groundhog\n", name)
	}

	if text.Len() == 0 {
		fmt.Fprintf(&text, "Nothing to add; %s has all the starter presets\n", directory)
	}

	if _, err := io.WriteString(w, text.String()); err != nil {
		return fmt.Errorf("printing what was added: %w", err)
	}

	return nil
}

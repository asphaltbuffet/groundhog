// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/config"
)

// PresetsResult is every material preset the user has.
type PresetsResult struct {
	Directory string         `json:"directory"`
	Presets   []Preset       `json:"presets"`
	Broken    []BrokenPreset `json:"broken"`
}

// Preset is a material preset that a job can use.
type Preset struct {
	Name        string   `json:"name"`
	Tool        string   `json:"tool"`
	Force       int      `json:"force"`
	Speed       int      `json:"speed_cm_s"`
	Depth       *int     `json:"depth"`      // nil if the tool has none
	Overcut     *float64 `json:"overcut_mm"` // nil if the tool has none
	Repeat      int      `json:"repeat"`
	Description string   `json:"description"`
}

// BrokenPreset is a preset file that no job can use, and why.
type BrokenPreset struct {
	File     string   `json:"file"`
	Problems []string `json:"problems"`
}

func newPresetsCommand() sealeye.CommandOrGroup {
	const list = "list"

	return &sealeye.Group{
		Name:  "presets",
		Short: "list your material presets",
		Long: `list your material presets

A material preset is a file such as vinyl.toml in the presets directory. Its name has only lowercase
letters, digits and hyphens. It can set:

  tool         "autoblade" or "pen"
  force        1 to 33
  speed        1 to 30, in cm/s
  depth        0 to 10, for the AutoBlade only
  overcut      0 to 0.9 mm in steps of 0.1, for the AutoBlade only (optional)
  repeat       1 to 10 (optional)
  description  any text (optional)

The presets directory is presets in groundhog's config folder, unless presets_dir in the config.toml there
names another one. The config folder is $XDG_CONFIG_HOME/groundhog, or ~/.config/groundhog if that variable
isn't set. Files that can't be used are listed with the reason.

'presets init' adds the presets that come with groundhog.`,
		Default: list,
		Commands: sealeye.Commands{
			&sealeye.Command[sealeye.None, PresetsResult]{
				Name:     list,
				Short:    "list your material presets",
				Examples: []string{"presets", "presets --json"},
				Run: func(_ context.Context, streams *sealeye.IO, _ sealeye.None) (PresetsResult, error) {
					return listPresets(streams)
				},
			},
			newPresetsInitCommand(),
		},
	}
}

func listPresets(streams *sealeye.IO) (PresetsResult, error) {
	settings, err := config.Load(streams.Files, streams.Getenv)
	if err != nil {
		return PresetsResult{}, err
	}

	presets, broken, err := settings.Presets(streams.Files)
	if err != nil {
		return PresetsResult{}, err
	}

	// Empty lists, because nil would be null in JSON.
	result := PresetsResult{Directory: settings.PresetsDir, Presets: []Preset{}, Broken: []BrokenPreset{}}

	for _, preset := range presets {
		result.Presets = append(result.Presets, newPreset(preset))
	}

	for _, b := range broken {
		result.Broken = append(result.Broken, BrokenPreset(b))
	}

	return result, nil
}

// findPreset returns the preset that a job asks for.
func findPreset(files config.Files, settings config.Config, name string) (config.Preset, error) {
	presets, broken, err := settings.Presets(files)
	if err != nil {
		return config.Preset{}, err
	}

	names := make([]string, 0, len(presets))

	for _, preset := range presets {
		if preset.Name == name {
			return preset, nil
		}

		names = append(names, preset.Name)
	}

	for _, b := range broken {
		if b.Name() == name {
			return config.Preset{}, fmt.Errorf(
				"the preset %q can't be used: %s", name, printable(strings.Join(b.Problems, "; ")),
			)
		}
	}

	switch {
	case len(names) > 0:
		return config.Preset{}, fmt.Errorf("there is no preset %q; you have %s", name, strings.Join(names, ", "))
	case len(broken) > 0:
		return config.Preset{}, fmt.Errorf(
			"there is no preset %q, and none of the others can be used; 'groundhog presets' says why", name,
		)
	default:
		return config.Preset{}, fmt.Errorf(
			"there are no presets in %s; 'groundhog presets init' adds the starter presets",
			printable(settings.PresetsDir),
		)
	}
}

func newPreset(p config.Preset) Preset {
	preset := Preset{
		Name: p.Name, Tool: p.Tool, Force: p.Force, Speed: p.Speed, Repeat: p.Repeat, Description: p.Description,
	}

	if p.HasBlade() {
		preset.Depth = new(p.Depth)
		preset.Overcut = new(p.OvercutMM())
	}

	return preset
}

// WriteText prints a table of the presets, and then the broken ones.
func (r PresetsResult) WriteText(w io.Writer) error {
	if len(r.Presets) > 0 {
		if err := r.writeTable(w); err != nil {
			return fmt.Errorf("printing the presets: %w", err)
		}
	}

	paint := sealeye.Paint(w)

	var text strings.Builder

	switch {
	case len(r.Broken) > 0 && len(r.Presets) > 0:
		text.WriteString("\n")
	case len(r.Broken) == 0 && len(r.Presets) == 0:
		fmt.Fprintf(&text, "No presets in %s\n", printable(r.Directory))
	}

	for i, b := range r.Broken {
		if i == 0 {
			fmt.Fprintln(&text, paint(sealeye.RoleHeading, "Broken presets"))
		}

		reason := printable(strings.Join(b.Problems, "; "))
		fmt.Fprintf(&text, "  %s: %s\n", paint(sealeye.RoleError, printable(b.File)), reason)
	}

	if _, err := io.WriteString(w, text.String()); err != nil {
		return fmt.Errorf("printing the presets: %w", err)
	}

	return nil
}

func (r PresetsResult) writeTable(w io.Writer) error {
	const none = "-"

	table := sealeye.NewTable(w, "NAME", "TOOL", "FORCE", "SPEED", "DEPTH", "OVERCUT", "REPEAT", "DESCRIPTION")

	for _, p := range r.Presets {
		depth, overcut := none, none
		if p.Depth != nil {
			depth = strconv.Itoa(*p.Depth)
		}

		if p.Overcut != nil {
			overcut = fmt.Sprintf("%.1f mm", *p.Overcut)
		}

		table.Row(
			p.Name, p.Tool, strconv.Itoa(p.Force), fmt.Sprintf("%d cm/s", p.Speed),
			depth, overcut, strconv.Itoa(p.Repeat), printable(p.Description),
		)
	}

	return table.Flush()
}

// printable replaces control characters in a user's file, which could change the terminal. Unlike
// escape, it leaves other text as the user wrote it.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, text)
}

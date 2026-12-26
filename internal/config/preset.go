// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The tools a preset can name.
const (
	ToolAutoBlade = "autoblade"
	ToolPen       = "pen"
)

// The limits of the settings that any tool has, in presets and on the command line alike. Force is the
// cutter's own number.
const (
	MinForce  = 1
	MaxForce  = 33
	MinSpeed  = 1 // cm/s
	MaxSpeed  = 30
	MinRepeat = 1
	MaxRepeat = 10
)

// The limits of the settings that only a blade has.
const (
	minDepth, maxDepth = 0, 10
	maxOvercut         = 9 // tenths of a millimeter
)

const presetSuffix = ".toml"

// Preset is a material preset: named settings for using a tool on a material.
type Preset struct {
	Name        string
	Tool        string
	Force       int
	Speed       int // cm/s
	Depth       int // 0 if the tool has no blade
	Overcut     int // tenths of a millimeter; 0 if the tool has no blade
	Repeat      int
	Description string
}

// HasBlade reports whether depth and overcut apply to the preset.
func (p Preset) HasBlade() bool { return p.Tool == ToolAutoBlade }

// OvercutMM returns the overcut in millimeters.
func (p Preset) OvercutMM() float64 { return float64(p.Overcut) / tenthsPerMM }

// BrokenPreset is a preset file that can't be used.
type BrokenPreset struct {
	File     string // without its directory
	Problems []string
}

// Name returns the name that the preset would have.
func (b BrokenPreset) Name() string { return strings.TrimSuffix(b.File, presetSuffix) }

// Presets reads every preset in the presets directory, in order of name. There are none if the
// directory doesn't exist. A broken preset doesn't affect the others.
func (c Config) Presets(files Files) ([]Preset, []BrokenPreset, error) {
	names, err := listDir(files, c.PresetsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}

	if err != nil {
		return nil, nil, fmt.Errorf("listing the presets: %w", err)
	}

	var (
		presets []Preset
		broken  []BrokenPreset
	)

	for _, name := range names {
		path := filepath.Join(c.PresetsDir, name)
		if !isPresetFile(files, path) {
			continue
		}

		preset, problems := readPreset(files, path)
		if len(problems) > 0 {
			broken = append(broken, BrokenPreset{File: name, Problems: problems})
		} else {
			presets = append(presets, preset)
		}
	}

	slices.SortFunc(presets, func(a, b Preset) int { return cmp.Compare(a.Name, b.Name) })

	return presets, broken, nil
}

// listDir returns the names in a directory, in order.
func listDir(files Files, path string) ([]string, error) {
	file, err := files.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}

	dir, ok := file.(fs.ReadDirFile)
	if !ok || !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", path)
	}

	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	slices.Sort(names)

	return names, nil
}

// isPresetFile reports whether a path is meant to be a preset. Editors make hidden files beside the one
// being edited.
func isPresetFile(files Files, path string) bool {
	name := filepath.Base(path)
	if filepath.Ext(name) != presetSuffix || strings.HasPrefix(name, ".") {
		return false
	}

	// Stat follows links, which a directory entry doesn't. A file that can't be checked can't be read
	// either, and reading it gives the reason.
	info, err := files.Stat(path)

	return err != nil || info.Mode().IsRegular() // opening a pipe would wait forever
}

// readPreset returns a preset, or everything that is wrong with it.
func readPreset(files Files, path string) (Preset, []string) {
	name := strings.TrimSuffix(filepath.Base(path), presetSuffix)
	if !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(name) {
		return Preset{}, []string{"the name may only have lowercase letters, digits and hyphens"}
	}

	text, err := readFile(files, path)
	if err != nil {
		return Preset{}, []string{err.Error()}
	}

	t, err := parse(text)
	if err != nil {
		return Preset{}, []string{err.Error()}
	}

	description, _ := t.text("description")

	preset := Preset{
		Name:        name,
		Tool:        takeTool(t),
		Force:       t.required("force", MinForce, MaxForce),
		Speed:       t.required("speed", MinSpeed, MaxSpeed),
		Repeat:      t.integer("repeat", MinRepeat, MaxRepeat, 1),
		Description: description,
	}
	takeBladeSettings(t, &preset)

	return preset, t.finish()
}

// takeTool takes the name of a tool, which is empty if it can't be used.
func takeTool(t *table) string {
	if !t.has("tool") {
		t.problemf("tool is missing")

		return ""
	}

	tool, ok := t.text("tool")

	switch {
	case !ok: // text has reported it
	case tool == ToolAutoBlade, tool == ToolPen:
		return tool
	case strings.HasPrefix(tool, "rotary"):
		t.problemf("the rotary blade is not supported yet")
	default:
		t.problemf("tool must be %q or %q, not %q", ToolAutoBlade, ToolPen, tool)
	}

	return ""
}

// takeBladeSettings takes the settings that only a blade has.
func takeBladeSettings(t *table, preset *Preset) {
	const depth, overcut = "depth", "overcut"

	switch preset.Tool {
	case ToolAutoBlade:
		if !t.has(depth) {
			t.problemf("depth is missing; the AutoBlade needs one")
		}

		preset.Depth = t.integer(depth, minDepth, maxDepth, 0)
		preset.Overcut = t.tenths(overcut, maxOvercut)
	case ToolPen:
		for _, key := range []string{depth, overcut} {
			if _, ok := t.take(key); ok {
				t.problemf("%s doesn't apply to a pen", key)
			}
		}
	default: // without a tool, there is no telling whether they apply
		t.take(depth)
		t.take(overcut)
	}
}

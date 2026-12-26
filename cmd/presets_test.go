// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"encoding/json"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	configFile = "/home/me/.config/groundhog/config.toml"
	presetsDir = "/home/me/.config/groundhog/presets/"

	penPreset   = "tool = 'pen'\nforce = 10\nspeed = 12\ndescription = 'Gel pen on paper'\n"
	vinylPreset = "tool = 'autoblade'\nforce = 14\nspeed = 5\ndepth = 1\novercut = 0.3\nrepeat = 2\n"
)

func TestPresets(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "presets", sealeyetest.NewFiles(map[string]string{
		presetsDir + "vinyl.toml": vinylPreset,
		presetsDir + "pen.toml":   penPreset,
	}))

	assert.Equal(t, 0, got.Code)
	assert.Empty(t, got.Stderr)
	assert.Equal(t, `NAME   TOOL       FORCE  SPEED    DEPTH  OVERCUT  REPEAT  DESCRIPTION
pen    pen        10     12 cm/s  -      -        1       Gel pen on paper
vinyl  autoblade  14     5 cm/s   1      0.3 mm   2
`, got.Stdout)
}

// presetsJSON is the JSON output, written out here so that a change to it fails a test.
type presetsJSON struct {
	Directory string `json:"directory"`
	Presets   []struct {
		Name    string   `json:"name"`
		Depth   *int     `json:"depth"`
		Overcut *float64 `json:"overcut_mm"`
		Repeat  int      `json:"repeat"`
	} `json:"presets"`
	Broken []struct {
		File     string   `json:"file"`
		Problems []string `json:"problems"`
	} `json:"broken"`
}

// list runs the command for the given files and reads its JSON output.
func list(t *testing.T, files map[string]string) presetsJSON {
	t.Helper()

	got := runWithFiles(t, "presets --json", sealeyetest.NewFiles(files))
	require.Equal(t, 0, got.Code, got.Stderr)

	var result presetsJSON

	require.NoError(t, json.Unmarshal([]byte(got.Stdout), &result))

	return result
}

func TestPresetsJSON(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "presets --json", sealeyetest.NewFiles(map[string]string{
		presetsDir + "vinyl.toml": vinylPreset,
		presetsDir + "pen.toml":   penPreset,
		presetsDir + "bad.toml":   "tool = 'pen'\nforce = 10\n",
	}))

	assert.Equal(t, 0, got.Code)
	assert.JSONEq(t, `{
		"directory": "/home/me/.config/groundhog/presets",
		"presets": [
			{
				"name": "pen", "tool": "pen", "force": 10, "speed_cm_s": 12, "depth": null, "overcut_mm": null,
				"repeat": 1, "description": "Gel pen on paper"
			},
			{
				"name": "vinyl", "tool": "autoblade", "force": 14, "speed_cm_s": 5, "depth": 1, "overcut_mm": 0.3,
				"repeat": 2, "description": ""
			}
		],
		"broken": [{"file": "bad.toml", "problems": ["speed is missing"]}]
	}`, got.Stdout)
}

func TestBrokenPresets(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "presets", sealeyetest.NewFiles(map[string]string{
		presetsDir + "pen.toml":    penPreset,
		presetsDir + "typo.toml":   "tool = 'pen'\nforce = 34\nspeed = 5\ncolor = 'red'\n",
		presetsDir + "broken.toml": "tool = \n",
	}))

	assert.Equal(t, 0, got.Code)
	assert.Contains(t, got.Stdout, "\npen   pen ")
	assert.Contains(t, got.Stdout, "\nBroken presets\n  broken.toml: line 1")
	assert.Contains(t, got.Stdout, "\n  typo.toml: force must be from 1 to 33, not 34; unknown key \"color\"\n")
}

func TestPresetFieldRules(t *testing.T) {
	t.Parallel()

	const (
		blade = "tool = 'autoblade'\n"
		pen   = "tool = 'pen'\n"
		basic = "force = 10\nspeed = 5\n"
	)

	tests := map[string]struct {
		text string
		want []string // the problems; none if the preset is fine
	}{
		"lowest values":        {blade + "force = 1\nspeed = 1\ndepth = 0\novercut = 0.0\nrepeat = 1", nil},
		"highest values":       {blade + "force = 33\nspeed = 30\ndepth = 10\novercut = 0.9\nrepeat = 10", nil},
		"overcut of integer 0": {blade + basic + "depth = 1\novercut = 0", nil},
		"overcut of 0.7":       {blade + basic + "depth = 1\novercut = 0.7", nil}, // 0.7 * 10 isn't exactly 7

		"empty":          {"", []string{"tool is missing", "force is missing", "speed is missing"}},
		"no depth":       {blade + basic, []string{"depth is missing; the AutoBlade needs one"}},
		"force too low":  {pen + "force = 0\nspeed = 5", []string{"force must be from 1 to 33, not 0"}},
		"force too high": {pen + "force = 34\nspeed = 5", []string{"force must be from 1 to 33, not 34"}},
		"speed too low":  {pen + "force = 5\nspeed = 0", []string{"speed must be from 1 to 30, not 0"}},
		"speed too high": {pen + "force = 5\nspeed = 31", []string{"speed must be from 1 to 30, not 31"}},
		"depth too low":  {blade + basic + "depth = -1", []string{"depth must be from 0 to 10, not -1"}},
		"depth too high": {blade + basic + "depth = 11", []string{"depth must be from 0 to 10, not 11"}},
		"repeat too low": {pen + basic + "repeat = 0", []string{"repeat must be from 1 to 10, not 0"}},
		"repeat too high": {
			pen + basic + "repeat = 11", []string{"repeat must be from 1 to 10, not 11"},
		},
		"fraction": {
			pen + "force = 12.5\nspeed = 5.0", []string{"force must be a whole number", "speed must be a whole number"},
		},
		"number as text": {pen + "force = '12'\nspeed = 5", []string{"force must be a whole number"}},
		"overcut too low": {
			blade + basic + "depth = 1\novercut = -0.1", []string{"overcut must be from 0 to 0.9 mm, not -0.1"},
		},
		"overcut too high": {
			blade + basic + "depth = 1\novercut = 1", []string{"overcut must be from 0 to 0.9 mm, not 1"},
		},
		"overcut between steps": {
			blade + basic + "depth = 1\novercut = 0.25", []string{"overcut must be in steps of 0.1 mm, not 0.25"},
		},
		"overcut that isn't a number": {
			blade + basic + "depth = 1\novercut = nan", []string{"overcut must be from 0 to 0.9 mm, not NaN"},
		},
		"overcut as text": {
			blade + basic + "depth = 1\novercut = '0.1'", []string{"overcut must be a number"},
		},
		"blade settings for a pen": {
			pen + basic + "depth = 1\novercut = 0",
			[]string{"depth doesn't apply to a pen", "overcut doesn't apply to a pen"},
		},
		"unknown keys": {
			pen + basic + "sped = 1\nForce = 2\n[more]\nx = 1",
			[]string{`unknown key "Force"`, `unknown key "more"`, `unknown key "sped"`},
		},
		"rotary blade": {
			"tool = 'rotary'\n" + basic + "depth = 1", []string{"the rotary blade is not supported yet"},
		},
		"another name for the rotary blade": {
			"tool = 'rotary-blade'\n" + basic, []string{"the rotary blade is not supported yet"},
		},
		"unknown tool": {
			"tool = 'Pen'\n" + basic, []string{`tool must be "autoblade" or "pen", not "Pen"`},
		},
		"tool as a number":        {"tool = 1\n" + basic, []string{"tool must be text"}},
		"description as a number": {pen + basic + "description = 1", []string{"description must be text"}},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := list(
				t,
				map[string]string{presetsDir + "good.toml": penPreset, presetsDir + "tested.toml": test.text},
			)

			names := []string{}
			for _, preset := range got.Presets {
				names = append(names, preset.Name)
			}

			if test.want == nil {
				assert.Empty(t, got.Broken)
				assert.Equal(t, []string{"good", "tested"}, names)

				return
			}

			assert.Equal(t, []string{"good"}, names)
			require.Len(t, got.Broken, 1)
			assert.Equal(t, "tested.toml", got.Broken[0].File)
			assert.Equal(t, test.want, got.Broken[0].Problems)
		})
	}
}

func TestPresetDefaults(t *testing.T) {
	t.Parallel()

	got := list(t, map[string]string{
		presetsDir + "vinyl.toml": "tool = 'autoblade'\nforce = 14\nspeed = 5\ndepth = 0\n",
	})

	require.Len(t, got.Presets, 1)
	assert.Equal(t, new(0), got.Presets[0].Depth)
	assert.Equal(t, new(0.0), got.Presets[0].Overcut)
	assert.Equal(t, 1, got.Presets[0].Repeat)
}

func TestPresetNames(t *testing.T) {
	t.Parallel()

	got := list(t, map[string]string{
		presetsDir + "kiss-cut-2.toml":  penPreset,
		presetsDir + "Vinyl.toml":       penPreset,
		presetsDir + "my_pen.toml":      penPreset,
		presetsDir + "notes.txt":        "ignored",
		presetsDir + "pen.toml.bak":     "ignored",
		presetsDir + ".pen.toml":        "ignored, as editors make such files",
		presetsDir + "old/pen.toml":     "ignored",
		presetsDir + "folder.toml/pen":  "ignored",
		presetsDir + "folder.toml/pen2": "ignored",
	})

	require.Len(t, got.Presets, 1)
	assert.Equal(t, "kiss-cut-2", got.Presets[0].Name)

	files := map[string][]string{}
	for _, broken := range got.Broken {
		files[broken.File] = broken.Problems
	}

	want := []string{"the name may only have lowercase letters, digits and hyphens"}
	assert.Equal(t, map[string][]string{"Vinyl.toml": want, "my_pen.toml": want}, files)
}

// A preset may come from someone else, and control characters could change the user's terminal.
func TestPresetTextIsSafeToPrint(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "presets", sealeyetest.NewFiles(map[string]string{
		presetsDir + "pen.toml": penPreset,
		presetsDir + "red.toml": `tool = 'pen'
force = 1
speed = 1
description = "\u001b[31mred"
`,
	}))

	assert.Contains(t, got.Stdout, "red")
	assert.NotContains(t, got.Stdout, "\x1b")
}

func TestNoPresets(t *testing.T) {
	t.Parallel()

	tests := map[string]map[string]string{
		"no directory":    {},
		"empty directory": {presetsDir + "notes.txt": "ignored"},
	}

	for name, files := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := runWithFiles(t, "presets", sealeyetest.NewFiles(files))

			assert.Equal(t, 0, got.Code)
			assert.Equal(t, "No presets in /home/me/.config/groundhog/presets\n", got.Stdout)

			result := list(t, files)
			assert.NotNil(t, result.Presets)
			assert.NotNil(t, result.Broken)
		})
	}
}

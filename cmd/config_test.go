// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
)

func TestPresetsDirectory(t *testing.T) {
	t.Parallel()

	const xdg = "/xdg/groundhog/config.toml"

	tests := map[string]struct {
		file, text string // the main config
		env        string // XDG_CONFIG_HOME
		want       string // the presets directory
	}{
		"default":           {configFile, "", "", "/home/me/.config/groundhog/presets"},
		"absolute":          {configFile, "presets_dir = '/srv/presets'", "", "/srv/presets"},
		"relative":          {configFile, "presets_dir = 'mine/cut'", "", "/home/me/.config/groundhog/mine/cut"},
		"relative, upward":  {configFile, "presets_dir = '../cut'", "", "/home/me/.config/cut"},
		"in home":           {configFile, "presets_dir = '~/cut'", "", "/home/me/cut"},
		"home itself":       {configFile, "presets_dir = '~'", "", "/home/me"},
		"XDG default":       {xdg, "", "/xdg", "/xdg/groundhog/presets"},
		"XDG, relative":     {xdg, "presets_dir = 'cut'", "/xdg", "/xdg/groundhog/cut"},
		"XDG, in home":      {xdg, "presets_dir = '~/cut'", "/xdg", "/home/me/cut"},
		"XDG isn't a path":  {configFile, "presets_dir = 'cut'", "xdg", "/home/me/.config/groundhog/cut"},
		"with a usual mat":  {configFile, "mat = '12x12'", "", "/home/me/.config/groundhog/presets"},
		"with a larger mat": {configFile, "mat = '24x24'", "", "/home/me/.config/groundhog/presets"},
		"without a mat":     {configFile, "mat = 'none'", "", "/home/me/.config/groundhog/presets"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			files := sealeyetest.NewFiles(map[string]string{test.file: test.text, test.want + "/pen.toml": penPreset})
			before := files.Paths()

			got := runWithFiles(t, "presets", files, sealeyetest.Env("XDG_CONFIG_HOME", test.env))

			assert.Equal(t, 0, got.Code, got.Stderr)
			assert.Contains(t, got.Stdout, "Gel pen on paper")

			// The config belongs to the user.
			text, _ := files.Read(test.file)
			assert.Equal(t, test.text, text)
			assert.Equal(t, before, files.Paths())
		})
	}
}

// A missing config is fine, and groundhog doesn't make one.
func TestNoConfig(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(nil)

	assert.Equal(t, 0, runWithFiles(t, "presets", files).Code)
	assert.Empty(t, files.Paths())
}

func TestInvalidConfig(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ text, want string }{
		"not TOML":                 {"presets_dir =", "line 1"},
		"unknown key":              {"preset_dir = 'cut'", `unknown key "preset_dir"`},
		"directory isn't text":     {"presets_dir = 1", "presets_dir must be text"},
		"empty directory":          {"presets_dir = ''", "presets_dir is empty"},
		"another user's directory": {"presets_dir = '~you/cut'", `presets_dir can only use "~" for your own home`},
		"unknown mat":              {"mat = '12 x 12'", `mat must be 12x12, 12x24, 24x24 or none, not "12 x 12"`},
		"empty mat":                {"mat = ''", `mat must be 12x12, 12x24, 24x24 or none, not ""`},
		"mat isn't text":           {"mat = 12", "mat must be text"},
		"two problems":             {"presets_dir = 1\nmat = 12", "presets_dir must be text; mat must be text"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := runWithFiles(t, "presets", sealeyetest.NewFiles(map[string]string{
				configFile:              test.text,
				presetsDir + "pen.toml": penPreset,
			}))

			assert.Equal(t, 1, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Contains(t, got.Stderr, configFile+": ")
			assert.Contains(t, got.Stderr, test.want)
		})
	}
}

func TestPresetsDirectoryIsAFile(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "presets", sealeyetest.NewFiles(map[string]string{
		configFile: "presets_dir = '/srv/presets'", "/srv/presets": "",
	}))

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "/srv/presets is not a directory")
}

func TestNoHome(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "presets", sealeyetest.NewFiles(nil), sealeyetest.Env("HOME", ""))

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "set HOME")
}

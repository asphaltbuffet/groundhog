// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"maps"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

const usualMat = "mat = '12x12'\n"

// dryRun runs a command line for a user with a pen preset, a vinyl preset and a usual mat.
func dryRun(t *testing.T, line string) sealeyetest.Result {
	t.Helper()

	return runWithFiles(t, line, sealeyetest.NewFiles(map[string]string{
		configFile:                usualMat,
		presetsDir + "gel.toml":   penPreset,
		presetsDir + "vinyl.toml": vinylPreset,
	}))
}

func TestTestDrawDryRun(t *testing.T) {
	t.Parallel()

	got := dryRun(t, "test draw --preset gel --dry-run")

	assert.Equal(t, 0, got.Code)
	assert.Empty(t, got.Stderr)

	// The square is 40 mm around. A circle would add 18.85 mm, and straight lines within 0.02 mm of
	// one are slightly shorter.
	assert.Equal(t, `Pass 1        2 shapes, 58.8 mm of lines
  Preset      gel
  Tool        pen in holder 1
  Force       10
  Speed       12 cm/s
  Repeat      1
Mat           12x12
Offset        0 mm across, 0 mm down
Size          10 x 10 mm

The job starts from the cutter's current origin, which groundhog can't check. Unload and reload the mat if
the last job didn't finish cleanly, or if you aren't sure.
`, got.Stdout)
}

func TestTestDrawJSON(t *testing.T) {
	t.Parallel()

	got := dryRun(t, "test draw -p gel -n --json")

	assert.Equal(t, 0, got.Code)
	assert.JSONEq(t, `{
		"passes": [{
			"preset": "gel", "tool": "pen", "holder": 1, "force": 10, "speed_cm_s": 12, "repeat": 1,
			"shapes": 2, "length_mm": 58.81
		}],
		"mat": "12x12",
		"offset_mm": {"across": 0, "down": 0},
		"size_mm": {"width": 10, "height": 10},
		"starting_position": "The job starts from the cutter's current origin, which groundhog can't check. Unload and reload the mat if the last job didn't finish cleanly, or if you aren't sure.",
		"warnings": []
	}`, got.Stdout)
}

func TestTestDrawPreset(t *testing.T) {
	t.Parallel()

	broken := map[string]string{
		presetsDir + "bad.toml":   "tool = 'pen'\nforce = 34\ncolor = 1\n",
		presetsDir + "Upper.toml": penPreset,
	}
	some := map[string]string{
		presetsDir + "gel.toml": penPreset, presetsDir + "vinyl.toml": vinylPreset,
		presetsDir + "bad.toml": broken[presetsDir+"bad.toml"], presetsDir + "Upper.toml": penPreset,
	}

	tests := map[string]struct {
		presets map[string]string
		args    string
		want    string // the error
	}{
		"unknown":       {some, "-p pencil", `there is no preset "pencil"; you have gel, vinyl`},
		"another case":  {some, "-p Gel", `there is no preset "Gel"; you have gel, vinyl`},
		"with a suffix": {some, "-p gel.toml", `there is no preset "gel.toml"; you have gel, vinyl`},
		"for a blade":   {some, "-p vinyl", `the preset "vinyl" is for a blade; a test drawing needs one for a pen`},
		"broken": {
			some,
			"-p bad",
			`the preset "bad" can't be used: force must be from 1 to 33, not 34; speed is missing; unknown key "color"`,
		},
		"broken, forced": {some, "-p bad --force 3 --speed 3", `the preset "bad" can't be used: force must`},
		"invalid name":   {some, "-p Upper", `the preset "Upper" can't be used: the name may only`},
		"none": {
			nil,
			"-p gel",
			"there are no presets in /home/me/.config/groundhog/presets; 'groundhog presets --help' says how to add one",
		},
		"only broken ones": {
			broken,
			"-p gel",
			`there is no preset "gel", and none of the others can be used; 'groundhog presets' says why`,
		},
		"no preset":    {some, "", "--preset"},
		"empty preset": {some, "--preset=", "--preset"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{configFile: usualMat}
			maps.Copy(files, test.presets)

			got := runWithFiles(t, "test draw --dry-run "+test.args, sealeyetest.NewFiles(files))

			assert.NotEqual(t, 0, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Contains(t, got.Stderr, test.want)
		})
	}
}

// A broken preset stops only the jobs that use it.
func TestTestDrawBesideBrokenPreset(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "test draw -p gel --dry-run", sealeyetest.NewFiles(map[string]string{
		configFile: usualMat, presetsDir + "gel.toml": penPreset, presetsDir + "bad.toml": "tool =",
	}))

	assert.Equal(t, 0, got.Code, got.Stderr)
}

func TestTestDrawOverrides(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ args, want string }{
		"lowest":   {"--force 1 --speed 1 --repeat 1", "Force       1\n  Speed       1 cm/s\n  Repeat      1\n"},
		"highest":  {"--force 33 --speed 30 --repeat 10", "Force       33\n  Speed       30 cm/s\n  Repeat      10\n"},
		"only one": {"--speed 5", "Force       10\n  Speed       5 cm/s\n  Repeat      1\n"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := dryRun(t, "test draw -p gel --dry-run "+test.args)

			assert.Equal(t, 0, got.Code, got.Stderr)
			assert.Contains(t, got.Stdout, test.want)
		})
	}
}

func TestTestDrawBadOverrides(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ args, want string }{
		"force too low":   {"--force 0", "must be between 1 and 33"},
		"force too high":  {"--force 34", "must be between 1 and 33"},
		"speed too low":   {"--speed 0", "must be between 1 and 30"},
		"speed too high":  {"--speed 31", "must be between 1 and 30"},
		"repeat too low":  {"--repeat 0", "must be between 1 and 10"},
		"repeat too high": {"--repeat 11", "must be between 1 and 10"},
		"fraction":        {"--force 12.5", "--force"},
		"not a number":    {"--speed fast", "--speed"},
		"empty":           {"--repeat=", "--repeat"},
		"depth":           {"--depth 1", "--depth"}, // a pen has none
		"overcut":         {"--overcut 0.1", "--overcut"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := dryRun(t, "test draw -p gel --dry-run "+test.args)

			assert.Equal(t, 2, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Contains(t, got.Stderr, test.want)
		})
	}
}

func TestTestDrawMat(t *testing.T) {
	t.Parallel()

	const noMat = `no mat given; use --mat 12x12, or put mat = "12x12" in /home/me/.config/groundhog/config.toml`

	tests := map[string]struct {
		config, args string
		want         string // the error; none if the job is fine
	}{
		"from the config":        {"mat = '12x12'", "", ""},
		"from the flag":          {"", "--mat 12x12", ""},
		"flag before the config": {"mat = '24x24'", "--mat 12x12", ""},
		"neither":                {"", "", noMat},
		"larger, in the config": {
			"mat = '12x24'",
			"",
			`the mat "12x24" isn't supported yet; groundhog only supports 12x12`,
		},
		"larger, over a good one": {
			"mat = '12x12'", "--mat 24x24", `the mat "24x24" isn't supported yet; groundhog only supports 12x12`,
		},
		"none":      {"", "--mat none", "jobs without a mat aren't supported yet; groundhog only supports 12x12"},
		"not a mat": {"", "--mat 12", `there is no mat "12"; groundhog only supports 12x12`},
		"empty":     {"mat = '12x12'", "--mat=", "must not be empty"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := runWithFiles(t, "test draw -p gel --dry-run "+test.args, sealeyetest.NewFiles(map[string]string{
				configFile: test.config, presetsDir + "gel.toml": penPreset,
			}))

			if test.want == "" {
				assert.Equal(t, 0, got.Code, got.Stderr)
				assert.Contains(t, got.Stdout, "\nMat           12x12\n")

				return
			}

			assert.NotEqual(t, 0, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Contains(t, got.Stderr, test.want)
		})
	}
}

func TestTestDrawOffset(t *testing.T) {
	t.Parallel()

	got := dryRun(t, "test draw -p gel --dry-run --offset 20.25,100")

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\nOffset        20.25 mm across, 100 mm down\nSize          10 x 10 mm\n")
}

// Zero has a sign in floating point, which means nothing here.
func TestTestDrawNegativeZeroOffset(t *testing.T) {
	t.Parallel()

	got := dryRun(t, "test draw -p gel --dry-run --offset=-0,-0")

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\nOffset        0 mm across, 0 mm down\n")
}

func TestTestDrawDryRunLeavesTheCutterAlone(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	host := hostWith(fake)

	got := runWithHost(t, host, "test draw -p gel --dry-run", sealeyetest.NewFiles(map[string]string{
		configFile: usualMat, presetsDir + "gel.toml": penPreset,
	}))

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Empty(t, host.opened)
	assert.Empty(t, fake.Sent)
}

func TestTestDrawBadOffset(t *testing.T) {
	t.Parallel()

	for _, offset := range []string{"5", "5,", ",5", "5,5,5", "a,b", "5mm,5mm", "nan,0", "0,inf", "1e999,0", "'5, 5'", ""} {
		t.Run(offset, func(t *testing.T) {
			t.Parallel()

			got := dryRun(t, "test draw -p gel --dry-run --offset="+offset)

			assert.Equal(t, 2, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Contains(t, got.Stderr, "must be two numbers of millimeters, such as 20,35.5")
		})
	}
}

// The cutting area of the 12x12 mat is 304.8 mm each way, and the test shape is 10 mm.
func TestTestDrawFit(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		offset string
		want   string // the error; none if the job fits
	}{
		"top-left":            {"0,0", ""},
		"at the right edge":   {"294.8,0", ""},
		"at the bottom edge":  {"0,294.8", ""},
		"in the last corner":  {"294.8,294.8", ""},
		"past the right edge": {"294.81,0", "the job covers 294.81 to 304.81 mm across and 0 to 10 mm down"},
		"past the bottom":     {"0,294.81", "the job covers 0 to 10 mm across and 294.81 to 304.81 mm down"},
		"past the left edge":  {"-0.01,0", "the job covers -0.01 to 9.99 mm across"},
		"past the top":        {"0,-0.01", "-0.01 to 9.99 mm down"},
		"barely past":         {"294.80001,0", "294.80001 to 304.80001 mm across"},
		"far away":            {"1e300,0", "the job covers 1e+300 to 1e+300 mm across"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := dryRun(t, "test draw -p gel --dry-run --offset "+test.offset)

			if test.want == "" {
				assert.Equal(t, 0, got.Code, got.Stderr)

				return
			}

			assert.Equal(t, 1, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Contains(t, got.Stderr, test.want)
			assert.Contains(t, got.Stderr, "but the cutting area of the 12x12 mat is only 304.8 x 304.8 mm")
		})
	}
}

func TestTestDrawForReal(t *testing.T) {
	t.Parallel()

	got := dryRun(t, "test draw -p gel")

	assert.Equal(t, 1, got.Code)
	assert.Empty(t, got.Stdout)
	assert.Contains(t, got.Stderr, "drawing isn't available yet; use --dry-run to check the job")
}

func TestTestAloneShowsHelp(t *testing.T) {
	t.Parallel()

	got := dryRun(t, "test")

	assert.Equal(t, 0, got.Code)
	assert.Contains(t, got.Stdout, "groundhog test <command>")
	assert.Contains(t, got.Stdout, "draw")
}

// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"context"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

const (
	calibrationFile = "/home/me/.config/groundhog/calibration.toml"

	askAcross = "Length of the line across, in mm"
	askDown   = "Length of the line down, in mm"
	askSave   = "Save this correction to " + calibrationFile + "?"

	// Each line is 200 mm, or 4000 units, from 100 units in. Its two end marks are 4 mm long.
	acrossCommands = "M100,100 D100,4100 M60,100 D140,100 M60,4100 D140,4100"
	downCommands   = "M100,100 D4100,100 M100,60 D100,140 M4100,60 D4100,140"
)

// calibrateWith runs a command line in a bubble with a fake clock.
func calibrateWith(
	t *testing.T, machine *cuttertest.Machine, files *sealeyetest.Files, line string, opts ...sealeyetest.Option,
) sealeyetest.Result {
	t.Helper()

	var got sealeyetest.Result

	synctest.Test(t, func(t *testing.T) {
		got = runWithHost(t, hostWith(machine), line, files, opts...)
	})

	assert.Empty(t, machine.Faults)

	return got
}

// filesWith are a user's files with a saved correction.
func filesWith(correction string) *sealeyetest.Files {
	return sealeyetest.NewFiles(map[string]string{
		configFile: usualMat, presetsDir + "gel.toml": penPreset, calibrationFile: correction,
	})
}

// drawn returns what was sent to move the tool.
func drawn(writes []string) string {
	var moves []string

	for command := range strings.FieldsSeq(strings.Join(commands(writes), " ")) {
		if moveCommand.MatchString(command) {
			moves = append(moves, command)
		}
	}

	return strings.Join(moves, " ")
}

var moveCommand = regexp.MustCompile(`^[MD]\d+,\d+$`)

func TestCalibrateDryRun(t *testing.T) {
	t.Parallel()

	// A saved correction is neither applied nor shown.
	got := runWithFiles(t, "calibrate --preset gel --dry-run", filesWith("across = 1.01\ndown = 0.99\n"))

	assert.Equal(t, 0, got.Code)
	assert.Empty(t, got.Stderr)
	assert.Contains(t, got.Stdout, "Size          202 x 202 mm\n")
	assert.Contains(t, got.Stdout,
		"Material      at least 210 x 210 mm: US Letter fits, and A4 if placed carefully\n")
	assert.NotContains(t, got.Stdout, "Correction")
}

func TestCalibrateDrawsAndSaves(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	files := filesWith("across = 1.01\ndown = 0.99\n")

	got := calibrateWith(t, machine, files, "calibrate --preset gel",
		sealeyetest.Answer(penQuestion, "yes"),
		sealeyetest.Answer(askAcross, "199"),
		sealeyetest.Answer(askDown, "201"),
		sealeyetest.Answer(askSave, "yes"))

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, drawn(machine.Writes), acrossCommands+" "+downCommands)
	assert.Contains(t, got.Stdout, "Saved to "+calibrationFile)

	saved, _ := files.Read(calibrationFile)
	assert.Contains(t, saved, "across = 1.005025\ndown = 0.995025\n")
}

func TestCalibrateMeasured(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		measured string
		saved    string // the end of the file
	}{
		"off":              {"199,201", "across = 1.005025\ndown = 0.995025\n"},
		"within tolerance": {"199.75,200.25", "across = 1.0\ndown = 1.0\n"},
		"past tolerance":   {"199.7,200", "across = 1.001502\ndown = 1.0\n"},
		"5% off":           {"190,210", "across = 1.052632\ndown = 0.952381\n"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			files := penFiles()
			host := &fakeHost{}

			got := runWithHost(t, host, "calibrate --measured "+test.measured+" --yes", files)

			assert.Equal(t, 0, got.Code, got.Stderr)

			saved, _ := files.Read(calibrationFile)
			assert.True(t, strings.HasSuffix(saved, test.saved), saved)

			// What was saved can be read back.
			again := runWithFiles(t, "test draw -p gel --dry-run", files)
			assert.Equal(t, 0, again.Code, again.Stderr)
		})
	}
}

func TestCalibrateShowsBeforeSaving(t *testing.T) {
	t.Parallel()

	files := penFiles()
	got := runWithFiles(t, "calibrate --measured 199,200.1", files, sealeyetest.Answer(askSave, "no"))

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "Across        199 mm measured, correction 1.005025\n")
	assert.Contains(t, got.Stderr, "Down          200.1 mm measured, correction 1 (within 0.25 mm of 200)\n")
	assert.Contains(t, got.Stderr, "nothing was saved")

	_, ok := files.Read(calibrationFile)
	assert.False(t, ok)
}

func TestCalibrateRefuses(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ line, want string }{
		"too short":       {"calibrate --measured 189.9,200", "more than 5% off"},
		"too long":        {"calibrate --measured 200,210.1", "more than 5% off"},
		"one length":      {"calibrate --measured 200", "two lengths in millimeters"},
		"not a number":    {"calibrate --measured nan,200", "two lengths in millimeters"},
		"with a dry run":  {"calibrate --measured 199,200 --dry-run --yes", "--dry-run"},
		"a blade":         {"calibrate -p vinyl -n", `the preset "vinyl" is for a blade`},
		"no preset":       {"calibrate", "--preset"},
		"no way to ask":   {"calibrate --measured 199,200", "--yes"},
		"picture of this": {"calibrate -p gel -n --picture x.svg", "--picture"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			files := sealeyetest.NewFiles(map[string]string{
				configFile: usualMat, presetsDir + "gel.toml": penPreset, presetsDir + "vinyl.toml": vinylPreset,
			})

			got := runWithFiles(t, test.line, files)

			assert.NotEqual(t, 0, got.Code)
			assert.Contains(t, got.Stderr, test.want)

			_, ok := files.Read(calibrationFile)
			assert.False(t, ok)
		})
	}
}

// readOnly refuses to write the correction file.
type readOnly struct{ sealeye.Files }

func (f readOnly) Create(path string, _ fs.FileMode) (io.WriteCloser, error) {
	return nil, &fs.PathError{Op: "create", Path: path, Err: fs.ErrPermission}
}

func TestCalibrateUnwritable(t *testing.T) {
	t.Parallel()

	app := appWithFiles(&fakeHost{})
	around := app.Around
	app.Around = func(ctx context.Context, streams *sealeye.IO, next func(context.Context) error) error {
		return around(ctx, streams, func(ctx context.Context) error {
			streams.Files = readOnly{streams.Files}

			return next(ctx)
		})
	}

	got := sealeyetest.Run(t, app, "calibrate --measured 199,201 --yes",
		sealeyetest.Env("HOME", "/home/me"), sealeyetest.WithFiles(penFiles()))

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "permission denied")
	assert.Contains(t, got.Stderr, calibrationFile)
	assert.Contains(t, got.Stderr, "across = 1.005025\ndown = 0.995025\n")
}

func TestCorrectionApplies(t *testing.T) {
	t.Parallel()

	const correction = "across = 1.05\ndown = 0.96\n"

	machine := cuttertest.WithPen()
	got := calibrateWith(t, machine, filesWith(correction), "test draw -p gel --offset 100,50 --yes")

	assert.Equal(t, 0, got.Code, got.Stderr)

	// The 10 mm square's corner is at 100,50 mm, or 2000,1000 units, and both are then corrected.
	assert.Contains(t, drawn(machine.Writes), "M960,2100 D960,2310 D1152,2310 D1152,2100 D960,2100")

	// The summary shows the correction, and sizes stay as intended.
	assert.Contains(t, got.Stderr, "Correction    1.05 across, 0.96 down\n")
	assert.Contains(t, got.Stderr, "Size          10 x 10 mm\n")
}

func TestCorrectionIsCheckedForFit(t *testing.T) {
	t.Parallel()

	// The square ends at 300 mm, which the correction takes past the mat's 304.8 mm.
	got := runWithFiles(t, "test draw -p gel --offset 290,0 -n", filesWith("across = 1.05\ndown = 1\n"))

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "304.5 to 315 mm across")
	assert.Contains(t, got.Stderr, "correction")
}

func TestCorrectionInPicture(t *testing.T) {
	t.Parallel()

	plain, corrected := penFiles(), filesWith("across = 1.05\ndown = 0.96\n")

	for _, files := range []*sealeyetest.Files{plain, corrected} {
		got := runWithFiles(t, "test draw -p gel -n --picture /job.svg", files)
		assert.Equal(t, 0, got.Code, got.Stderr)
	}

	want, _ := plain.Read("/job.svg")
	got, _ := corrected.Read("/job.svg")
	assert.Equal(t, want, got)
}

func TestBrokenCorrection(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ text, want string }{
		"missing": {"across = 1\n", "down is missing"},
		// It may have been 1.052632.
		"cut short": {"across = 1.005025\ndown = 1", "may be cut short"},
		"too far":   {"across = 2\ndown = 1\n", "across must be"},
		"unknown":   {"across = 1\ndown = 1\nx = 1\n", `unknown key "x"`},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := runWithFiles(t, "test draw -p gel -n", filesWith(test.text))

			assert.Equal(t, 1, got.Code)
			assert.Contains(t, got.Stderr, calibrationFile)
			assert.Contains(t, got.Stderr, test.want)

			// Calibrating again doesn't need the old file.
			assert.Equal(t, 0, runWithFiles(t, "calibrate -p gel -n", filesWith(test.text)).Code)
		})
	}
}

// A file that is gone would be no correction, and jobs would run without saying so.
func TestCalibrateFailedWriteLeavesTheFile(t *testing.T) {
	t.Parallel()

	files := filesWith("across = 1.01\ndown = 0.99\n")
	app := appWithFiles(&fakeHost{})
	around := app.Around
	app.Around = func(ctx context.Context, streams *sealeye.IO, next func(context.Context) error) error {
		return around(ctx, streams, func(ctx context.Context) error {
			streams.Files = fullDisk{streams.Files}

			return next(ctx)
		})
	}

	got := sealeyetest.Run(t, app, "calibrate --measured 199,201 --yes",
		sealeyetest.Env("HOME", "/home/me"), sealeyetest.WithFiles(files))

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "no space left on device")

	_, ok := files.Read(calibrationFile)
	assert.True(t, ok)
	assert.Equal(t, 1, runWithFiles(t, "test draw -p gel -n", files).Code)
}

func TestCalibrateSaysHowToGoOn(t *testing.T) {
	t.Parallel()

	const hint = "calibrate --measured ACROSS,DOWN"

	tests := map[string][]sealeyetest.Option{
		"refused length": {
			sealeyetest.Answer(askAcross, "150"), sealeyetest.Answer(askDown, "200"),
		},
		"not saved": {
			sealeyetest.Answer(askAcross, "199"), sealeyetest.Answer(askDown, "200"),
			sealeyetest.Answer(askSave, "no"),
		},
	}

	for name, answers := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := calibrateWith(t, cuttertest.WithPen(), penFiles(), "calibrate -p gel",
				append(answers, sealeyetest.Answer(penQuestion, "yes"))...)

			assert.Equal(t, 1, got.Code)
			assert.Contains(t, got.Stderr, hint)
		})
	}
}

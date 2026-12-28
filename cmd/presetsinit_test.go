// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/cmd"
)

func TestPresetsInit(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(nil)

	got := runWithFiles(t, "presets init", files)

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Empty(t, got.Stderr)
	assert.Equal(t, "Added pen.toml to /home/me/.config/groundhog/presets\n", got.Stdout)
	assert.Equal(t, []string{presetsDir + "pen.toml"}, files.Paths())

	text, _ := files.Read(presetsDir + "pen.toml")
	assert.Contains(t, text, "not confirmed")

	// What was written can be used.
	listed := runWithFiles(t, "presets", files)
	assert.NotContains(t, listed.Stdout, "Broken")
	assert.Regexp(t, `pen +pen +7 +5 cm/s`, listed.Stdout)
}

// shipped returns the text of a starter preset as init writes it.
func shipped(t *testing.T, name string) string {
	t.Helper()

	files := sealeyetest.NewFiles(nil)
	require.Equal(t, 0, runWithFiles(t, "presets init", files).Code)

	text, ok := files.Read(presetsDir + name)
	require.True(t, ok)

	return text
}

func TestPresetsInitKeepsYourFiles(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		mine string
		want string // the output
	}{
		"same": {
			shipped(t, "pen.toml"),
			"Nothing to add; /home/me/.config/groundhog/presets has all the starter presets\n",
		},
		"different": {penPreset, "Kept your pen.toml, which differs from the one that comes with groundhog\n"},
		"broken":    {"tool =", "Kept your pen.toml, which differs from the one that comes with groundhog\n"},
		"empty":     {"", "Kept your pen.toml, which differs from the one that comes with groundhog\n"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			files := sealeyetest.NewFiles(map[string]string{presetsDir + "pen.toml": test.mine})

			got := runWithFiles(t, "presets init", files)

			require.Equal(t, 0, got.Code, got.Stderr)
			assert.Equal(t, test.want, got.Stdout)

			text, _ := files.Read(presetsDir + "pen.toml")
			assert.Equal(t, test.mine, text)
		})
	}
}

func TestPresetsInitJSON(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{presetsDir + "pen.toml": penPreset})

	got := runWithFiles(t, "presets init --json", files)

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.JSONEq(t, `{
		"directory": "/home/me/.config/groundhog/presets",
		"added": [],
		"different": ["pen.toml"]
	}`, got.Stdout)
}

func TestPresetsInitDirectory(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{
		configFile: "presets_dir = '/srv/cutting/presets'", "/srv/cutting/presets/mine.toml": penPreset,
	})

	got := runWithFiles(t, "presets init", files)

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Equal(t, []string{
		configFile, "/srv/cutting/presets/mine.toml", "/srv/cutting/presets/pen.toml",
	}, files.Paths())

	// The config is the user's, and is never written.
	text, _ := files.Read(configFile)
	assert.Equal(t, "presets_dir = '/srv/cutting/presets'", text)
}

func TestPresetsInitFails(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		files map[string]string
		want  string // the error
	}{
		"a file for a directory": {
			map[string]string{strings.TrimSuffix(presetsDir, "/"): ""},
			"creating the presets directory",
		},
		"broken config": {map[string]string{configFile: "presets_dir ="}, "line 1"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			files := sealeyetest.NewFiles(test.files)

			got := runWithFiles(t, "presets init", files)

			assert.NotEqual(t, 0, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Contains(t, got.Stderr, test.want)
			assert.Len(t, files.Paths(), len(test.files))
		})
	}
}

// Jobs use only the files in the presets directory, never the ones inside groundhog.
func TestStarterPresetsNeedInit(t *testing.T) {
	t.Parallel()

	tests := map[string]map[string]string{
		"no directory":    {configFile: usualMat},
		"empty directory": {configFile: usualMat, presetsDir + "notes.txt": "ignored"},
	}

	for name, contents := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			files := sealeyetest.NewFiles(contents)

			got := runWithFiles(t, "test draw -p pen --dry-run", files)

			assert.NotEqual(t, 0, got.Code)
			assert.Contains(t, got.Stderr, "'groundhog presets init' adds the starter presets")

			require.Equal(t, 0, runWithFiles(t, "presets init", files).Code)

			got = runWithFiles(t, "test draw -p pen --dry-run", files)
			assert.Equal(t, 0, got.Code, got.Stderr)
		})
	}
}

// initOn runs "presets init" on files that misbehave as wrap says.
func initOn(
	t *testing.T, files *sealeyetest.Files, wrap func(sealeye.Files) sealeye.Files,
) sealeyetest.Result {
	t.Helper()

	app := cmd.NewAppWith(&fakeHost{}, verifiedRecord())
	app.Around = func(ctx context.Context, streams *sealeye.IO, next func(context.Context) error) error {
		streams.Files = wrap(streams.Files)

		return next(ctx)
	}

	return sealeyetest.Run(t, app, "presets init",
		sealeyetest.Env("HOME", "/home/me"), sealeyetest.WithFiles(files))
}

// danglingLink makes pen.toml a link to nothing: it is listed, but can't be followed. Creating it
// would write wherever the link points.
type danglingLink struct{ sealeye.Files }

func (f danglingLink) Stat(path string) (fs.FileInfo, error) {
	if path == presetsDir+"pen.toml" {
		return nil, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
	}

	return f.Files.Stat(path)
}

func TestPresetsInitKeepsDanglingLink(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{presetsDir + "pen.toml": "the link's target"})

	got := initOn(t, files, func(f sealeye.Files) sealeye.Files { return danglingLink{f} })

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Equal(t, "Kept your pen.toml, which differs from the one that comes with groundhog\n", got.Stdout)

	text, _ := files.Read(presetsDir + "pen.toml")
	assert.Equal(t, "the link's target", text)
}

// fullDisk creates files that can't be written to.
type fullDisk struct{ sealeye.Files }

func (f fullDisk) Create(path string, perm fs.FileMode) (io.WriteCloser, error) {
	file, err := f.Files.Create(path, perm)

	return fullFile{file}, err
}

type fullFile struct{ io.WriteCloser }

func (fullFile) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// A partly written preset would be taken for the user's own the next time.
func TestPresetsInitLeavesNoPartialFile(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(nil)

	got := initOn(t, files, func(f sealeye.Files) sealeye.Files { return fullDisk{f} })

	assert.NotEqual(t, 0, got.Code)
	assert.Contains(t, got.Stderr, "no space left on device")
	assert.Empty(t, files.Paths())
}

// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

const pictureFile = "/work/picture.svg"

// The page is the 12 x 12 inch cutting area, with 8 mm below it for the legend of one pass.
func TestPicture(t *testing.T) {
	t.Parallel()

	files := artFiles(svgFile(`<rect x="10" y="20" width="30" height="40"/>`))
	got := runWithFiles(t, "draw "+artFile+" -p gel --offset 1,2.5 --dry-run --picture "+pictureFile, files)

	require.Equal(t, 0, got.Code, got.Stderr)

	picture, _ := files.Read(pictureFile)
	assert.Equal(t, `<svg xmlns="http://www.w3.org/2000/svg" width="304.8mm" height="312.8mm" viewBox="0 0 304.8 312.8">
<rect width="304.8" height="304.8" fill="white" stroke="black" stroke-width="0.5"/>
<g fill="none" stroke="hsl(210, 80%, 40%)" stroke-width="0.3">
<polyline points="11,22.5 41,22.5 41,62.5 11,62.5 11,22.5"/>
</g>
<rect x="2" y="306.8" width="8" height="4" fill="hsl(210, 80%, 40%)"/>
<text x="13" y="310.8" font-family="sans-serif" font-size="5">Pass 1: gel (pen)</text>
</svg>
`, picture)
}

// A real run saves the same picture as a dry run of the same command.
func TestPictureOfRealRun(t *testing.T) {
	t.Parallel()

	const line = "test draw -p gel --picture " + pictureFile

	dry := artFiles("")
	require.Equal(t, 0, runWithFiles(t, line+" --dry-run", dry).Code)

	want, _ := dry.Read(pictureFile)
	assert.Equal(t, 2, strings.Count(want, "<polyline "))

	machine := cuttertest.WithPen()
	files := artFiles("")

	synctest.Test(t, func(t *testing.T) {
		got := runWithHost(t, hostWith(machine), line+" --yes", files)
		assert.Equal(t, 0, got.Code, got.Stderr)
	})

	picture, _ := files.Read(pictureFile)
	assert.Equal(t, want, picture)
	assert.NotEmpty(t, machine.Commands())
}

func TestPictureThatCannotBeSaved(t *testing.T) {
	t.Parallel()

	for name, flags := range map[string]string{"dry run": "--dry-run", "real run": "--yes"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			machine := cuttertest.WithPen()
			line := "test draw -p gel --picture /nowhere/picture.svg " + flags
			got := runWithHost(t, hostWith(machine), line, artFiles(""))

			assert.Equal(t, 1, got.Code)
			assert.Contains(t, got.Stderr, "saving the picture: ")
			assert.Contains(t, got.Stderr, "/nowhere/picture.svg")
			assert.Empty(t, got.Stdout)
			assert.Empty(t, machine.Commands())
		})
	}
}

func TestPictureNeverReplacesTheArtwork(t *testing.T) {
	t.Parallel()

	const svg = `<rect x="10" y="20" width="30" height="40"/>`

	for _, path := range []string{artFile, "/work/./art.svg"} {
		files := artFiles(svgFile(svg))
		got := runWithFiles(t, "draw "+artFile+" -p gel -n --picture "+path, files)

		assert.Equal(t, 1, got.Code)
		assert.Contains(t, got.Stderr, "--picture would replace the artwork")

		kept, _ := files.Read(artFile)
		assert.Equal(t, svgFile(svg), kept)
	}
}

// Artwork is in the picture as it is in the job.
func TestPictureOfArtwork(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		svg  string
		want string // the only shape
	}{
		"hidden content is left out": {
			svgFile(`<rect width="5" height="5" display="none"/><line x1="1" y1="2" x2="3" y2="4"/>`),
			"1,2 3,4",
		},
		"no physical size": { // 96 px are an inch
			`<svg xmlns="http://www.w3.org/2000/svg"><line x1="0" y1="0" x2="96" y2="192"/></svg>`,
			"0,0 25.4,50.8",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			files := artFiles(tt.svg)
			got := runWithFiles(t, "draw "+artFile+" -p gel -n --picture "+pictureFile, files)
			require.Equal(t, 0, got.Code, got.Stderr)

			picture, _ := files.Read(pictureFile)
			assert.Equal(t, 1, strings.Count(picture, "<polyline "))
			assert.Contains(t, picture, `<polyline points="`+tt.want+`"/>`)
		})
	}
}

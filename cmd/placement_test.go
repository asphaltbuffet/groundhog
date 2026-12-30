// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// hook is an open line from 10,20: 30 mm to the right, then 10 mm down.
const hook = `<path d="M10 20 h30 v10" fill="none" stroke="red"/>`

func TestDrawRotated(t *testing.T) {
	t.Parallel()

	// The top-left corner of the bounding box stays at 10,20.
	tests := map[string]struct{ flags, want string }{
		"clockwise":              {"--rotate 90", "M400,400 D1000,400 D1000,200"},
		"half a turn":            {"--rotate 180", "M600,800 D600,200 D400,200"},
		"counterclockwise":       {"--rotate -90", "M1000,200 D400,200 D400,400"},
		"then moved by --offset": {"--rotate 90 --offset 5,1", "M420,500 D1020,500 D1020,300"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, []string{tt.want}, strokes(t, svgFile(hook), tt.flags))
		})
	}
}

func TestDrawScaled(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ flags, want string }{
		"larger":                  {"--scale 2", "M400,200 D400,1400 D800,1400"},
		"smaller":                 {"--scale 0.5", "M400,200 D400,500 D500,500"},
		"then turned, then moved": {"--scale 2 --rotate 90 --offset 5,0", "M400,700 D1600,700 D1600,300"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, []string{tt.want}, strokes(t, svgFile(hook), tt.flags))
		})
	}
}

// Curves are as close to their lines at the finished size as at any other.
func TestDrawScaledCurves(t *testing.T) {
	t.Parallel()

	small := strokes(t, svgFile(`<circle cx="1" cy="1" r="1"/>`), "--scale 50")
	large := strokes(t, svgFile(`<circle cx="50" cy="50" r="50"/>`))

	assert.Equal(t, large, small)
}

// Lines are joined if their ends are within 0.05 mm at the finished size.
func TestDrawScaledJoining(t *testing.T) {
	t.Parallel()

	apart := svgFile(`<path d="M0 0 h10" fill="none" stroke="red"/><path d="M10.04 0 h10" fill="none" stroke="red"/>`)

	assert.Len(t, strokes(t, apart), 1)
	assert.Len(t, strokes(t, apart, "--scale 2"), 2)
}

func TestDrawCopies(t *testing.T) {
	t.Parallel()

	// A line across and one down, in a box 10 mm wide and 5 mm high.
	const lines = `<path d="M10 20 h10" fill="none" stroke="red"/><path d="M10 21 v4" fill="none" stroke="red"/>`

	across := func(x, y int) string { return fmt.Sprintf("M%d,%d D%d,%d", y, x, y, x+200) }
	down := func(x, y int) string { return fmt.Sprintf("M%d,%d D%d,%d", y+20, x, y+100, x) }

	// Columns come first, and one copy is finished before the next begins, row by row.
	var want []string
	for _, at := range [][2]int{{200, 400}, {500, 400}, {800, 400}, {200, 600}, {500, 600}, {800, 600}} {
		want = append(want, across(at[0], at[1]), down(at[0], at[1]))
	}

	assert.Equal(t, want, strokes(t, svgFile(lines), "--copies 3x2 --gap 5 --no-join"))
}

func TestDrawCopiesRepeated(t *testing.T) {
	t.Parallel()

	got := strokes(t, svgFile(hook), "--copies 2x1 --repeat 2")

	first, second := "M400,200 D400,800 D600,800", "M400,800 D400,1400 D600,1400"
	assert.Equal(t, []string{first, first, second, second}, got)
}

// Scale and rotation come before the copies, which are placed by the size that the artwork then has.
func TestDrawCopiesRotated(t *testing.T) {
	t.Parallel()

	got := strokes(t, svgFile(hook), "--rotate 90 --copies 2x1 --gap 1")

	assert.Equal(t, []string{"M400,400 D1000,400 D1000,200", "M400,620 D1000,620 D1000,420"}, got)
}

func TestDrawCopiesDoNotFit(t *testing.T) {
	t.Parallel()

	const square = `<rect x="10" y="20" width="10" height="10"/>`

	for _, flags := range []string{"--copies 16x1 --gap 10", "--copies 1x15 --gap 10", "--copies 1000x1000"} {
		t.Run(flags, func(t *testing.T) {
			t.Parallel()

			got := runWithFiles(t, "draw "+artFile+" -p gel --dry-run "+flags, artFiles(svgFile(square)))

			assert.Equal(t, 1, got.Code)
			assert.Contains(t, got.Stderr, "but the cutting area of the 12x12 mat")
			assert.Empty(t, got.Stdout)
		})
	}
}

func TestDrawPlacementSummary(t *testing.T) {
	t.Parallel()

	files := artFiles(svgFile(hook))
	line := "draw " + artFile + " -p gel --dry-run --scale 2 --rotate 90 --offset 1,2 --copies 3x2 --gap 5"

	got := runWithFiles(t, line, files)

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Pass 1        6 shapes, 480.0 mm of lines\n")
	assert.Contains(t, got.Stdout, "\nScale         2 times\n"+
		"Rotation      90 degrees clockwise\n"+
		"Offset        1 mm across, 2 mm down\n"+
		"Copies        3 across x 2 down, 5 mm apart\n"+
		"Size          70 x 125 mm\n")

	got = runWithFiles(t, line+" --json", files)

	for _, want := range []string{
		`"scale": 2`, `"rotate_deg": 90`, `"columns": 3`, `"rows": 2`, `"gap_mm": 5`,
		`"width": 70`, `"height": 125`,
	} {
		assert.Contains(t, got.Stdout, want)
	}
}

// A job without any placement doesn't list it.
func TestDrawUnplacedSummary(t *testing.T) {
	t.Parallel()

	got := drawArt(t, svgFile(hook))

	assert.Equal(t, 0, got.Code, got.Stderr)

	for _, label := range []string{"Scale", "Rotation", "Copies"} {
		assert.NotContains(t, got.Stdout, label)
	}
}

func TestDrawBadPlacement(t *testing.T) {
	t.Parallel()

	const (
		rotate = "must be a number"
		scale  = "must be a number above 0 and at most 100"
		count  = "must be columns by rows"
		gap    = "must be a number of millimeters, 0 or more"
	)

	tests := map[string]string{
		"--rotate quarter": rotate, "--rotate nan": rotate, "--rotate inf": rotate,
		"--scale 0": scale, "--scale -1": scale, "--scale 101": scale, "--scale big": scale,
		"--copies 3": count, "--copies 0x2": count, "--copies 2x-1": count, "--copies 1001x1": count,
		"--copies 3x2x1": count,
		"--gap -1":       gap, "--gap wide": gap,
	}

	for flags, want := range tests {
		t.Run(flags, func(t *testing.T) {
			t.Parallel()

			got := runWithFiles(t, "draw "+artFile+" -p gel --dry-run "+flags, artFiles(svgFile(hook)))

			assert.Equal(t, 2, got.Code)
			assert.Contains(t, got.Stderr, want)
		})
	}
}

func TestDrawPlacementNeedsAPreset(t *testing.T) {
	t.Parallel()

	for _, flags := range []string{"--rotate 0", "--scale 1", "--copies 1x1", "--gap 0"} {
		t.Run(flags, func(t *testing.T) {
			t.Parallel()

			got := runWithFiles(t, "draw "+artFile+" --dry-run "+flags, artFiles(svgFile(hook)))

			assert.NotEqual(t, 0, got.Code)
			assert.Contains(t, got.Stderr, "--rotate, --scale, --copies, --gap")
		})
	}
}

// Shrinking a lot doesn't magnify the rounding of the corner that stays in place.
func TestDrawShrunkFarKeepsItsCorner(t *testing.T) {
	t.Parallel()

	got := strokes(t, svgFile(`<path d="M10.0494 20.0494 h50" fill="none" stroke="red"/>`), "--scale 0.01")

	assert.Equal(t, []string{"M401,201 D401,211"}, got)
}

func TestDrawCopiesAtTheEdge(t *testing.T) {
	t.Parallel()

	// 2 copies of 10 mm with this gap end exactly at 304.8 mm.
	files := artFiles(svgFile(`<rect x="10" y="20" width="10" height="10"/>`))
	line := "draw " + artFile + " -p gel --dry-run --copies 2x1 --gap "

	got := runWithFiles(t, line+"274.8", files)
	assert.Equal(t, 0, got.Code, got.Stderr)

	got = runWithFiles(t, line+"274.81", files)
	assert.Equal(t, 1, got.Code)
}

// Shrinking can flatten a curve into a line. Its corner is still that of the curve at its own size.
func TestDrawShrunkCurveKeepsItsCorner(t *testing.T) {
	t.Parallel()

	// The curve goes from 40,20 to 40,220, and as far left as 32.5.
	got := strokes(t, svgFile(`<path d="M40 20 C30 20 30 220 40 220" fill="none" stroke="red"/>`), "--scale 0.001")

	assert.Equal(t, []string{"M400,650 D404,650"}, got)
}

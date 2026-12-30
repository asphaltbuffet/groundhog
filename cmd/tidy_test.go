// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/asphaltbuffet/sealeye/sealeyetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

func TestDrawJoinsLines(t *testing.T) {
	t.Parallel()

	// The second line is drawn the other way round, and ends 0.05 mm from where the first does.
	got := strokes(t, svgFile(`<path d="M1 1 L2 1"/><path d="M2 2 L2 1.05"/>`))

	assert.Equal(t, []string{"M20,20 D20,40 D21,40 D40,40"}, got)
}

func TestDrawWhatIsJoined(t *testing.T) {
	t.Parallel()

	const inkscape = ` xmlns:i="http://www.inkscape.org/namespaces/inkscape" i:groupmode="layer" `

	// Two lines that meet at 2,1, and what is sent for them when they are and aren't joined.
	const first, second = `<path d="M1 1 L2 1"/>`, `<path d="M2 1 L2 2"/>`

	joined := []string{"M20,20 D20,40 D40,40"}
	apart := []string{"M20,20 D20,40", "M20,40 D40,40"}

	tests := map[string]struct {
		content string
		want    []string
	}{
		"ends more than 0.05 mm apart": {
			first + `<path d="M2 1.06 L2 2"/>`,
			[]string{"M20,20 D20,40", "M21,40 D40,40"},
		},
		"three ends in one place": {
			first + second + `<path d="M2 1 L3 1"/>`,
			[]string{"M20,20 D20,40", "M20,40 D40,40", "M20,40 D20,60"},
		},
		"another color": {first + `<path d="M2 1 L2 2" stroke="red"/>`, apart},
		"gradients, which have no color": {
			`<linearGradient id="a" gradientUnits="userSpaceOnUse" x2="9"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient>` +
				`<linearGradient id="b" gradientUnits="userSpaceOnUse" x2="9"><stop stop-color="lime"/><stop offset="1" stop-color="black"/></linearGradient>` +
				`<polyline fill="none" stroke="url(#a)" points="1,1 2,1"/>` +
				`<polyline fill="none" stroke="url(#b)" points="2,1 2,2"/>`,
			apart,
		},
		"a gradient line that almost closes itself": {
			`<linearGradient id="a" gradientUnits="userSpaceOnUse" x2="9"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient>` +
				`<polyline fill="none" stroke="url(#a)" points="1,1 2,1 2,2 1,1.04"/>`,
			[]string{"M20,20 D20,40 D40,40 D21,20 D20,20"},
		},
		"another layer": {
			`<g` + inkscape + `i:label="a">` + first + `</g><g` + inkscape + `i:label="a">` + second + `</g>`,
			apart,
		},
		"groups within one layer": {
			`<g` + inkscape + `i:label="a"><g id="g1">` + first + `</g><g id="g2">` + second + `</g></g>`,
			joined,
		},
		"other groups": {`<g id="g1">` + first + `</g><g id="g2">` + second + `</g>`, apart},
		"closed shapes don't count": {
			first + second + `<path d="M2 1 L3 1 L3 0 Z" fill="none" stroke="black"/>`,
			[]string{"M20,20 D20,40 D40,40", "M20,40 D20,60 D0,60 D20,40"},
		},
		// The result goes where the first of its lines was, in that line's direction.
		"a chain given out of order": {
			`<path d="M2 1 L2 2"/><path d="M5 5 L6 5"/><path d="M3 2 L2 2"/><path d="M1 1 L2 1"/>`,
			[]string{"M20,20 D20,40 D40,40 D40,60", "M100,100 D100,120"},
		},
		"lines that make a ring": {
			`<path d="M1 1 L2 1"/><path d="M2 1 L2 2"/><path d="M2 2 L1 1"/>`,
			[]string{"M20,20 D20,40 D40,40 D20,20"},
		},
		"a line that almost closes itself": {
			`<polyline fill="none" stroke="black" points="1,1 2,1 2,2 1,1.04"/>`,
			[]string{"M20,20 D20,40 D40,40 D21,20 D20,20"},
		},
		"a short straight line": {`<path d="M1 1 L1.05 1"/>`, []string{"M20,20 D20,21"}},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, strokes(t, svgFile(test.content)))
		})
	}
}

func TestDrawSummaryCountsJoinedLines(t *testing.T) {
	t.Parallel()

	got := drawArt(t, svgFile(`<path d="M1 1 L2 1"/><path d="M2 1 L2 2"/>`))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Pass 1        1 shapes, 2.0 mm of lines\n")
	assert.Contains(t, got.Stdout, "\nJoined        2 lines into 1\n")
	assert.NotContains(t, got.Stdout, "Joining")
}

func TestDrawNoJoin(t *testing.T) {
	t.Parallel()

	art := svgFile(`<path d="M1 1 L2 1"/><path d="M2 1 L2 2"/>`)
	got := runWithFiles(t, "draw "+artFile+" -p gel --no-join --dry-run", artFiles(art))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Pass 1        2 shapes, 2.0 mm of lines\n")
	assert.Contains(
		t,
		got.Stdout,
		"\nJoining       off, so separate lines can't be recognized as containing anything\n",
	)
	assert.NotContains(t, got.Stdout, "Joined")

	got = runWithFiles(t, "draw "+artFile+" --no-join --dry-run", artFiles(art))
	assert.NotEqual(t, 0, got.Code)
	assert.Contains(t, got.Stderr, "--no-join")
}

func TestDrawUsesDuplicatesOnce(t *testing.T) {
	t.Parallel()

	const (
		stroke = `fill="none" stroke="black"`
		line   = `<path ` + stroke + ` d="M1 1 L2 1 L2 2"/>`
		curve  = `<path ` + stroke + ` d="M10 10 C13 10 14 12 14 15"/>`
		// The same curve from its other end.
		reversed = `<path fill="none" stroke="red" d="M14 15 C14 12 13 10 10 10"/>`
	)

	tests := map[string]struct {
		content string
		want    int // the shapes that are left
	}{
		"the same twice":                   {line + line, 1},
		"reversed":                         {line + `<path ` + stroke + ` d="M2 2 L2 1 L1 1"/>`, 1},
		"a reversed curve":                 {curve + reversed, 1},
		"a partial overlap is left alone":  {line + `<path d="M1.2 1 L1.8 1"/>`, 2},
		"a square, and again":              {`<rect width="5" height="5"/><rect width="5" height="5"/>`, 1},
		"copies don't stop a line joining": {line + line + `<path d="M2 2 L3 2"/>`, 1},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Len(t, strokes(t, svgFile(test.content)), test.want)
		})
	}

	got := drawArt(t, svgFile(line+line+line))
	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Pass 1        1 shapes, 2.0 mm of lines\n")
	assert.Contains(t, got.Stdout, "\nDropped       2 duplicates\n")
}

// firstPoints draws an SVG, and returns where each stroke begins.
func firstPoints(t *testing.T, content string) []string {
	t.Helper()

	var starts []string

	for _, stroke := range strokes(t, svgFile(content)) {
		start, _, _ := strings.Cut(stroke, " ")
		starts = append(starts, start)
	}

	return starts
}

func TestDrawInnerShapesFirst(t *testing.T) {
	t.Parallel()

	square := func(corner, side int) string {
		return fmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="%d"/>`, corner, corner, side, side)
	}

	const notched = `<path d="M1 1 H30 V30 H20 V10 H10 V30 H1 Z"/>`

	// The strokes begin at different places, which tells them apart.
	tests := map[string]struct {
		content string
		want    []string
	}{
		"nested, outermost first in the file": {
			square(1, 40) + square(2, 30) + square(3, 20),
			[]string{"M60,60", "M40,40", "M20,20"},
		},
		"others keep their order": {
			square(1, 20) + square(50, 2) + square(2, 3) + square(60, 2),
			[]string{"M1000,1000", "M40,40", "M20,20", "M1200,1200"},
		},
		"an open line inside": {square(1, 20) + `<path d="M2 3 L4 3"/>`, []string{"M60,40", "M20,20"}},
		"side by side, sharing an edge": {
			`<rect x="1" y="1" width="5" height="5"/><rect x="6" y="1" width="5" height="5"/>`,
			[]string{"M20,20", "M20,120"},
		},
		"crossing":                               {square(1, 20) + square(10, 20), []string{"M20,20", "M200,200"}},
		"in the notch of a shape, not inside it": {notched + square(14, 2), []string{"M20,20", "M280,280"}},
		"across the notch of a shape": {
			notched + `<path d="M5 20 L25 20"/>`,
			[]string{"M20,20", "M400,100"},
		},
		"out of the shape through its corners": {
			`<path d="M0 0 H30 V30 H14 L12 20 L14 10 H8 L10 20 L8 30 H0 Z"/><path d="M5 20 H25"/>`,
			[]string{"M0,0", "M400,100"},
		},
		"a hole touching the outline": {
			square(1, 20) + `<path d="M5 1 L8 4 L5 7 L2 4 Z"/>`,
			[]string{"M20,100", "M20,20"},
		},
		"separate lines that were joined into a frame": {
			`<path d="M1 1 H20"/><path d="M20 1 V20"/><path d="M20 20 H1"/><path d="M1 20 V1"/>` + square(2, 3),
			[]string{"M40,40", "M20,20"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, firstPoints(t, test.content))
		})
	}
}

func TestDrawRepeatsEachShapeBeforeTheNext(t *testing.T) {
	t.Parallel()

	art := svgFile(`<rect x="1" y="1" width="20" height="20"/><rect x="2" y="2" width="3" height="3"/>`)
	machine := cuttertest.WithPen()

	var got sealeyetest.Result

	synctest.Test(t, func(t *testing.T) {
		got = runWithHost(t, hostWith(machine), "draw "+artFile+" -p gel --repeat 2 --yes", artFiles(art))
	})

	require.Equal(t, 0, got.Code, got.Stderr)

	const (
		inner = "M40,40 D40,100 D100,100 D100,40 D40,40"
		outer = "M20,20 D20,420 D420,420 D420,20 D20,20"
	)

	sent := commands(machine.Commands())
	assert.Equal(t, []string{inner, inner, outer, outer}, sent[2:len(sent)-1])
}

// Each notch is hidden from the other shape's test, so each of the two seems to contain the other.
func TestDrawShapesThatSeemToContainEachOther(t *testing.T) {
	t.Parallel()

	content := `<path d="M0 0 H10 V10 H8 L7 8 L6 10 H0 Z"/><path d="M0 0 H6 L7 2 L8 0 H10 V10 H0 Z"/>`

	assert.Len(t, strokes(t, svgFile(content)), 2)
}

func TestDrawSameOutlineFromElsewhere(t *testing.T) {
	t.Parallel()

	const (
		square = `<path d="M1 1 H5 V5 H1 Z"/>`
		lines  = `<path d="M1 1 H5"/><path d="M5 1 V5"/><path d="M5 5 H1"/><path d="M1 5 V1"/>`
	)

	tests := map[string]string{
		"begun at another corner":       square + `<path d="M5 5 H1 V1 H5 Z"/>`,
		"and the other way round":       square + `<path d="M5 1 H1 V5 H5 Z"/>`,
		"made of lines that are joined": square + lines,
		"begun in the middle of a side": square + `<path d="M3 1 H5 V5 H1 V1 Z"/>`,
		"with a point along a side":     square + `<path d="M1 1 H5 V3 V5 H1 Z"/>`,
	}

	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Len(t, strokes(t, svgFile(content)), 1)
		})
	}
}

// Without joining, two copies of a line can't pass for one that goes there and back.
func TestDrawDuplicateWithSlightBends(t *testing.T) {
	t.Parallel()

	art := svgFile(`<polyline fill="none" stroke="black" points="1,1 11,1.002 21,1.002 31,1"/>` +
		`<polyline fill="none" stroke="black" points="31,1 21,1.002 11,1.002 1,1"/>`)
	got := runWithFiles(t, "draw "+artFile+" -p gel --no-join --dry-run", artFiles(art))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\nDropped       1 duplicates\n")
}

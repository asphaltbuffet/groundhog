// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listArt lists what an SVG holds, with no config and no presets.
func listArt(t *testing.T, svg string) sealeyetest.Result {
	t.Helper()

	return runWithFiles(t, "draw "+artFile+" --dry-run", sealeyetest.NewFiles(map[string]string{artFile: svg}))
}

func TestListColors(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(
		`<defs><linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient>`+
			`<pattern id="p" width="1" height="1"><rect width="1" height="1"/></pattern></defs>`+
			`<rect x="10" y="20" width="30" height="40" fill="lime" stroke="red"/>`+
			`<rect width="1" height="1" fill="#00F"/>`+
			`<rect width="1" height="1"/>`+
			`<rect width="1" height="1" stroke="url(#g)" fill="red"/>`+
			`<rect width="1" height="1" fill="url(#p)"/>`,
	))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Page          100 x 100 mm\nSize          40 x 60 mm\n")
	assert.Contains(t, got.Stdout, "Shapes        5, 156.0 mm of lines\n")
	assert.Contains(t, got.Stdout, "\nColors\n"+
		"  #000000     1 shapes\n"+
		"  #0000ff     1 shapes\n"+
		"  #ff0000     1 shapes\n"+
		"  no color    2 shapes\n")
	assert.NotContains(t, got.Stdout, "Skipped")
	assert.NotContains(t, got.Stdout, "Problems")
}

const inkscapeNS = ` xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape"`

// layer returns an Inkscape layer.
func layer(id, name, content string) string {
	return `<g` + inkscapeNS + ` id="` + id + `" inkscape:groupmode="layer" inkscape:label="` + name + `">` +
		content + `</g>`
}

func TestListLayers(t *testing.T) {
	t.Parallel()

	const rect = `<rect width="1" height="1"/>`

	got := listArt(t, svgFile(
		`<g id="frame">`+rect+`</g>`+
			layer("layer1", "Cut", rect+`<g id="inner">`+rect+`</g>`)+
			layer("layer2", "Cut", rect)+
			// Its id is another layer's name, which comes first.
			`<g id="Cut">`+rect+`</g>`+
			`<g`+inkscapeNS+` inkscape:groupmode="layer" inkscape:label="No id">`+rect+`</g>`+
			// Only layers are called by their labels.
			`<g`+inkscapeNS+` id="g7" inkscape:label="Label">`+rect+`</g>`+
			`<g id="empty"/>`+
			`<rect id="not-a-group" width="1" height="1" transform="scale(2)"/>`,
	))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\nLayers\n"+
		"  Cut         3 shapes, name shared by 2 layers\n"+
		"  No id       1 shapes\n"+
		"  frame       1 shapes\n"+
		"  inner       1 shapes\n"+
		"  g7          1 shapes\n")
}

// leftOut has two shapes that are used, three hidden ones and two without stroke or fill.
const leftOut = `<style>.ghost { visibility: hidden }</style>` +
	`<rect width="1" height="1"/><line x1="1" y1="1" x2="2" y2="1" stroke="red"/>` +
	`<g display="none"><rect width="1" height="1"/><defs><rect width="1" height="1"/></defs></g>` +
	`<rect style="opacity:0" width="1" height="1"/>` +
	`<rect class="ghost" width="1" height="1"/>` +
	`<rect fill="none" width="1" height="1"/><path fill="none" d="M0 0 L1 1 M2 2 L3 3"/>`

func TestListSkipped(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(leftOut))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Shapes        2, ")
	assert.Contains(t, got.Stdout, "\nSkipped       3 hidden, 2 with neither stroke nor fill\n")
}

func TestJobSummarySkipped(t *testing.T) {
	t.Parallel()

	got := drawArt(t, svgFile(leftOut))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\nSkipped       3 hidden, 2 with neither stroke nor fill\n")
}

func TestListProblems(t *testing.T) {
	t.Parallel()

	got := listArt(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96">`+
		`<rect width="1" height="1"/><text id="note" x="1" y="9">Hi</text></svg>`)

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Shapes        1, ")
	assert.Contains(t, got.Stdout, "\nProblems\n  text can't be drawn (1 here: \"note\"); turn it into paths")
	assert.Contains(t, got.Stdout, "no physical size")
}

func TestListJSON(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "draw "+artFile+" -n --json", sealeyetest.NewFiles(map[string]string{
		artFile: svgFile(layer("layer1", "Cut", `<rect x="1" y="2" width="3" height="4" stroke="red"/>`)),
	}))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.JSONEq(t, `{
		"page_mm": {"width": 100, "height": 100},
		"size_mm": {"width": 3, "height": 4},
		"shapes": 1,
		"length_mm": 14,
		"skipped": {"hidden": 0, "unpainted": 0},
		"colors": [{"color": "#ff0000", "shapes": 1}],
		"layers": [{"name": "Cut", "shapes": 1, "layers": 1}],
		"problems": [],
		"warnings": []
	}`, got.Stdout)
}

func TestDrawNeedsPreset(t *testing.T) {
	t.Parallel()

	for line, want := range map[string]string{
		"draw " + artFile:                                 "--preset or --pass is required, except with --dry-run",
		"draw " + artFile + " --yes":                      "--preset or --pass is required, except with --dry-run",
		"draw " + artFile + " -n --force 3":               "need one",
		"draw " + artFile + " -n --offset 1,1":            "need one",
		"draw " + artFile + " -n --offset 0,0":            "need one",
		"draw " + artFile + " -n --picture /work/pic.svg": "need one",
	} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got := runWithFiles(t, line, artFiles(svgFile(`<rect width="1" height="1"/>`)))

			assert.NotEqual(t, 0, got.Code)
			assert.Contains(t, got.Stderr, want)
			assert.Empty(t, got.Stdout)
		})
	}
}

func TestListHiddenClone(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(`<defs><rect id="a" width="1" height="1"/></defs><use xlink:href="#a" display="none"/>`))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\nSkipped       1 hidden\n")
}

// The id that a layer without one is given isn't in the file, so it mustn't be shown.
func TestListProblemInUnnamedLayer(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(
		`<filter id="f"><feGaussianBlur stdDeviation="1"/></filter>`+
			`<g`+inkscapeNS+` inkscape:groupmode="layer" inkscape:label="L" filter="url(#f)">`+
			`<rect width="1" height="1"/></g>`,
	))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "filters aren't supported (1 here)")
	assert.NotContains(t, got.Stdout, "groundhog-layer")
}

// An id that is added to tell a layer apart must not let a style sheet select it.
func TestListStyleSheetAndUnnamedLayer(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(
		`<style>g[id] { display: none }</style>`+
			`<g`+inkscapeNS+` inkscape:groupmode="layer" inkscape:label="L"><rect width="1" height="1"/></g>`,
	))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Shapes        1, ")
}

func TestListLayerWithEmptyID(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(
		`<g`+inkscapeNS+` id="" inkscape:groupmode="layer" inkscape:label="L"><rect width="1" height="1"/></g>`,
	))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\n  L           1 shapes\n")
}

// A file may already use the ids that are given to layers without one.
func TestListLayerIDAlreadyTaken(t *testing.T) {
	t.Parallel()

	const rect = `<rect width="1" height="1"/>`

	got := listArt(t, svgFile(
		`<g id="groundhog-layer-0">`+rect+`</g>`+
			`<g`+inkscapeNS+` inkscape:groupmode="layer" inkscape:label="L">`+rect+`</g>`,
	))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\n  L           1 shapes\n  groundhog-layer-0 1 shapes\n")
}

// A style wins over an attribute, and its last declaration over the ones before.
func TestListStyleOverridesHiding(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(
		`<rect display="none" style="display:inline" width="1" height="1"/>`+
			`<rect style="display:none;display:inline" width="1" height="1"/>`+
			`<rect opacity="0" style="opacity:1" width="1" height="1"/>`,
	))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Shapes        3, ")
	assert.NotContains(t, got.Stdout, "Skipped")
}

func TestListZeroOpacity(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(
		`<rect opacity="0.0" width="1" height="1"/><rect opacity="0%" width="1" height="1"/>`+
			`<rect style="opacity: .0" width="1" height="1"/>`,
	))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "\nSkipped       3 hidden\n")
}

// What is in a symbol is only drawn where it is used.
func TestListUnusedHiddenSymbol(t *testing.T) {
	t.Parallel()

	got := listArt(t, svgFile(`<symbol display="none"><rect width="1" height="1"/></symbol>`))

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.NotContains(t, got.Stdout, "Skipped")
}

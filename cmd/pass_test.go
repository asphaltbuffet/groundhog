// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

// Two 10 mm squares, a red one at 0,0 and a blue one at 20,0, and what is sent for each.
const (
	redSquare  = `<rect width="10" height="10" fill="none" stroke="red"/>`
	blueSquare = `<rect x="20" width="10" height="10" fill="blue"/>`

	redStroke  = "M0,0 D0,200 D200,200 D200,0 D0,0"
	blueStroke = "M0,400 D0,600 D200,600 D200,400 D0,400"
)

// sendPasses draws an SVG on a fake cutter, and returns everything that was sent.
func sendPasses(t *testing.T, svg string, flags ...string) []string {
	t.Helper()

	machine := cuttertest.WithPen()

	var got sealeyetest.Result

	synctest.Test(t, func(t *testing.T) {
		line := strings.Join(append([]string{"draw", artFile, "--yes"}, flags...), " ")
		got = runWithHost(t, hostWith(machine), line, artFiles(svg))
	})

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Empty(t, machine.Faults)

	return commands(machine.Commands())
}

// moves returns the strokes among what was sent.
func moves(sent []string) []string {
	var strokes []string

	for _, command := range sent {
		if strings.HasPrefix(command, "M") {
			strokes = append(strokes, command)
		}
	}

	return strokes
}

func TestPassOrderAndSettings(t *testing.T) {
	t.Parallel()

	sent := sendPasses(t, svgFile(redSquare+blueSquare), "--pass blue=gel,force=5", "--pass #F00=gel,speed=3")

	// The force, the speed and the start of each stroke, as they were sent.
	var got []string

	for token := range strings.FieldsSeq(strings.Join(sent, " ")) {
		if strings.HasPrefix(token, "FX") || strings.HasPrefix(token, "!") || strings.HasPrefix(token, "M") {
			got = append(got, token)
		}
	}

	// The preset has force 10 and speed 12, which each pass keeps unless it says otherwise. The last move is
	// the one home.
	assert.Equal(t, []string{"FX5,1", "!12,1", "M0,400", "FX10,1", "!3,1", "M0,0", "M0,0"}, got)
}

func passDryRun(t *testing.T, svg, flags string) sealeyetest.Result {
	t.Helper()

	return runWithFiles(t, "draw "+artFile+" --dry-run "+flags, artFiles(svg))
}

const inkscape = `<svg xmlns="http://www.w3.org/2000/svg" ` +
	`xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" width="100mm" height="100mm" viewBox="0 0 100 100">`

// inkLayer returns an Inkscape layer.
func inkLayer(id, name, content string) string {
	return `<g id="` + id + `" inkscape:groupmode="layer" inkscape:label="` + name + `">` + content + `</g>`
}

func TestPassColors(t *testing.T) {
	t.Parallel()

	svg := svgFile(redSquare + blueSquare)

	for _, color := range []string{"red", "RED", "#f00", "#FF0000"} {
		assert.Equal(t, []string{redStroke}, moves(sendPasses(t, svg, "--pass "+color+"=gel")), color)
	}
}

func TestPassLayers(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		svg, shapes string
		want        []string
	}{
		"nested groups are included": {
			inkscape + inkLayer("a", "Cut", `<g>`+inkLayer("b", "Inner", redSquare)+`</g>`) + blueSquare + `</svg>`,
			"layer:Cut", []string{redStroke},
		},
		"a group's id": {
			svgFile(`<g id="Cut">` + redSquare + `</g>` + blueSquare), "layer:Cut", []string{redStroke},
		},
		"a layer's name before a group's id": {
			inkscape + `<g id="Cut">` + redSquare + `</g>` + inkLayer("a", "Cut", blueSquare) + `</svg>`,
			"layer:Cut", []string{blueStroke},
		},
		"a layer's id": {
			inkscape + inkLayer("a", "Cut", redSquare) + blueSquare + `</svg>`, "layer:a", []string{redStroke},
		},
		"an equals sign": {
			inkscape + inkLayer("a", "x=1", redSquare) + blueSquare + `</svg>`, `layer:x\=1`, []string{redStroke},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, moves(sendPasses(t, test.svg, "--pass "+test.shapes+"=gel")))
		})
	}
}

func TestPassSummary(t *testing.T) {
	t.Parallel()

	svg := inkscape + inkLayer("a", "Cut", redSquare) + inkLayer("b", "Cut", redSquare) +
		inkLayer("c", "Notes", blueSquare) + `<line x1="50" y1="50" x2="60" y2="50"/></svg>`
	got := passDryRun(t, svg, "--pass layer:Cut=gel,repeat=2")

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "  Selects     layer:Cut (name shared by 2 layers)\n")
	assert.Contains(t, got.Stdout, "  Repeat      2\n")
	assert.Contains(t, got.Stdout, "Left out      1 shapes, #0000ff, layer Notes\n"+
		"              1 shapes, #000000, no layer\n")
}

func TestPassPicture(t *testing.T) {
	t.Parallel()

	files := artFiles(svgFile(redSquare + blueSquare))
	got := runWithFiles(t, "draw "+artFile+" --dry-run --pass red=gel --copies 2x1 --picture /work/out.svg", files)

	require.Equal(t, 0, got.Code, got.Stderr)

	picture, ok := files.Read("/work/out.svg")
	require.True(t, ok)
	assert.Contains(t, picture, "stroke=\"#ddd\" stroke-width=\"0.3\">\n"+
		"<polyline points=\"20,0 30,0 30,10 20,10 20,0\"/>\n<polyline points=\"50,0 60,0 60,10 50,10 50,0\"/>\n</g>")
}

func TestPassCopies(t *testing.T) {
	t.Parallel()

	sent := sendPasses(t, svgFile(redSquare+blueSquare), "--pass red=gel", "--pass blue=gel", "--copies 2x1")

	assert.Equal(t, []string{
		redStroke, "M0,600 D0,800 D200,800 D200,600 D0,600",
		blueStroke, "M0,1000 D0,1200 D200,1200 D200,1000 D0,1000",
	}, moves(sent))
}

func TestPassIdenticalShapes(t *testing.T) {
	t.Parallel()

	svg := svgFile(redSquare + `<rect width="10" height="10" fill="blue"/>`)
	got := passDryRun(t, svg, "--pass red=gel --pass blue=gel")

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "passes 1 and 2 have identical shapes (1 here), which are done in both")
	assert.Equal(t, []string{redStroke, redStroke}, moves(sendPasses(t, svg, "--pass red=gel", "--pass blue=gel")))
}

func TestPassRefused(t *testing.T) {
	t.Parallel()

	svg := inkscape + inkLayer("a", "Cut", redSquare) + blueSquare + `</svg>`

	tests := map[string]struct{ flags, want string }{
		"a shape in two passes": {
			"--pass red=gel --pass layer:Cut=gel",
			"--pass red=gel and --pass layer:Cut=gel select the same shapes, such as one of #ff0000, layer Cut",
		},
		"nothing selected": {
			"--pass green=gel",
			"--pass green=gel selects nothing in /work/art.svg\n  colors: #0000ff, #ff0000\n  layers: \"Cut\"",
		},
		"no such layer":      {"--pass layer:cut=gel", "selects nothing"},
		"a blade":            {"--pass red=gel --pass blue=vinyl", `the preset "vinyl" is for a blade`},
		"no such preset":     {"--pass red=ink", `there is no preset "ink"`},
		"with --preset":      {"--pass red=gel -p gel", "--pass can't be combined with --preset"},
		"with --force":       {"--pass red=gel --force 3", "--pass can't be combined with --preset, --force"},
		"with --speed":       {"--pass red=gel --speed 3", "--pass can't be combined"},
		"with --repeat":      {"--pass red=gel --repeat 3", "--pass can't be combined"},
		"no equals sign":     {"--pass red", "must be SHAPES=PRESET"},
		"no preset":          {"--pass red=", "names no preset"},
		"not a color":        {"--pass reddish=gel", `"reddish" isn't a CSS color name`},
		"a bad hex value":    {"--pass #ff00=gel", "isn't a CSS color name"},
		"no layer name":      {"--pass layer:=gel", "isn't a CSS color name"},
		"an unknown setting": {"--pass red=gel,depth=1", `"depth=1" isn't a setting of a pass`},
		"a bad value":        {"--pass red=gel,force=34", "force must be a whole number from 1 to 33"},
		"a setting twice":    {"--pass red=gel,speed=1,speed=2", "has speed twice"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := passDryRun(t, svg, test.flags)

			assert.NotEqual(t, 0, got.Code)
			assert.Contains(t, got.Stderr, test.want)
		})
	}
}

// The blue lines are only the same as the red square once they are joined.
func TestPassIdenticalOnceJoined(t *testing.T) {
	t.Parallel()

	svg := svgFile(redSquare + `<g stroke="blue"><line x2="10"/><line x1="10" x2="10" y2="10"/>` +
		`<line x1="10" y1="10" y2="10"/><line y1="10"/></g>`)
	got := passDryRun(t, svg, "--pass red=gel --pass blue=gel")

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "passes 1 and 2 have identical shapes (1 here)")
}

func TestPassBackslashBeforeEquals(t *testing.T) {
	t.Parallel()

	for written, name := range map[string]string{
		`Finish\\`:   `Finish\`,
		`a\b`:        `a\b`,
		`a\\b`:       `a\\b`,
		`a\\\=b`:     `a\=b`,
		`Finish\\\\`: `Finish\\`,
	} {
		svg := inkscape + inkLayer("a", name, redSquare) + blueSquare + `</svg>`
		got := passDryRun(t, svg, "--pass layer:"+written+"=gel")

		require.Equal(t, 0, got.Code, "%s: %s", written, got.Stderr)
		assert.Contains(t, got.Stdout, "  Selects     layer:"+name+"\n", written)
	}
}

// The ids that groundhog gives to layers without one begin this way, but a file's own may too.
func TestPassAuthoredID(t *testing.T) {
	t.Parallel()

	svg := svgFile(`<g id="groundhog-layer-0">` + redSquare + `</g>` + blueSquare)

	assert.Equal(t, []string{redStroke}, moves(sendPasses(t, svg, "--pass layer:groundhog-layer-0=gel")))
}

// Each pass has the line at 0.001, which is close enough to its other one to be dropped as a duplicate.
func TestPassIdenticalAmongNearDuplicates(t *testing.T) {
	t.Parallel()

	line := func(color, y string) string {
		return `<line stroke="` + color + `" x2="10" y1="` + y + `" y2="` + y + `"/>`
	}
	svg := svgFile(line("red", "0") + line("red", "0.001") + line("blue", "0.002") + line("blue", "0.001"))
	got := passDryRun(t, svg, "--pass red=gel --pass blue=gel")

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "passes 1 and 2 have identical shapes (1 here)")
}

// A layer's name comes before an id even if the layer is hidden, so that it can't pick another one.
func TestPassHiddenLayerName(t *testing.T) {
	t.Parallel()

	hidden := inkscape + `<g display="none">` + inkLayer("a", "Cut", redSquare) + `</g>`

	for name, svg := range map[string]string{
		"a layer's id": hidden + inkLayer("Cut", "Other", blueSquare) + `</svg>`,
		"a group's id": hidden + `<g id="Cut">` + blueSquare + `</g>` + redSquare + `</svg>`,
	} {
		got := passDryRun(t, svg, "--pass layer:Cut=gel")

		assert.NotEqual(t, 0, got.Code, name)
		assert.Contains(t, got.Stderr, "selects nothing", name)
	}
}

func TestPassUnnamedLayerWithStyleSheet(t *testing.T) {
	t.Parallel()

	svg := inkscape + `<style>rect { stroke-width: 2 }</style>` +
		`<g inkscape:groupmode="layer" inkscape:label="Cut">` + redSquare + `</g>` + blueSquare + `</svg>`

	assert.Equal(t, []string{redStroke}, moves(sendPasses(t, svg, "--pass layer:Cut=gel")))
}

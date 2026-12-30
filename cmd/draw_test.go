// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"math"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

const artFile = "/work/art.svg"

// svgFile returns an SVG of a 100 x 100 mm page, on which one unit is a millimeter.
func svgFile(content string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" ` +
		`width="100mm" height="100mm" viewBox="0 0 100 100">` + content + `</svg>`
}

// artFiles is penFiles with an SVG at artFile.
func artFiles(svg string) *sealeyetest.Files {
	return sealeyetest.NewFiles(map[string]string{
		configFile: usualMat, presetsDir + "gel.toml": penPreset, presetsDir + "vinyl.toml": vinylPreset,
		artFile: svg,
	})
}

func drawArt(t *testing.T, svg string) sealeyetest.Result {
	t.Helper()

	return runWithFiles(t, "draw "+artFile+" -p gel --dry-run", artFiles(svg))
}

func TestDrawSVGDryRun(t *testing.T) {
	t.Parallel()

	got := drawArt(t, svgFile(`<rect x="10" y="20" width="30" height="40"/>`))

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Pass 1        1 shapes, 140.0 mm of lines\n  Preset      gel\n")
	assert.Contains(t, got.Stdout, "\nSize          30 x 40 mm\n")
	assert.NotContains(t, got.Stdout, "warning")
}

// strokes draws an SVG on a fake cutter, and returns what was sent for its shapes.
func strokes(t *testing.T, svg string, flags ...string) []string {
	t.Helper()

	machine := cuttertest.WithPen()

	var got sealeyetest.Result

	synctest.Test(t, func(t *testing.T) {
		line := strings.Join(append([]string{"draw", artFile, "-p gel --yes"}, flags...), " ")
		got = runWithHost(t, hostWith(machine), line, artFiles(svg))
	})

	require.Equal(t, 0, got.Code, got.Stderr)
	assert.Empty(t, machine.Faults)

	sent := commands(machine.Commands())
	require.Greater(t, len(sent), 3)
	assert.Equal(t, setupCommands, sent[0])
	assert.Equal(t, finishCommands, sent[len(sent)-1])

	return sent[2 : len(sent)-1]
}

// A 10 mm square at 10,20: 20 units per mm, down the mat first.
const square = "M400,200 D400,400 D600,400 D600,200 D400,200"

// Each of these files holds the same square, in another way.
func TestDrawSVGPosition(t *testing.T) {
	t.Parallel()

	const rect = `<rect x="10" y="20" width="10" height="10"/>`

	page := func(attributes, content string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" ` + attributes + `>` + content + `</svg>`
	}

	tests := map[string]string{
		"plain":       svgFile(rect),
		"filled only": svgFile(`<rect x="10" y="20" width="10" height="10" fill="red"/>`),
		"stroked only": svgFile(
			`<rect x="10" y="20" width="10" height="10" fill="none" stroke="red" stroke-width="3"/>`,
		),
		"a path": svgFile(`<path d="M10 20 h10 v10 h-10 z"/>`),
		"transforms": svgFile(
			`<g transform="translate(10,0)"><rect width="5" height="5" transform="translate(0,20) scale(2)"/></g>`,
		),
		"a clone": svgFile(`<defs><rect id="a" width="10" height="10"/></defs><use xlink:href="#a" x="10" y="20"/>`),
		"a clone of a clone": svgFile(`<defs><rect id="a" width="10" height="10"/><use id="b" xlink:href="#a" x="4"/>` +
			`</defs><use xlink:href="#b" x="6" y="20"/>`),
		"a symbol": svgFile(`<symbol id="s" viewBox="0 0 1 1"><rect width="1" height="1"/></symbol>` +
			`<use xlink:href="#s" x="10" y="20" width="10" height="10"/>`),
		"nested groups": svgFile(`<g transform="translate(5,10)"><a><g transform="translate(5,10)">` +
			`<rect width="10" height="10"/></g></a></g>`),
		"a nested svg": svgFile(`<svg x="10" y="20" width="50" height="50" viewBox="0 0 5 5">` +
			`<rect width="1" height="1"/></svg>`),
		// Some programs clip everything to the page. This takes nothing away.
		"a clip around it": svgFile(`<clipPath id="page"><rect width="100" height="100"/></clipPath>` +
			`<g clip-path="url(#page)">` + rect + `</g>`),
		"another unit": page(`width="10cm" height="10cm" viewBox="0 0 1000 1000"`,
			`<rect x="100" y="200" width="100" height="100"/>`),
		"inches": page(`width="1in" height="2in"`, `<rect x="0.3937007874in" y="0.7874015748in" `+
			`width="0.3937007874in" height="0.3937007874in"/>`),
		"a shifted viewBox": page(`width="100mm" height="100mm" viewBox="-10 -20 100 100"`,
			`<rect width="10" height="10"/>`),
		"a document type": `<!DOCTYPE svg [<!ENTITY ten "10">]>` +
			svgFile(`<rect x="&ten;" y="20" width="&ten;" height="&ten;"/>`),
	}

	for name, svg := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, []string{square}, strokes(t, svg))
		})
	}
}

func TestDrawSVGShapes(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		content string
		want    []string
	}{
		"open lines, each on its own": {
			`<line x1="1" y1="2" x2="3" y2="4"/><polyline fill="none" stroke="black" points="5,5 6,5 6,6"/>`,
			[]string{"M40,20 D80,60", "M100,100 D100,120 D120,120"},
		},
		"a fill closes an open path": {
			`<path d="M1 1 L2 1 L2 2"/>`,
			[]string{"M20,20 D20,40 D40,40 D20,20"},
		},
		"parts of one path": {
			`<path d="M1 1 L2 1 M3 3 M4 4 L5 4 z L4 5"/>`,
			[]string{"M20,20 D20,40", "M80,80 D80,100 D80,80", "M80,80 D100,80"},
		},
		"hidden ones are left out": {
			`<style>.no { display: none }</style><rect class="no" width="1" height="1"/>` +
				`<g display="none"><rect width="1" height="1"/></g><rect visibility="hidden" width="1" height="1"/>` +
				`<g opacity="0"><rect width="1" height="1"/></g><rect opacity="0" width="1" height="1"/>` +
				`<style>/* rect { transform:translate(20px,0); clip-path:inset(1px) } */</style>` +
				`<foreignObject visibility="hidden" width="50" height="20"><div xmlns="http://www.w3.org/1999/xhtml">Hi</div></foreignObject>` +
				`<foreignObject opacity="0" width="50" height="20"><div xmlns="http://www.w3.org/1999/xhtml">Hi</div></foreignObject>` +
				`<g style="visibility: hidden"><flowRoot><flowPara>Hi</flowPara></flowRoot></g>` +
				`<rect fill="none" width="1" height="1"/><defs><rect width="1" height="1"/></defs>` +
				`<line x1="1" y1="1" x2="2" y2="1"/>`,
			[]string{"M20,20 D20,40"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, strokes(t, svgFile(test.content)))
		})
	}
}

// Every point of a circle's lines has to be on it, and the middle of each line within 0.02 mm, at the
// size on the page and not in the units of the file.
func TestDrawSVGCurves(t *testing.T) {
	t.Parallel()

	for name, svg := range map[string]string{
		"a circle":       svgFile(`<circle cx="50" cy="50" r="40"/>`),
		"a scaled one":   svgFile(`<circle cx="0.5" cy="0.5" r="0.4" transform="scale(100)"/>`),
		"quadratic ones": svgFile(`<path fill="none" stroke="black" d="M10 50 Q50 -30 90 50"/>`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sent := strings.Join(strokes(t, svg), " ") // a long shape takes more than one write
			require.Equal(t, 1, strings.Count(sent, "M"))

			var points [][2]float64 // across and down, in mm

			for command := range strings.FieldsSeq(sent) {
				var down, across float64

				_, err := fmt.Sscanf(command[1:], "%f,%f", &down, &across)
				require.NoError(t, err)
				points = append(points, [2]float64{across / 20, down / 20})
			}

			// Sent positions are rounded to 0.05 mm, which adds to how far off a line can seem.
			const rounding = 0.036

			for i := 1; i < len(points); i++ {
				x, y := (points[i-1][0]+points[i][0])/2, (points[i-1][1]+points[i][1])/2

				var off float64
				if name == "quadratic ones" {
					at := (x - 10) / 80 // across goes evenly along this curve
					off = math.Abs(y - (50 - 160*at*(1-at)))
					off /= math.Hypot(1, 2*(2*at-1))
				} else {
					off = math.Abs(math.Hypot(x-50, y-50) - 40)
				}

				assert.Less(t, off, 0.02+rounding, "line %d", i)
			}

			assert.Greater(t, len(points), 30)
		})
	}
}

func TestDrawSVGCompressed(t *testing.T) {
	t.Parallel()

	var compressed bytes.Buffer

	z := gzip.NewWriter(&compressed)
	_, err := z.Write([]byte(svgFile(`<rect x="10" y="20" width="10" height="10"/>`)))
	require.NoError(t, err)
	require.NoError(t, z.Close())

	assert.Equal(t, []string{square}, strokes(t, compressed.String()))
}

// What can't be drawn stops the job, and every problem is listed.
func TestDrawSVGProblems(t *testing.T) {
	t.Parallel()

	const (
		text     = "text can't be drawn (%s); turn it into paths, in Inkscape with Path > Object to Path"
		clip     = "clipping isn't supported (%s); release the clip and trim the paths themselves"
		mask     = "masks aren't supported (%s); release the mask and trim the paths themselves"
		filtered = "filters aren't supported (%s); remove the filter, in Inkscape with Filters > Remove Filters"
		rect     = `<rect width="10" height="10"/>`
		defs     = `<clipPath id="c"><rect width="5" height="5"/></clipPath>` +
			`<clipPath id="round"><circle cx="50" cy="50" r="50"/></clipPath>` +
			`<mask id="m"><rect width="5" height="5" fill="white"/></mask>` +
			`<filter id="f"><feOffset dx="20"/></filter>`
	)

	tests := map[string]struct {
		content string
		want    []string
	}{
		"text": {`<text id="t" y="10">Hi</text>`, []string{fmt.Sprintf(text, `1 here: "t"`)}},
		"a filter": {
			defs + `<rect id="r" width="10" height="10" filter="url(#f)"/>`,
			[]string{fmt.Sprintf(filtered, `1 here: "r"`)},
		},
		"foreign text that shows itself again": {
			`<g visibility="hidden"><foreignObject id="f" width="50" height="20">` +
				`<div xmlns="http://www.w3.org/1999/xhtml" style="visibility: visible">Hi</div></foreignObject></g>`,
			[]string{fmt.Sprintf(text, `1 here: "f"`)},
		},
		"text in a missing font": {
			rect + `<text y="10" font-family="No Such Font">Hi</text>`, []string{fmt.Sprintf(text, "1 here")},
		},
		"letters that no font here has": {
			`<text y="10" font-family="x">漢字</text>`, []string{fmt.Sprintf(text, "1 here")},
		},
		"a clip": {
			`<rect id="r" clip-path="url(#c)" width="10" height="10"/>`,
			[]string{fmt.Sprintf(clip, `1 here: "r"`)},
		},
		"a clip that isn't a rectangle": {
			`<g id="g" clip-path="url(#round)">` + rect + `</g>`, []string{fmt.Sprintf(clip, `1 here: "g"`)},
		},
		"a nested svg that is too small": {
			`<svg width="5" height="5">` + rect + `</svg>`, []string{fmt.Sprintf(clip, "1 here")},
		},
		"a mask": {`<g id="g" mask="url(#m)">` + rect + `</g>`, []string{fmt.Sprintf(mask, `1 here: "g"`)}},
		"all of them": {
			`<text id="a">a</text><text id="b" y="9">b</text><rect id="r" clip-path="url(#c)" width="9" height="9"/>` +
				`<rect id="s" mask="url(#m)" width="9" height="9"/>`,
			[]string{
				fmt.Sprintf(text, `2 here: "a", "b"`),
				fmt.Sprintf(clip, `1 here: "r"`),
				fmt.Sprintf(mask, `1 here: "s"`),
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := drawArt(t, svgFile(defs+test.content))

			assert.Equal(t, 1, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Contains(t, got.Stderr, artFile+" can't be drawn:")

			for _, want := range test.want {
				assert.Contains(t, got.Stderr, want)
			}
		})
	}
}

// Hidden content is no problem, because it isn't drawn anyway.
func TestDrawSVGHiddenProblems(t *testing.T) {
	t.Parallel()

	got := drawArt(t, svgFile(
		`<clipPath id="c"><rect width="1" height="1"/></clipPath><rect width="10" height="10"/>`+
			`<g display="none"><text>a</text><rect clip-path="url(#c)" width="9" height="9"/></g>`+
			`<text visibility="hidden">b</text><text fill="none">c</text><text> </text><defs><text>d</text></defs>`+
			`<rect visibility="hidden" clip-path="url(#c)" width="9" height="9"/>`,
	))

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.NotContains(t, got.Stdout, "warning")
}

func TestDrawSVGImages(t *testing.T) {
	t.Parallel()

	const embedded = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9Q" +
		"DwADhgGAWjR9awAAAABJRU5ErkJggg=="

	got := drawArt(t, svgFile(`<rect width="10" height="10"/><image width="50" height="50" xlink:href="`+embedded+
		`"/><image width="50" height="50" xlink:href="photo.png"/>`+
		`<image visibility="hidden" width="5" height="5" xlink:href="photo.png"/>`))

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Size          10 x 10 mm\n")
	assert.Contains(t, got.Stdout, "warning: images are left out (2 here); only outlines can be drawn\n")
}

func TestDrawSVGPageSize(t *testing.T) {
	t.Parallel()

	const (
		inkscape = ` xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" inkscape:version=`
		old      = inkscape + `"0.91 r13725"`
		current  = inkscape + `"1.4.2 (ebf0e940, 2025-05-08)"`
		noSize   = "warning: the SVG has no physical size, so it's read at 96 px per inch: the page is "
		oldSize  = "warning: the SVG is from Inkscape 0.91, which had 90 px per inch, so it's read at 90 dpi: the page is "
	)

	tests := map[string]struct {
		root    string // the attributes of the svg element
		size    string // of a rectangle that is 960 x 480 units
		warning string // none if empty
	}{
		"pixels":            {`width="960" height="960"`, "254 x 127", noSize + "254 x 254 mm"},
		"px":                {`width="960px" height="960px"`, "254 x 127", noSize + "254 x 254 mm"},
		"only a viewBox":    {`viewBox="0 0 960 960"`, "254 x 127", noSize + "254 x 254 mm"},
		"a percentage":      {`width="100%" height="100%" viewBox="0 0 960 960"`, "254 x 127", noSize + "254 x 254 mm"},
		"nothing":           {``, "254 x 127", noSize + "254 x 127 mm"},
		"a current one":     {`width="960" height="960"` + current, "254 x 127", noSize + "254 x 254 mm"},
		"old, in pixels":    {`width="960" height="960"` + old, "270.93 x 135.47", oldSize + "270.93 x 270.93 mm"},
		"old, no viewBox":   {`width="254mm" height="254mm"` + old, "270.93 x 135.47", oldSize + "254 x 254 mm"},
		"old, both given":   {`width="96mm" height="96mm" viewBox="0 0 960 960"` + old, "96 x 48", ""},
		"a physical size":   {`width="96mm" height="96mm" viewBox="0 0 960 960"`, "96 x 48", ""},
		"no viewBox needed": {`width="254mm" height="254mm"`, "254 x 127", ""},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := drawArt(t, `<svg xmlns="http://www.w3.org/2000/svg" `+test.root+
				`><rect width="960" height="480"/></svg>`)

			assert.Equal(t, 0, got.Code, got.Stderr)
			assert.Contains(t, got.Stdout, "\nSize          "+test.size+" mm\n")

			if test.warning == "" {
				assert.NotContains(t, got.Stdout, "warning")
			} else {
				assert.Contains(t, got.Stdout, test.warning+"\n")
			}
		})
	}
}

// The warnings about the artwork are shown above the question, with those about the cutter.
func TestDrawSVGWarnsBeforeAsking(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	machine.Tools = " 2, 0"

	var got sealeyetest.Result

	synctest.Test(t, func(t *testing.T) {
		got = runWithHost(
			t, hostWith(machine), "draw "+artFile+" -p gel --ignore-tool-check",
			artFiles(`<svg xmlns="http://www.w3.org/2000/svg"><rect width="9" height="9"/></svg>`),
			sealeyetest.Terminal(), sealeyetest.Stdin("n\n"),
		)
	})

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "warning: the SVG has no physical size")
	assert.Contains(t, got.Stderr, "warning: holder 1 reports AutoBlade, but the job needs a pen\n"+penQuestion)
	assert.Empty(t, machine.Commands(), "only queries may be sent")
}

// Each of these is refused before the cutter is even opened.
func TestDrawSVGRefused(t *testing.T) {
	t.Parallel()

	square := svgFile(`<rect x="10" y="20" width="10" height="10"/>`)

	tests := map[string]struct {
		svg, args, want string
	}{
		"a blade preset": {square, "-p vinyl", `the preset "vinyl" is for a blade; draw needs one for a pen`},
		"no preset":      {square, "", "--preset"},
		"nothing visible": {
			svgFile(`<g display="none"><rect width="9" height="9"/></g><rect fill="none" width="9" height="9"/>`),
			"-p gel", "there is nothing to draw",
		},
		"an empty page":     {svgFile(""), "-p gel", "there is nothing to draw"},
		"only an empty one": {svgFile(`<path d="M5 5"/>`), "-p gel", "there is nothing to draw"},
		"left of the page":  {svgFile(`<rect x="-1" width="9" height="9"/>`), "-p gel", "covers -1 to 8 mm across"},
		"moved off the mat": {square, "-p gel --offset 285,0", "covers 295 to 305 mm across"},
		"not XML":           {"hello", "-p gel", artFile + ": reading the SVG"},
		"not an SVG":        {"<html/>", "-p gel", artFile + ": reading the SVG"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			host := hostWith(cuttertest.WithPen())
			got := runWithHost(t, host, "draw "+artFile+" --yes "+test.args, artFiles(test.svg))

			assert.NotEqual(t, 0, got.Code)
			assert.Contains(t, got.Stderr, test.want)
			assert.Empty(t, host.opened)
		})
	}
}

// A rectangle on the very edge of the mat fits, though the library's numbers aren't exact.
func TestDrawSVGAtTheEdge(t *testing.T) {
	t.Parallel()

	got := drawArt(t, `<svg xmlns="http://www.w3.org/2000/svg" width="304.8mm" height="304.8mm" `+
		`viewBox="0 0 1000 1000"><rect width="1000" height="1000"/></svg>`)

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Contains(t, got.Stdout, "Size          304.8 x 304.8 mm")
}

func TestDrawSVGWithoutAFile(t *testing.T) {
	t.Parallel()

	got := runWithFiles(t, "draw /work/none.svg -p gel -n", artFiles(""))

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "reading the artwork")
}

// The library leaves these out or draws them in the wrong place, without saying so.
func TestDrawSVGWhatTheLibraryMisses(t *testing.T) {
	t.Parallel()

	const (
		rect = `<rect width="10" height="10"/>`
		text = "text can't be drawn (1 here"
		css  = "CSS transforms aren't read (1 here"
		clip = "clipping isn't supported (1 here"
		flow = `<flowRoot><flowRegion><rect width="50" height="50"/></flowRegion><flowPara>Hi</flowPara></flowRoot>`
		html = `<foreignObject width="50" height="9"><p xmlns="http://www.w3.org/1999/xhtml">Hi</p></foreignObject>`
	)

	tests := map[string]struct {
		content string
		want    string // the problem; none if the file is fine
	}{
		"flowed text": {flow, text},
		"HTML":        {html, text},
		"hidden flowed text": {
			`<g display="none">` + flow + `</g><g style="display: none">` + html + `</g><defs>` + flow + `</defs>`, "",
		},
		"empty flowed text": {
			`<flowRoot><flowRegion><rect width="5" height="5"/></flowRegion><flowPara/></flowRoot>`, "",
		},
		"HTML for another viewer": {
			`<switch><foreignObject requiredExtensions="x"><b>a</b></foreignObject></switch>`,
			"",
		},
		"a transform in a style": {`<rect style="fill:red; transform: translate(40px,0)" width="9" height="9"/>`, css},
		"a transform in a sheet": {`<style>rect { transform: rotate(45deg) }</style>`, css},
		"no transform":           {`<rect style="transform:none;text-transform:uppercase" width="9" height="9"/>`, ""},
		"a clip without a path":  {`<rect style="clip-path: inset(50%)" width="9" height="9"/>`, clip},
		"a clip inside a clip": {
			`<clipPath id="in"><rect width="1" height="1"/></clipPath>` +
				`<clipPath id="out"><rect width="100" height="100" clip-path="url(#in)"/></clipPath>` +
				`<rect clip-path="url(#out)" width="9" height="9"/>`,
			clip,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := drawArt(t, svgFile(rect+test.content))

			if test.want == "" {
				assert.Equal(t, 0, got.Code, got.Stderr)

				return
			}

			assert.Equal(t, 1, got.Code, got.Stdout)
			assert.Contains(t, got.Stderr, test.want)
		})
	}
}

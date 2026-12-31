// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/asphaltbuffet/groundhog/internal/artwork"
	"github.com/asphaltbuffet/groundhog/internal/config"
	"github.com/asphaltbuffet/groundhog/internal/job"
)

const layerPrefix = "layer:"

// passFlag reads SHAPES=PRESET[,SETTING=N...]: which shapes a pass has, and what it does them with.
type passFlag struct {
	text      string // as the user wrote it
	selects   string // SHAPES, with "\=" read as "="
	color     string // as "#rrggbb", or "" if the shapes are chosen by layer
	layer     string
	preset    string
	overrides overrides
}

func (p *passFlag) UnmarshalText(text []byte) error {
	flag := passFlag{text: string(text)}

	selects, rest, found := cutShapes(flag.text)
	if !found {
		return errors.New("must be SHAPES=PRESET[,SETTING=N...], such as red=pen or layer:Outline=pen,force=12")
	}

	flag.selects = selects

	if name, ok := strings.CutPrefix(flag.selects, layerPrefix); ok && name != "" {
		flag.layer = name
	} else if flag.color, ok = artwork.ParseColor(flag.selects); !ok {
		return fmt.Errorf("%q isn't a CSS color name, a hex color such as #ff0000 or layer:NAME", flag.selects)
	}

	preset, settings, more := strings.Cut(rest, ",")
	if preset == "" {
		return errors.New("names no preset after the \"=\"")
	}

	flag.preset = preset

	if more {
		for setting := range strings.SplitSeq(settings, ",") {
			if err := flag.overrides.read(setting); err != nil {
				return err
			}
		}
	}

	*p = flag

	return nil
}

// cutShapes splits a --pass at the "=" that ends the shapes. Right before an "=", two backslashes stand for
// one, and one more makes the "=" part of a name. Other backslashes are as they are.
func cutShapes(text string) (string, string, bool) {
	var shapes strings.Builder

	for {
		before, after, found := strings.Cut(text, "=")
		if !found {
			return "", "", false
		}

		name := strings.TrimRight(before, `\`)
		slashes := len(before) - len(name)
		shapes.WriteString(name + strings.Repeat(`\`, slashes/2)) //nolint:mnd // each pair stands for one

		if slashes%2 == 0 {
			return shapes.String(), after, true
		}

		shapes.WriteString("=")
		text = after
	}
}

// read reads one setting of a pass, such as force=12.
func (o *overrides) read(setting string) error {
	name, text, _ := strings.Cut(setting, "=")

	var (
		value  **int
		lo, hi int
	)

	switch name {
	case "force":
		value, lo, hi = &o.Force, config.MinForce, config.MaxForce
	case "speed":
		value, lo, hi = &o.Speed, config.MinSpeed, config.MaxSpeed
	case "repeat":
		value, lo, hi = &o.Repeat, config.MinRepeat, config.MaxRepeat
	default:
		return fmt.Errorf("%q isn't a setting of a pass; those are force=N, speed=N and repeat=N", setting)
	}

	n, err := strconv.Atoi(text)

	switch {
	case *value != nil:
		return fmt.Errorf("has %s twice", name)
	case err != nil || n < lo || n > hi:
		return fmt.Errorf("%s must be a whole number from %d to %d", name, lo, hi)
	}

	*value = &n

	return nil
}

// requests returns what the job's passes are made from, and the shapes that none of them has. Without
// --pass, one pass has every shape. Identical shapes in two passes are added to the artwork's warnings.
func (in *drawInput) requests(art *artwork.Artwork) ([]passRequest, []artwork.Shape, error) {
	painted := art.Painted()

	if len(in.Passes) == 0 {
		all := passRequest{preset: in.Preset, overrides: in.Overrides, pass: tidy(painted, in.NoJoin)}

		return []passRequest{all}, nil, nil
	}

	var (
		requests []passRequest
		taken    = make([]int, len(painted)) // the number of the pass that has each shape, or 0
		chosen   [][]job.Shape               // each pass's shapes, before they are joined
	)

	for i, flag := range in.Passes {
		var (
			indices []int
			layers  int
		)

		if flag.layer != "" {
			indices, layers = art.InLayer(flag.layer)
		} else {
			indices = art.WithColor(flag.color)
		}

		if len(indices) == 0 {
			return nil, nil, selectsNothing(*art, in.File, flag)
		}

		own := make([]job.PaintedShape, 0, len(indices))
		shapes := make([]job.Shape, 0, len(indices))

		for _, at := range indices {
			if first := taken[at]; first != 0 {
				return nil, nil, fmt.Errorf(
					"--pass %s and --pass %s select the same shapes, such as one of %s; a shape can only be in one pass",
					printable(in.Passes[first-1].text),
					printable(flag.text),
					describeKind(art.Shapes[at].Color, layerName(art.Shapes[at])),
				)
			}

			taken[at] = i + 1
			own = append(own, painted[at])
			shapes = append(shapes, painted[at].Shape)
		}

		pass := tidy(own, in.NoJoin)
		pass.Selects, pass.Layers = flag.selects, layers

		// Compared before joining, which can hide a duplicate in a longer shape, and after, which can make one.
		for first, others := range chosen {
			if n := max(job.Shared(others, shapes), job.Shared(requests[first].pass.Shapes, pass.Shapes)); n > 0 {
				art.Warnings = append(art.Warnings, fmt.Sprintf(
					"passes %d and %d have identical shapes (%d here), which are done in both", first+1, i+1, n,
				))
			}
		}

		chosen = append(chosen, shapes)
		requests = append(requests, passRequest{preset: flag.preset, overrides: flag.overrides, pass: pass})
	}

	var leftOut []artwork.Shape

	for at, pass := range taken {
		if pass == 0 {
			leftOut = append(leftOut, art.Shapes[at])
		}
	}

	return requests, leftOut, nil
}

// describeKind says what shapes can be selected by: their color and layer, either of which may be "".
func describeKind(color, layer string) string {
	if color == "" {
		color = "no color"
	}

	if layer == "" {
		return color + ", no layer"
	}

	return color + ", layer " + printable(layer)
}

// layerName returns the name of the layer that a shape counts as being in, or "".
func layerName(shape artwork.Shape) string {
	if layer := shape.Layer(); layer != nil {
		return layer.Name
	}

	return ""
}

// selectsNothing is the error of a pass without shapes. It lists what the file has to choose from.
func selectsNothing(art artwork.Artwork, path string, flag passFlag) error {
	var colors, layers []string

	for _, color := range countColors(art.Shapes) {
		if color.Color != "" {
			colors = append(colors, color.Color)
		}
	}

	for _, layer := range countLayers(art.Shapes) {
		layers = append(layers, strconv.Quote(layer.Name))
	}

	list := func(names []string) string {
		if len(names) == 0 {
			return "none"
		}

		return strings.Join(names, ", ")
	}

	return fmt.Errorf("--pass %s selects nothing in %s\n  colors: %s\n  layers: %s",
		printable(flag.text), printable(path), list(colors), list(layers))
}

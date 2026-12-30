// SPDX-License-Identifier: GPL-3.0-or-later

package artwork

import (
	"encoding/hex"
	"fmt"
	"image/color"
	"slices"
	"strings"

	"golang.org/x/image/colornames"
)

// ParseColor returns a CSS color name or a hex value, such as "red", "#f00" or "#ff0000", as a shape's
// color is written.
func ParseColor(text string) (string, bool) {
	name := strings.ToLower(text)

	digits, isHex := strings.CutPrefix(name, "#")
	if !isHex {
		rgba, ok := colornames.Map[name]
		if name == "rebeccapurple" { // newer than the list
			rgba, ok = color.RGBA{R: 0x66, G: 0x33, B: 0x99, A: 0xff}, true //nolint:mnd // its value in CSS
		}

		return fmt.Sprintf("#%02x%02x%02x", rgba.R, rgba.G, rgba.B), ok
	}

	const short, long = 3, 6 // digits in #rgb and #rrggbb

	if len(digits) == short {
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
	}

	_, err := hex.DecodeString(digits)

	return "#" + digits, err == nil && len(digits) == long
}

// WithColor returns which shapes have a color, as [ParseColor] writes it.
func (a Artwork) WithColor(color string) []int {
	return a.where(func(shape Shape) bool { return shape.Color == color })
}

// InLayer returns which shapes are in a layer of the given name, at any depth, and how many layers those
// are. Inkscape layers of that name are looked for first, and only without one the groups with that id.
func (a Artwork) InLayer(name string) ([]int, int) {
	matches := func(layer *Layer) bool { return layer.Inkscape && layer.Name == name }
	if !slices.ContainsFunc(a.Shapes, func(s Shape) bool { return slices.ContainsFunc(s.Layers, matches) }) {
		matches = func(layer *Layer) bool { return layer.ID == name }
	}

	found := map[*Layer]bool{}
	shapes := a.where(func(shape Shape) bool {
		in := false

		for _, layer := range shape.Layers {
			if matches(layer) {
				found[layer], in = true, true
			}
		}

		return in
	})

	return shapes, len(found)
}

// where returns the indices of the shapes that pass the test.
func (a Artwork) where(test func(Shape) bool) []int {
	var found []int

	for i, shape := range a.Shapes {
		if test(shape) {
			found = append(found, i)
		}
	}

	return found
}

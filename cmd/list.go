// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/artwork"
	"github.com/asphaltbuffet/groundhog/internal/job"
)

// ArtworkList is what a file holds, for choosing shapes from it.
type ArtworkList struct {
	Page     Size             `json:"page_mm"`
	Size     Size             `json:"size_mm"` // of what the shapes cover
	Shapes   int              `json:"shapes"`
	Length   float64          `json:"length_mm"`
	Skipped  Skipped          `json:"skipped"`
	Colors   []ColorCount     `json:"colors"`
	Layers   []LayerCount     `json:"layers"`
	Problems []string         `json:"problems"` // each with its fix
	Warnings sealeye.Warnings `json:"warnings"`
}

// ColorCount is how many shapes have a color.
type ColorCount struct {
	Color  string `json:"color"` // "#rrggbb", or "" for a gradient or a pattern
	Shapes int    `json:"shapes"`
}

// LayerCount is how many shapes are in the layers of one name.
type LayerCount struct {
	Name   string `json:"name"`
	Shapes int    `json:"shapes"`
	Layers int    `json:"layers"` // how many layers share the name
}

func newArtworkList(art artwork.Artwork) *ArtworkList {
	width, height := art.Extent()
	all := job.Pass{Shapes: art.Outlines()}

	return &ArtworkList{
		Page:     Size{Width: roundLength(art.Width), Height: roundLength(art.Height)},
		Size:     Size{Width: roundLength(width), Height: roundLength(height)},
		Shapes:   len(art.Shapes),
		Length:   roundLength(all.Length()),
		Skipped:  Skipped{Hidden: art.Hidden, Unpainted: art.Unpainted},
		Colors:   countColors(art.Shapes),
		Layers:   countLayers(art.Shapes),
		Problems: append([]string{}, art.Problems...), // [] in JSON, not null
		Warnings: art.Warnings,
	}
}

// countColors returns the colors in order, with the shapes that have none last.
func countColors(shapes []artwork.Shape) []ColorCount {
	counts := map[string]int{}
	for _, shape := range shapes {
		counts[shape.Color]++
	}

	colors := make([]ColorCount, 0, len(counts))
	for color, count := range counts {
		colors = append(colors, ColorCount{Color: color, Shapes: count})
	}

	none := func(c ColorCount) int {
		if c.Color == "" {
			return 1
		}

		return 0
	}

	slices.SortFunc(colors, func(a, b ColorCount) int {
		return cmp.Or(cmp.Compare(none(a), none(b)), cmp.Compare(a.Color, b.Color))
	})

	return colors
}

// countLayers returns the layers that have shapes, Inkscape's first, then in the order of their first shapes.
func countLayers(shapes []artwork.Shape) []LayerCount {
	var (
		names    []string
		inkscape = map[string]bool{}
		counts   = map[string]int{}
		byName   = map[string]map[*artwork.Layer]bool{}
	)

	for _, shape := range shapes {
		counted := map[string]bool{} // a shape in two layers of one name is one shape

		for _, layer := range shape.Layers {
			if byName[layer.Name] == nil {
				names = append(names, layer.Name)
				byName[layer.Name] = map[*artwork.Layer]bool{}
				inkscape[layer.Name] = layer.Inkscape
			}

			byName[layer.Name][layer] = true

			if !counted[layer.Name] {
				counted[layer.Name] = true
				counts[layer.Name]++
			}
		}
	}

	layers := make([]LayerCount, 0, len(names))

	for _, isInkscape := range []bool{true, false} {
		for _, name := range names {
			if inkscape[name] == isInkscape {
				layers = append(layers, LayerCount{Name: name, Shapes: counts[name], Layers: len(byName[name])})
			}
		}
	}

	return layers
}

// WriteText prints what the file holds.
func (l ArtworkList) WriteText(w io.Writer) error {
	var text strings.Builder

	line := func(label, format string, args ...any) {
		fmt.Fprintf(&text, "%-14s%s\n", label, fmt.Sprintf(format, args...))
	}

	line("Page", "%s x %s mm", decimal(l.Page.Width), decimal(l.Page.Height))
	line("Size", "%s x %s mm", decimal(l.Size.Width), decimal(l.Size.Height))
	line("Shapes", "%d, %.1f mm of lines", l.Shapes, l.Length)

	if skipped := l.Skipped.text(); skipped != "" {
		line("Skipped", "%s", skipped)
	}

	if len(l.Colors) > 0 {
		text.WriteString("\nColors\n")
	}

	for _, color := range l.Colors {
		line("  "+cmp.Or(color.Color, "no color"), "%d shapes", color.Shapes)
	}

	if len(l.Layers) > 0 {
		text.WriteString("\nLayers\n")
	}

	for _, layer := range l.Layers {
		shared := ""
		if layer.Layers > 1 {
			shared = fmt.Sprintf(", name shared by %d layers", layer.Layers)
		}

		// A long name still needs a space before its count.
		line("  "+printable(layer.Name)+" ", "%d shapes%s", layer.Shapes, shared)
	}

	if len(l.Problems) > 0 {
		text.WriteString("\nProblems\n  " + strings.Join(l.Problems, "\n  ") + "\n")
	}

	if len(l.Warnings) > 0 {
		text.WriteString("\n")
	}

	// The warnings are styled for w, so they are printed to it and not collected with the rest.
	_, err := io.WriteString(w, text.String())
	if err == nil {
		err = l.Warnings.Print(w)
	}

	if err != nil {
		return fmt.Errorf("printing the list: %w", err)
	}

	return nil
}

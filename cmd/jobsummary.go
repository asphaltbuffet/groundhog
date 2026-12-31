// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/artwork"
	"github.com/asphaltbuffet/groundhog/internal/job"
)

const startingPosition = `The job starts from the cutter's current origin, which groundhog can't check. Unload and reload the mat if
the last job didn't finish cleanly, or if you aren't sure.`

// JobSummary is what a job will do.
type JobSummary struct {
	Passes           []PassSummary    `json:"passes"`
	Mat              string           `json:"mat"`
	Scale            float64          `json:"scale"`
	Rotate           float64          `json:"rotate_deg"` // clockwise
	Offset           Offset           `json:"offset_mm"`
	Copies           Copies           `json:"copies"`
	Gap              float64          `json:"gap_mm"`               // between copies
	Size             Size             `json:"size_mm"`              // of all copies together
	Correction       *Scaling         `json:"correction,omitempty"` // of the scale, if any
	Material         *Material        `json:"material,omitempty"`   // the least that the job needs, if it says
	Skipped          Skipped          `json:"skipped"`              // what of the artwork is left out
	LeftOut          []LeftOut        `json:"left_out,omitempty"`   // the shapes that no pass selects
	Joined           Joined           `json:"joined"`               // the open lines that were joined
	JoiningOff       bool             `json:"joining_off"`          // by --no-join
	Dropped          int              `json:"dropped"`              // duplicate shapes that are left out
	Tools            []Tool           `json:"tools,omitempty"`      // what the holders have; not known in a dry run
	StartingPosition string           `json:"starting_position"`    // what the user must know about it
	Warnings         sealeye.Warnings `json:"warnings"`
}

// Scaling is what lengths are multiplied by, across and down.
type Scaling struct {
	Across float64 `json:"across"`
	Down   float64 `json:"down"`
}

// Material is the smallest material for a job, and the common paper that fits.
type Material struct {
	Width  float64 `json:"width_mm"`
	Height float64 `json:"height_mm"`
	Paper  string  `json:"paper"`
}

// addArtwork adds what the artwork file tells about a job that was made from it. Left out are its shapes
// that no pass has.
func addArtwork(s *JobSummary, art artwork.Artwork, leftOut []artwork.Shape) {
	s.Warnings = art.Warnings
	s.LeftOut = countLeftOut(leftOut)
	s.Skipped = Skipped{Hidden: art.Hidden, Unpainted: art.Unpainted}
}

// PassSummary is what one pass of a job will do, with its final settings.
type PassSummary struct {
	Selects string `json:"selects,omitempty"` // what chose the shapes; not there for every shape
	Layers  int    `json:"layers,omitempty"`  // how many layers share that name

	Preset string  `json:"preset"`
	Tool   string  `json:"tool"`
	Holder int     `json:"holder"`
	Force  int     `json:"force"`
	Speed  int     `json:"speed_cm_s"`
	Repeat int     `json:"repeat"`
	Shapes int     `json:"shapes"`
	Length float64 `json:"length_mm"` // of all shapes together, each counted once
}

// Skipped counts what of the artwork no job uses.
type Skipped struct {
	Hidden    int `json:"hidden"`
	Unpainted int `json:"unpainted"` // neither stroked nor filled
}

func (s Skipped) text() string {
	var parts []string

	if s.Hidden > 0 {
		parts = append(parts, fmt.Sprintf("%d hidden", s.Hidden))
	}

	if s.Unpainted > 0 {
		parts = append(parts, fmt.Sprintf("%d with neither stroke nor fill", s.Unpainted))
	}

	return strings.Join(parts, ", ")
}

// LeftOut counts the shapes of one color and layer that no pass selects.
type LeftOut struct {
	Color  string `json:"color"` // "#rrggbb", or "" for a gradient or a pattern
	Layer  string `json:"layer"` // "" for none
	Shapes int    `json:"shapes"`
}

// countLeftOut counts the shapes by color and layer, in the order of their first shapes.
func countLeftOut(shapes []artwork.Shape) []LeftOut {
	var counts []LeftOut

	for _, shape := range shapes {
		kind := LeftOut{Color: shape.Color, Layer: layerName(shape)}

		at := slices.IndexFunc(counts, func(c LeftOut) bool { return c.Color == kind.Color && c.Layer == kind.Layer })
		if at < 0 {
			at, counts = len(counts), append(counts, kind)
		}

		counts[at].Shapes++
	}

	return counts
}

// Joined counts the lines that were joined, and the shapes that they became.
type Joined struct {
	Lines int `json:"lines"`
	Into  int `json:"into"`
}

// Offset is how far a job is moved from the top-left corner of the cutting area.
type Offset struct {
	Across float64 `json:"across"`
	Down   float64 `json:"down"`
}

// Copies is how many times the artwork is made, across and down.
type Copies struct {
	Columns int `json:"columns"`
	Rows    int `json:"rows"`
}

// Size is how much of the mat a job covers.
type Size struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func newJobSummary(j job.Job) JobSummary {
	width, height := j.Size()
	columns, rows := j.Placement.Grid()

	summary := JobSummary{
		Mat:              j.Mat.Name,
		Scale:            cmp.Or(j.Placement.Scale, 1),
		Rotate:           j.Placement.Rotate,
		Copies:           Copies{Columns: columns, Rows: rows},
		Gap:              j.Placement.Gap,
		Offset:           Offset{Across: j.Placement.Offset.X, Down: j.Placement.Offset.Y},
		Size:             Size{Width: roundLength(width), Height: roundLength(height)},
		StartingPosition: strings.ReplaceAll(startingPosition, "\n", " "),
	}

	if !j.Correction.IsNone() {
		factors := Scaling(j.Correction.Factors())
		summary.Correction = &factors
	}

	var cleanup job.Cleanup

	for _, pass := range j.Passes {
		cleanup.Add(pass.Cleanup)

		summary.Passes = append(summary.Passes, PassSummary{
			Selects: pass.Selects, Layers: pass.Layers,
			Preset: pass.Preset, Tool: pass.Tool.Name, Holder: pass.Tool.Holder,
			Force: pass.Force, Speed: pass.Speed, Repeat: pass.Repeat,
			Shapes: len(pass.Shapes), Length: roundLength(pass.Length()),
		})
	}

	summary.Joined = Joined{Lines: cleanup.Joined, Into: cleanup.Into}
	summary.JoiningOff, summary.Dropped = cleanup.NoJoin, cleanup.Dropped

	return summary
}

// roundLength rounds a calculated length to 0.01 mm, which is finer than the cutter's own steps.
func roundLength(length float64) float64 {
	const perMM = 100

	return math.Round(length*perMM) / perMM
}

// decimal writes a length with as many digits as it needs.
func decimal(length float64) string { return strconv.FormatFloat(length, 'f', -1, 64) }

// writeScaleAndMaterial prints the scale correction and the material, if there is anything to say.
func (s JobSummary) writeScaleAndMaterial(line func(label, format string, args ...any)) {
	if c := s.Correction; c != nil {
		line("Correction", "%s across, %s down", decimal(c.Across), decimal(c.Down))
	}

	if m := s.Material; m != nil {
		line("Material", "at least %s x %s mm: %s", decimal(m.Width), decimal(m.Height), m.Paper)
	}
}

// WriteText prints the passes, what they share, and what the user should know before the job starts.
func (s JobSummary) WriteText(w io.Writer) error {
	var text strings.Builder

	line := func(label, format string, args ...any) {
		fmt.Fprintf(&text, "%-14s%s\n", label, fmt.Sprintf(format, args...))
	}

	for i, pass := range s.Passes {
		line(fmt.Sprintf("Pass %d", i+1), "%d shapes, %.1f mm of lines", pass.Shapes, pass.Length)
		if pass.Selects != "" {
			shared := ""
			if pass.Layers > 1 {
				shared = fmt.Sprintf(" (name shared by %d layers)", pass.Layers)
			}

			line("  Selects", "%s%s", printable(pass.Selects), shared)
		}

		line("  Preset", "%s", pass.Preset)
		line("  Tool", "%s in holder %d", pass.Tool, pass.Holder)
		line("  Force", "%d", pass.Force)
		line("  Speed", "%d cm/s", pass.Speed)
		line("  Repeat", "%d", pass.Repeat)
	}

	line("Mat", "%s", s.Mat)

	if s.Scale != 1 {
		line("Scale", "%s times", decimal(s.Scale))
	}

	if s.Rotate != 0 {
		line("Rotation", "%s degrees clockwise", decimal(s.Rotate))
	}

	line("Offset", "%s mm across, %s mm down", decimal(s.Offset.Across), decimal(s.Offset.Down))

	if s.Copies != (Copies{Columns: 1, Rows: 1}) {
		line("Copies", "%d across x %d down, %s mm apart", s.Copies.Columns, s.Copies.Rows, decimal(s.Gap))
	}

	line("Size", "%s x %s mm", decimal(s.Size.Width), decimal(s.Size.Height))

	s.writeScaleAndMaterial(line)

	if skipped := s.Skipped.text(); skipped != "" {
		line("Skipped", "%s", skipped)
	}

	label := "Left out"
	for _, left := range s.LeftOut {
		line(label, "%d shapes, %s", left.Shapes, describeKind(left.Color, left.Layer))
		label = ""
	}

	if s.Joined.Lines > 0 {
		line("Joined", "%d lines into %d", s.Joined.Lines, s.Joined.Into)
	}

	if s.JoiningOff {
		line("Joining", "off, so separate lines can't be recognized as containing anything")
	}

	if s.Dropped > 0 {
		line("Dropped", "%d duplicates", s.Dropped)
	}

	for _, tool := range s.Tools {
		line(fmt.Sprintf("Tool %d", tool.Holder), "%s", tool.text())
	}

	fmt.Fprintf(&text, "\n%s\n", startingPosition)

	if len(s.Warnings) > 0 {
		text.WriteString("\n")
	}

	// The warnings are styled for w, so they are printed to it and not collected with the rest.
	_, err := io.WriteString(w, text.String())
	if err == nil {
		err = s.Warnings.Print(w)
	}

	if err != nil {
		return fmt.Errorf("printing the summary: %w", err)
	}

	return nil
}

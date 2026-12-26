// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/job"
)

const startingPosition = `The job starts from the cutter's current origin, which groundhog can't check. Unload and reload the mat if
the last job didn't finish cleanly, or if you aren't sure.`

// JobSummary is what a job will do.
type JobSummary struct {
	Passes           []PassSummary `json:"passes"`
	Mat              string        `json:"mat"`
	Offset           Offset        `json:"offset_mm"`
	Size             Size          `json:"size_mm"`
	Tools            []Tool        `json:"tools,omitempty"`   // what the holders have; not known in a dry run
	StartingPosition string        `json:"starting_position"` // what the user must know about it
	Warnings         []string      `json:"warnings"`
}

// PassSummary is what one pass of a job will do, with its final settings.
type PassSummary struct {
	Preset string  `json:"preset"`
	Tool   string  `json:"tool"`
	Holder int     `json:"holder"`
	Force  int     `json:"force"`
	Speed  int     `json:"speed_cm_s"`
	Repeat int     `json:"repeat"`
	Shapes int     `json:"shapes"`
	Length float64 `json:"length_mm"` // of all shapes together, each counted once
}

// Offset is how far a job is moved from the top-left corner of the cutting area.
type Offset struct {
	Across float64 `json:"across"`
	Down   float64 `json:"down"`
}

// Size is how much of the mat a job covers.
type Size struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func newJobSummary(j job.Job) JobSummary {
	width, height := j.Size()

	summary := JobSummary{
		Mat:              j.Mat.Name,
		Offset:           Offset{Across: j.Placement.Offset.X, Down: j.Placement.Offset.Y},
		Size:             Size{Width: roundLength(width), Height: roundLength(height)},
		StartingPosition: strings.ReplaceAll(startingPosition, "\n", " "),
		Warnings:         []string{}, // not nil, which would be null in JSON
	}

	for _, pass := range j.Passes {
		summary.Passes = append(summary.Passes, PassSummary{
			Preset: pass.Preset, Tool: pass.Tool.Name, Holder: pass.Tool.Holder,
			Force: pass.Force, Speed: pass.Speed, Repeat: pass.Repeat,
			Shapes: len(pass.Shapes), Length: roundLength(pass.Length()),
		})
	}

	return summary
}

// roundLength rounds a calculated length to 0.01 mm, which is finer than the cutter's own steps.
func roundLength(length float64) float64 {
	const perMM = 100

	return math.Round(length*perMM) / perMM
}

// decimal writes a length with as many digits as it needs.
func decimal(length float64) string { return strconv.FormatFloat(length, 'f', -1, 64) }

// WriteText prints the passes, what they share, and what the user should know before the job starts.
func (s JobSummary) WriteText(w io.Writer) error {
	paint := sealeye.Paint(w)

	var text strings.Builder

	line := func(label, format string, args ...any) {
		fmt.Fprintf(&text, "%-14s%s\n", label, fmt.Sprintf(format, args...))
	}

	for i, pass := range s.Passes {
		line(fmt.Sprintf("Pass %d", i+1), "%d shapes, %.1f mm of lines", pass.Shapes, pass.Length)
		line("  Preset", "%s", pass.Preset)
		line("  Tool", "%s in holder %d", pass.Tool, pass.Holder)
		line("  Force", "%d", pass.Force)
		line("  Speed", "%d cm/s", pass.Speed)
		line("  Repeat", "%d", pass.Repeat)
	}

	line("Mat", "%s", s.Mat)
	line("Offset", "%s mm across, %s mm down", decimal(s.Offset.Across), decimal(s.Offset.Down))
	line("Size", "%s x %s mm", decimal(s.Size.Width), decimal(s.Size.Height))

	for _, tool := range s.Tools {
		line(fmt.Sprintf("Tool %d", tool.Holder), "%s", tool.text())
	}

	fmt.Fprintf(&text, "\n%s\n", startingPosition)

	for i, warning := range s.Warnings {
		if i == 0 {
			text.WriteString("\n")
		}

		fmt.Fprintf(&text, "%s %s\n", paint(sealeye.RoleWarning, "warning:"), warning)
	}

	if _, err := io.WriteString(w, text.String()); err != nil {
		return fmt.Errorf("printing the summary: %w", err)
	}

	return nil
}

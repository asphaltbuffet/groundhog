// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/artwork"
	"github.com/asphaltbuffet/groundhog/internal/config"
	"github.com/asphaltbuffet/groundhog/internal/job"
)

type drawInput struct {
	penInput

	File   string
	Passes []passFlag
	NoJoin bool
	Rotate numberFlag
	Scale  scaleFlag
	Copies copiesFlag
	Gap    gapFlag
}

func newDrawCommand(runner jobRunner) sealeye.CommandOrGroup {
	return &sealeye.Command[drawInput, textResult]{
		Name:  "draw",
		Short: "draw the shapes of an SVG with a pen",
		Long: `draw the shapes of an SVG with a pen

This draws the outline of every visible shape, whether it is stroked, filled or both, at its real size and
where it is on the page. The page's top-left corner is that of the cutting area. The preset must be for a pen.

--scale makes the artwork larger or smaller, and --rotate turns it clockwise. Both keep the top-left corner
of the box around everything visible where it is. --offset then moves it. --copies 3x2 draws it in 3 columns
and 2 rows, --gap millimeters apart, finishing one copy before the next. With --pass, each pass
finishes on every copy before the next pass begins.

Open lines whose ends meet within 0.05 mm are drawn as one if they have the same color and layer, unless
three or more ends meet there, or --no-join turns this off. Identical shapes, even if drawn the other way
round, are drawn once. Shapes inside a closed one are drawn before it; otherwise the file's order is kept.

Text, clipping, masks and filters can't be drawn, so a file that has any is refused, with a fix for each. Embedded
images are left out.

It checks the cutter, shows a summary of the job, and asks before anything moves. With --dry-run it only
checks the job and shows the summary, which needs no cutter.

--pass SHAPES=PRESET[,SETTING=N...], instead of --preset, draws the shapes of one color or layer with a
preset of their own; repeat it for more passes, which run in the order given. SHAPES is a CSS color name, a
hex color or layer:NAME, with "=" in a name written "\=", and a "\" just before an "=" written "\\". A shape's color is its stroke's, or else its fill's.
A layer includes everything nested in it, and can be an Inkscape layer's name or a group's id. SETTING is
force, speed or repeat. Shapes that no pass selects are left out, and faint gray in the picture.

With --dry-run and neither --preset nor --pass, it lists what the file holds instead: its size, colors and layers, how much
is left out, and its problems.

` + pictureHelp + `

` + cancelHelp,
		Examples: []string{
			"draw card.svg --dry-run",
			"draw card.svg --preset pen --dry-run",
			"draw card.svg --pass red=pen --pass layer:Outline=pen,force=12",
			"draw card.svg --preset pen --offset 20,35.5",
			"draw card.svg --preset pen --copies 3x2 --gap 5",
		},
		Input: func(b *sealeye.Binder, in *drawInput) {
			b.Form(sealeye.Arg(&in.File, "file", sealeye.NotEmpty()).Help("the SVG to draw").Files())
			in.bind(b, "the artwork", false)
			b.Flag(&in.Passes, "pass", "", "a pass over the shapes of one color or layer; repeat for more").
				Placeholder("SHAPES=PRESET")
			b.Flag(&in.Rotate, "rotate", "", "turn the artwork clockwise").Placeholder("DEG")
			b.Flag(&in.Scale, "scale", "", "make the artwork this many times as large").Placeholder("FACTOR")
			b.Flag(&in.Copies, "copies", "", "this many copies across and down").Placeholder("CxR")
			b.Flag(&in.Gap, "gap", "", "the millimeters between copies").Placeholder("MM")
			b.Flag(&in.NoJoin, "no-join", "", "don't join open lines that meet")
		},
		Validate: func(in *drawInput) error { return in.checkPasses() },
		Run: func(ctx context.Context, streams *sealeye.IO, in drawInput) (textResult, error) {
			if sameFile(streams.Files, in.File, in.Run.Picture) {
				return nil, errors.New("--picture would replace the artwork; give it another file")
			}

			art, err := loadArtwork(streams.Files, in.File, in.Scale.factor())
			if err != nil {
				return nil, err
			}

			if in.Preset == "" && len(in.Passes) == 0 {
				return newArtworkList(art), nil
			}

			if err = checkArtwork(art, in.File); err != nil {
				return nil, err
			}

			placement := job.Placement{
				Scale: in.Scale.factor(), Rotate: in.Rotate.value,
				Columns: in.Copies.columns, Rows: in.Copies.rows, Gap: in.Gap.value,
			}

			requests, leftOut, err := in.requests(&art)
			if err != nil {
				return nil, err
			}

			drawJob, err := newPenJob(streams, in.penInput, "draw", placement, art.Outlines(), requests,
				artwork.Artwork{Shapes: leftOut}.Outlines(), savedCorrection)
			if err != nil {
				return nil, err
			}

			described := newJobSummary(drawJob)
			addArtwork(&described, art, leftOut)

			summary, err := runner.run(ctx, streams, drawJob, described, in.Run)
			if summary == nil {
				return nil, err // a nil *JobSummary would not be a nil result
			}

			return summary, err
		},
	}
}

// tidy returns a pass with the shapes, joined, without duplicates and in order.
func tidy(painted []job.PaintedShape, noJoin bool) job.Pass {
	shapes, cleanup := job.Tidy(painted, noJoin)

	return job.Pass{Shapes: shapes, Cleanup: cleanup}
}

// textResult is a result of draw: a job's summary, or without a preset what the artwork holds.
type textResult interface{ WriteText(w io.Writer) error }

// checkPasses refuses what needs a preset or passes without either, and what --pass can't be combined with.
// Only a dry run can do without both.
func (in *drawInput) checkPasses() error {
	o := in.Overrides
	overridden := o.Force != nil || o.Speed != nil || o.Repeat != nil

	if len(in.Passes) > 0 {
		if in.Preset != "" || overridden {
			return errors.New("--pass can't be combined with --preset, --force, --speed or --repeat; " +
				"put the settings inside it, as in --pass red=NAME,force=12")
		}

		return nil
	}

	if in.Preset != "" {
		return nil
	}

	if !in.Run.DryRun {
		return errors.New("--preset or --pass is required, except with --dry-run")
	}

	if overridden || in.Offset.given || in.Mat != "" ||
		in.Run.Picture != "" || in.NoJoin || in.Rotate.given || in.Scale.given || in.Copies.columns > 0 || in.Gap.given {
		return errors.New("without --preset or --pass there is no job, so only the file is listed; " +
			"--force, --speed, --repeat, --offset, --rotate, --scale, --copies, --gap, --mat, --picture " +
			"and --no-join need one")
	}

	return nil
}

// sameFile reports whether two paths lead to one file. Files that don't exist are only compared by name.
func sameFile(files sealeye.Files, a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}

	infoA, errA := files.Stat(a)
	infoB, errB := files.Stat(b)

	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// loadArtwork reads a file, whether or not it can be reproduced.
func loadArtwork(files sealeye.Files, path string, scale float64) (artwork.Artwork, error) {
	file, err := files.Open(path)
	if err != nil {
		return artwork.Artwork{}, fmt.Errorf("reading the artwork: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return artwork.Artwork{}, fmt.Errorf("reading the artwork: %w", err)
	}

	art, err := artwork.ReadSVG(data, scale)
	if err != nil {
		return artwork.Artwork{}, fmt.Errorf("%s: %w", printable(path), err)
	}

	return art, nil
}

// checkArtwork refuses artwork that can't be reproduced.
func checkArtwork(art artwork.Artwork, path string) error {
	if len(art.Problems) == 0 {
		return nil
	}

	// The ids in them come from the file, and are quoted there.
	return fmt.Errorf("%s can't be drawn:\n  %s", printable(path), strings.Join(art.Problems, "\n  "))
}

// passRequest is what one pass of a job is made from: the preset and settings to use, and the shapes.
type passRequest struct {
	preset    string
	overrides overrides
	pass      job.Pass
}

// correctionUse says whether a job gets the saved scale correction. Only the calibration drawing, which
// measures the error, does without.
type correctionUse bool

const (
	savedCorrection correctionUse = true
	noCorrection    correctionUse = false
)

// newPenJob builds a job that draws each request's shapes in a pass of its own, with the settings of the
// user's preset, config and flags. The purpose is named if a preset is for a blade. The artwork is what the
// placement goes by.
func newPenJob(
	streams *sealeye.IO, in penInput, purpose string, placement job.Placement, art []job.Shape,
	requests []passRequest, leftOut []job.Shape, use correctionUse,
) (job.Job, error) {
	settings, err := config.Load(streams.Files, streams.Getenv)
	if err != nil {
		return job.Job{}, err
	}

	passes := make([]job.Pass, 0, len(requests))

	for _, request := range requests {
		preset, findErr := findPreset(streams.Files, settings, request.preset)
		if findErr != nil {
			return job.Job{}, findErr
		}

		if preset.HasBlade() {
			return job.Job{}, fmt.Errorf("the preset %q is for a blade; %s needs one for a pen", preset.Name, purpose)
		}

		preset = request.overrides.apply(preset)

		pass := request.pass
		pass.Preset, pass.Tool = preset.Name, job.Pen()
		pass.Force, pass.Speed, pass.Repeat = preset.Force, preset.Speed, preset.Repeat
		passes = append(passes, pass)
	}

	mat, err := findMat(settings, in.Mat)
	if err != nil {
		return job.Job{}, err
	}

	placement.Offset = in.Offset.at

	var correction job.Correction
	if use == savedCorrection {
		if correction, err = settings.LoadCorrection(streams.Files); err != nil {
			return job.Job{}, err
		}
	}

	return job.New(mat, placement, correction, art, passes, leftOut)
}

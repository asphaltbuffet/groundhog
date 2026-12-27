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

	File string
}

func newDrawCommand(runner jobRunner) sealeye.CommandOrGroup {
	return &sealeye.Command[drawInput, *JobSummary]{
		Name:  "draw",
		Short: "draw the shapes of an SVG with a pen",
		Long: `draw the shapes of an SVG with a pen

This draws the outline of every visible shape, whether it is stroked, filled or both, at its real size and
where it is on the page. The page's top-left corner is that of the cutting area, unless --offset moves the
artwork. The preset must be for a pen.

Text, clipping, masks and filters can't be drawn, so a file that has any is refused, with a fix for each. Embedded
images are left out.

It checks the cutter, shows a summary of the job, and asks before anything moves. With --dry-run it only
checks the job and shows the summary, which needs no cutter.

` + pictureHelp + `

` + cancelHelp,
		Examples: []string{
			"draw card.svg --preset pen --dry-run",
			"draw card.svg --preset pen --offset 20,35.5",
		},
		Input: func(b *sealeye.Binder, in *drawInput) {
			b.Form(sealeye.Arg(&in.File, "file", sealeye.NotEmpty()).Help("the SVG to draw").Files())
			in.bind(b, "the artwork")
		},
		Run: func(ctx context.Context, streams *sealeye.IO, in drawInput) (*JobSummary, error) {
			if sameFile(streams.Files, in.File, in.Run.Picture) {
				return nil, errors.New("--picture would replace the artwork; give it another file")
			}

			art, err := readArtwork(streams.Files, in.File)
			if err != nil {
				return nil, err
			}

			drawJob, err := newPenJob(streams, in.penInput, "draw", art.Shapes)
			if err != nil {
				return nil, err
			}

			return runner.run(ctx, streams, drawJob, art.Warnings, in.Run)
		},
	}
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

// readArtwork reads a file, and refuses one that can't be reproduced.
func readArtwork(files sealeye.Files, path string) (artwork.Artwork, error) {
	file, err := files.Open(path)
	if err != nil {
		return artwork.Artwork{}, fmt.Errorf("reading the artwork: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return artwork.Artwork{}, fmt.Errorf("reading the artwork: %w", err)
	}

	art, err := artwork.ReadSVG(data)
	if err != nil {
		return artwork.Artwork{}, fmt.Errorf("%s: %w", printable(path), err)
	}

	if len(art.Problems) > 0 {
		// The ids in them come from the file, and are quoted there.
		return artwork.Artwork{}, fmt.Errorf(
			"%s can't be drawn:\n  %s", printable(path), strings.Join(art.Problems, "\n  "),
		)
	}

	return art, nil
}

// newPenJob builds a job that draws the shapes, from the user's preset, config and flags. The purpose is
// named if the preset is for a blade.
func newPenJob(streams *sealeye.IO, in penInput, purpose string, shapes []job.Shape) (job.Job, error) {
	settings, err := config.Load(streams.Files, streams.Getenv)
	if err != nil {
		return job.Job{}, err
	}

	preset, err := findPreset(streams.Files, settings, in.Preset)
	if err != nil {
		return job.Job{}, err
	}

	if preset.HasBlade() {
		return job.Job{}, fmt.Errorf("the preset %q is for a blade; %s needs one for a pen", preset.Name, purpose)
	}

	preset = in.Overrides.apply(preset)

	mat, err := findMat(settings, in.Mat)
	if err != nil {
		return job.Job{}, err
	}

	pass := job.Pass{
		Preset: preset.Name, Tool: job.Pen(), Force: preset.Force, Speed: preset.Speed, Repeat: preset.Repeat,
		Shapes: shapes,
	}

	return job.New(mat, job.Placement{Offset: job.Point(in.Offset)}, []job.Pass{pass})
}

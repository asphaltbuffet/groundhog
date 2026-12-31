// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/artwork"
	"github.com/asphaltbuffet/groundhog/internal/config"
	"github.com/asphaltbuffet/groundhog/internal/job"
)

// penInput is what every command that draws takes.
type penInput struct {
	Preset    string
	Overrides overrides
	Offset    offsetFlag
	Mat       string
	Run       runOptions
}

// bind declares the flags. The help for --offset says what is moved.
func (in *penInput) bind(b *sealeye.Binder, moved string, presetRequired bool) {
	preset := b.Flag(&in.Preset, "preset", "p", "the material preset to use", sealeye.NotEmpty()).
		Placeholder("NAME")
	if presetRequired {
		preset.Required()
	}

	in.Overrides.bind(b)
	b.Flag(&in.Offset, "offset", "", "move "+moved+" this many millimeters across and down").
		Placeholder("X,Y")
	b.Flag(&in.Mat, "mat", "", "the mat, instead of the config's; only 12x12 for now", sealeye.NotEmpty()).
		Placeholder("SIZE")
	b.Flag(&in.Run.Picture, "picture", "", "save an SVG picture of the job", sealeye.NotEmpty()).
		Placeholder("FILE").
		Files()
	in.Run.bind(b)
}

// numberFlag reads a finite number.
type numberFlag struct {
	value float64
	given bool
}

func (n *numberFlag) UnmarshalText(text []byte) error {
	value, err := strconv.ParseFloat(string(text), 64)
	if err != nil || !isFinite(value) {
		return errors.New("must be a number")
	}

	*n = numberFlag{value: value + 0, given: true}

	return nil
}

// maxScale keeps a slip of the keyboard from asking for more points than memory holds.
const maxScale = 100

// scaleFlag reads how many times as large the artwork gets.
type scaleFlag struct{ numberFlag }

func (s *scaleFlag) UnmarshalText(text []byte) error {
	if err := s.numberFlag.UnmarshalText(text); err != nil || s.value <= 0 || s.value > maxScale {
		return fmt.Errorf("must be a number above 0 and at most %d", maxScale)
	}

	return nil
}

func (s scaleFlag) factor() float64 {
	if !s.given {
		return 1
	}

	return s.value
}

// maxCopies is far more than fit on a mat. Without it, copies of a shape with no size would have no end.
const maxCopies = 1000

// copiesFlag reads copies such as 3x2: columns by rows.
type copiesFlag struct{ columns, rows int }

func (c *copiesFlag) UnmarshalText(text []byte) error {
	columns, rows, _ := strings.Cut(string(text), "x")
	x, errX := strconv.Atoi(columns)
	y, errY := strconv.Atoi(rows)

	if errX != nil || errY != nil || min(x, y) < 1 || max(x, y) > maxCopies {
		return fmt.Errorf("must be columns by rows, such as 3x2, with from 1 to %d of each", maxCopies)
	}

	*c = copiesFlag{columns: x, rows: y}

	return nil
}

// gapFlag reads the millimeters between copies.
type gapFlag struct{ numberFlag }

func (g *gapFlag) UnmarshalText(text []byte) error {
	if err := g.numberFlag.UnmarshalText(text); err != nil || g.value < 0 {
		return errors.New("must be a number of millimeters, 0 or more")
	}

	return nil
}

// offsetFlag reads an offset such as 20,35.5: millimeters across and down.
type offsetFlag struct {
	at    job.Point
	given bool // even 0,0 is refused where there is no job to move
}

func (o *offsetFlag) UnmarshalText(text []byte) error {
	across, down, _ := strings.Cut(string(text), ",")
	x, errX := strconv.ParseFloat(across, 64)
	y, errY := strconv.ParseFloat(down, 64)

	// To ParseFloat, "nan" and "inf" are numbers too.
	if errX != nil || errY != nil || !isFinite(x) || !isFinite(y) {
		return errors.New("must be two numbers of millimeters, such as 20,35.5")
	}

	*o = offsetFlag{at: job.Point{X: x + 0, Y: y + 0}, given: true} // adding 0 turns -0 into 0

	return nil
}

func isFinite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// overrides are settings that replace the preset's. Those that the user didn't give are nil.
type overrides struct {
	Force, Speed, Repeat *int
}

func (o *overrides) bind(b *sealeye.Binder) {
	flag := func(value **int, name string, lo, hi int, help string) {
		help = fmt.Sprintf("%s, from %d to %d, instead of the preset's", help, lo, hi)
		b.Flag(value, name, "", help, sealeye.IfSet(sealeye.Range(lo, hi))).Placeholder("N")
	}

	flag(&o.Force, "force", config.MinForce, config.MaxForce, "the force")
	flag(&o.Speed, "speed", config.MinSpeed, config.MaxSpeed, "the speed in cm/s")
	flag(&o.Repeat, "repeat", config.MinRepeat, config.MaxRepeat, "how often to go over each shape")
}

func (o *overrides) apply(preset config.Preset) config.Preset {
	set := func(setting, value *int) {
		if value != nil {
			*setting = *value
		}
	}

	set(&preset.Force, o.Force)
	set(&preset.Speed, o.Speed)
	set(&preset.Repeat, o.Repeat)

	return preset
}

func newTestCommand(runner jobRunner) sealeye.CommandOrGroup {
	return &sealeye.Group{
		Name:     "test",
		Short:    "check settings with a small shape",
		Commands: sealeye.Commands{newTestDrawCommand(runner)},
	}
}

func newTestDrawCommand(runner jobRunner) sealeye.CommandOrGroup {
	return &sealeye.Command[penInput, *JobSummary]{
		Name:  "draw",
		Short: "draw a small shape to check a pen and its settings",
		Long: `draw a small shape to check a pen and its settings

This draws a 6 mm circle, then a 10 mm square around it. They go at the top-left corner of the cutting
area, unless --offset moves them. The preset must be for a pen.

It checks the cutter, shows a summary of the job, and asks before anything moves. With --dry-run it only
checks the job and shows the summary, which needs no cutter.

` + pictureHelp + `

` + cancelHelp,
		Examples: []string{
			"test draw --preset pen --dry-run",
			"test draw --preset pen --force 12 --offset 20,35.5",
		},
		Input: func(b *sealeye.Binder, in *penInput) { in.bind(b, "the test drawing", true) },
		Run: func(ctx context.Context, streams *sealeye.IO, in penInput) (*JobSummary, error) {
			sample := job.SampleShapes()

			testJob, err := newPenJob(streams, in, "a test drawing", job.Placement{}, sample, []passRequest{
				{preset: in.Preset, overrides: in.Overrides, pass: job.Pass{Shapes: sample}},
			}, nil)
			if err != nil {
				return nil, err
			}

			return runner.run(ctx, streams, testJob, artwork.Artwork{}, nil, in.Run)
		},
	}
}

// findMat returns the mat with the given name, or the user's usual one if there is no name.
func findMat(settings config.Config, name string) (job.Mat, error) {
	name = cmp.Or(name, settings.Mat)
	if name == "" {
		return job.Mat{}, fmt.Errorf(
			`no mat given; use --mat 12x12, or put mat = "12x12" in %s`, printable(settings.Path),
		)
	}

	return job.FindMat(name)
}

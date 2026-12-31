// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/config"
	"github.com/asphaltbuffet/groundhog/internal/job"
)

type calibrateInput struct {
	Preset   string
	Mat      string
	Measured measuredFlag
	Run      runOptions
}

// measuredFlag reads the lengths of the two lines, such as 199.5,200.
type measuredFlag struct {
	across, down float64
	given        bool
}

func (m *measuredFlag) UnmarshalText(text []byte) error {
	across, down, _ := strings.Cut(string(text), ",")
	x, errX := parseLength(across)
	y, errY := parseLength(down)

	if errX != nil || errY != nil {
		return errors.New("must be two lengths in millimeters, across and down, such as 199.5,200")
	}

	*m = measuredFlag{across: x, down: y, given: true}

	return nil
}

func parseLength(text string) (float64, error) {
	length, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || !isFinite(length) {
		return 0, errors.New("must be a length in millimeters, such as 199.5")
	}

	return length, nil
}

// Measurement is what was measured along one line, and the correction for that direction.
type Measurement struct {
	Measured   float64 `json:"measured_mm"`
	Correction float64 `json:"correction"`
}

// CalibrateResult is the correction that was saved.
type CalibrateResult struct {
	Across Measurement `json:"across"`
	Down   Measurement `json:"down"`
	File   string      `json:"file"`

	shown bool // above the question, so that it isn't printed again
}

func newCalibrateCommand(runner jobRunner) sealeye.CommandOrGroup {
	return &sealeye.Command[calibrateInput, textResult]{
		Name:  "calibrate",
		Short: "measure and correct the scale",
		Long: `measure and correct the scale

This draws one 200 mm line across and one down, with short end marks, 5 mm in from the top and left edges,
and without any saved correction. The preset must be for a pen. The material has to be at least
210 x 210 mm, such as US Letter, or A4 if placed carefully.

Then it asks for the length of each line, from end mark to end mark. --measured enters them without drawing,
so that you can stop and come back. A length within 0.25 mm of 200 counts as no error, and one that is more
than 5% off is refused.

It shows the correction and asks before saving it to calibration.toml, beside the config. Every other job
is then corrected. --yes skips both questions, but the lengths still have to be typed or given with
--measured. Nothing is stored on the cutter.

` + cancelHelp,
		Examples: []string{
			"calibrate --preset pen",
			"calibrate --measured 199.5,200.3",
		},
		Input: func(b *sealeye.Binder, in *calibrateInput) {
			b.Flag(&in.Preset, "preset", "p", "the pen preset to draw with", sealeye.NotEmpty()).
				Placeholder("NAME")
			b.Flag(&in.Mat, "mat", "", "the mat, instead of the config's; only 12x12 for now", sealeye.NotEmpty()).
				Placeholder("SIZE")
			b.Flag(&in.Measured, "measured", "", "the measured lengths, instead of drawing").
				Placeholder("ACROSS,DOWN")
			in.Run.bind(b)
		},
		Validate: func(in *calibrateInput) error {
			switch {
			case in.Measured.given && in.Run.DryRun:
				return errors.New("--measured doesn't draw, so it can't be combined with --dry-run")
			case !in.Measured.given && in.Preset == "":
				return errors.New("--preset is required, unless --measured gives the lengths")
			default:
				return nil
			}
		},
		Run: func(ctx context.Context, streams *sealeye.IO, in calibrateInput) (textResult, error) {
			// Loaded before anything moves, so that a broken config is found first.
			settings, err := config.Load(streams.Files, streams.Getenv)
			if err != nil {
				return nil, err
			}

			measured := in.Measured

			if !measured.given {
				summary, drawErr := drawLines(ctx, streams, runner, in)

				switch {
				case drawErr != nil:
					return nil, drawErr
				case in.Run.DryRun:
					return summary, nil
				}

				if measured, err = askLengths(ctx, streams); err != nil {
					return nil, fmt.Errorf("%w\n%s", err, enterLater)
				}
			}

			hint := ""
			if !in.Measured.given {
				hint = "\n" + enterLater // the lines are on the material already
			}

			result, err := saveCorrection(ctx, streams, settings, measured, in.Run.Yes, hint)
			if err != nil {
				return nil, err
			}

			return result, nil
		},
	}
}

const enterLater = "To enter the lengths without drawing again, use 'groundhog calibrate --measured ACROSS,DOWN'."

// drawLines does the calibration drawing, as an ordinary job without the saved correction.
func drawLines(
	ctx context.Context, streams *sealeye.IO, runner jobRunner, in calibrateInput,
) (*JobSummary, error) {
	lines := job.CalibrationShapes()

	drawing, err := newPenJob(
		streams, penInput{Preset: in.Preset, Mat: in.Mat}, "calibration", job.Placement{}, lines,
		[]passRequest{{preset: in.Preset, pass: job.Pass{Shapes: lines}}}, nil, noCorrection,
	)
	if err != nil {
		return nil, err
	}

	summary := newJobSummary(drawing)
	summary.Material = &Material{
		Width: job.CalibrationMaterial, Height: job.CalibrationMaterial,
		Paper: "US Letter fits, and A4 if placed carefully",
	}

	return runner.run(ctx, streams, drawing, summary, in.Run)
}

// askLengths asks for the length of each line.
func askLengths(ctx context.Context, streams *sealeye.IO) (measuredFlag, error) {
	ask := func(direction string) (float64, error) {
		answer, err := streams.Ask(ctx, "Length of the line "+direction+", in mm", "", "measured")
		if err != nil {
			return 0, err
		}

		length, err := parseLength(answer)
		if err != nil {
			return 0, fmt.Errorf("%q %w", answer, err)
		}

		return length, nil
	}

	across, err := ask("across")
	if err != nil {
		return measuredFlag{}, err
	}

	down, err := ask("down")
	if err != nil {
		return measuredFlag{}, err
	}

	return measuredFlag{across: across, down: down, given: true}, nil
}

// saveCorrection shows the correction for the lengths, asks unless yes is set, and saves it. The hint ends
// the error if the user has to run the command again.
func saveCorrection(
	ctx context.Context, streams *sealeye.IO, settings config.Config, measured measuredFlag, yes bool, hint string,
) (*CalibrateResult, error) {
	across, errAcross := job.CorrectionFor(measured.across)
	down, errDown := job.CorrectionFor(measured.down)

	if err := errors.Join(errAcross, errDown); err != nil {
		return nil, fmt.Errorf("%w%s", err, hint)
	}

	result := &CalibrateResult{
		Across: Measurement{Measured: measured.across, Correction: across},
		Down:   Measurement{Measured: measured.down, Correction: down},
		File:   settings.CorrectionPath(),
	}

	if !yes {
		if err := result.printCorrection(streams.Err); err != nil {
			return nil, err
		}

		agreed, err := streams.Confirm(ctx, fmt.Sprintf("Save this correction to %s?", printable(result.File)), "yes")
		if err != nil {
			return nil, err
		}

		result.shown = true

		if !agreed {
			return nil, fmt.Errorf("nothing was saved%s", hint)
		}
	}

	correction := job.Correction{Across: across, Down: down}
	if err := settings.SaveCorrection(streams.Files, correction); err != nil {
		return nil, fmt.Errorf(
			"saving the correction: %w\nTo set it yourself, put this in %s:\n\n%s",
			err, printable(result.File), strings.TrimSuffix(config.CorrectionText(correction), "\n"),
		)
	}

	return result, nil
}

// printCorrection prints what was measured and the correction for it.
func (r CalibrateResult) printCorrection(w io.Writer) error {
	var text strings.Builder

	for _, line := range []struct {
		label string
		m     Measurement
	}{{"Across", r.Across}, {"Down", r.Down}} {
		note := ""
		if line.m.Correction == 1 {
			note = fmt.Sprintf(" (within %g mm of %g)", job.CalibrationTolerance, job.CalibrationLength)
		}

		fmt.Fprintf(&text, "%-14s%s mm measured, correction %s%s\n",
			line.label, decimal(line.m.Measured), decimal(line.m.Correction), note)
	}

	if _, err := io.WriteString(w, text.String()); err != nil {
		return fmt.Errorf("printing the correction: %w", err)
	}

	return nil
}

// WriteText prints the correction, and where it was saved.
func (r CalibrateResult) WriteText(w io.Writer) error {
	if !r.shown {
		if err := r.printCorrection(w); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintf(w, "Saved to %s\n", printable(r.File)); err != nil {
		return fmt.Errorf("printing where it was saved: %w", err)
	}

	return nil
}

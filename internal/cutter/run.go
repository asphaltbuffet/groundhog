// SPDX-License-Identifier: GPL-3.0-or-later

package cutter

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/asphaltbuffet/groundhog/internal/job"
)

const (
	unitsPerMM = 20

	// maxWrite is the most that is sent at once.
	maxWrite = 1024

	// writeTimeout is for one write. The cutter takes about 780 bytes a second, so the longest write
	// takes it 1.3 seconds.
	writeTimeout = 10 * time.Second
)

// command is one instruction for the cutter, with its end mark. Only the functions in this file make
// commands, and each has a fixed form with numbers in it. Some commands of the cutter change its
// permanent memory or its firmware, so there must be no way to make one from other text.
type command string

func newCommand(format string, numbers ...int) command {
	args := make([]any, 0, len(numbers))
	for _, number := range numbers {
		args = append(args, number)
	}

	return command(fmt.Sprintf(format, args...) + string(rune(etx)))
}

// setup says where the cutting area is and which holder to use. The cutter remembers the last job's
// area, so every job has to set its own.
func setup(mat job.Mat, holder int) []command {
	return []command{
		newCommand("TG%d", mat.Code),
		newCommand("FN0"),
		newCommand("TB50,0"),
		newCommand(`\0,0`),
		newCommand("Z%d,%d", units(mat.Height), units(mat.Width)),
		newCommand("J%d", holder),
	}
}

// settings are what a pass needs before its first stroke.
func settings(pass job.Pass) []command {
	return []command{
		newCommand("FX%d,%d", pass.Force, pass.Tool.Holder),
		newCommand("TJ3"),
		newCommand("!%d,%d", pass.Speed, pass.Tool.Holder),
		newCommand("FC%d,1,%d", pass.Tool.BladeOffset, pass.Tool.Holder),
		newCommand("FE0,%d", pass.Tool.Holder),
		newCommand("FF0,0,%d", pass.Tool.Holder),
	}
}

// stroke goes to the start of a shape with the tool up, then follows the shape with the tool down.
func stroke(shape job.Shape) []command {
	commands := make([]command, 0, len(shape))

	for i, point := range shape {
		format := "D%d,%d"
		if i == 0 {
			format = "M%d,%d"
		}

		commands = append(commands, newCommand(format, units(point.Y), units(point.X)))
	}

	return commands
}

// finish brings the tool back to where the job started. Without it, the next job starts elsewhere.
func finish() []command {
	return []command{
		newCommand("L0"),
		newCommand(`\0,0`),
		newCommand("M0,0"),
		newCommand("J0"),
		newCommand("FN0"),
		newCommand("TB50,0"),
	}
}

func units(mm float64) int { return int(math.Round(mm * unitsPerMM)) }

// Run sends a job to a cutter that is ready, and returns once the cutter has finished it. The caller has
// to check the cutter first. If anything fails, Run stops there: nothing is ever sent again.
func Run(ctx context.Context, t Transport, j job.Job) error {
	to := link{transport: t}

	if err := to.do(ctx, setup(j.Mat, j.Tool().Holder)); err != nil {
		return err
	}

	// Settings go once for each pass: with a blade, each change makes the cutter mark the mat's margin.
	for _, pass := range j.Passes {
		if err := to.do(ctx, settings(pass)); err != nil {
			return err
		}

		for _, shape := range pass.Shapes {
			for range pass.Repeat {
				if err := to.do(ctx, stroke(shape)); err != nil {
					return err
				}
			}
		}
	}

	return to.do(ctx, finish())
}

// do sends commands without waiting between them, then waits until the cutter has carried them out.
// Waiting halfway through a stroke would make the tool pause on the material.
func (l link) do(ctx context.Context, commands []command) error {
	for _, piece := range pieces(commands) {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := l.transport.Write(piece, writeTimeout); err != nil {
			return fmt.Errorf("sending the job: %w", err)
		}
	}

	return l.waitUntilReady(ctx)
}

// pieces joins commands into writes of a limited size, each of which ends after a whole command.
func pieces(commands []command) [][]byte {
	var (
		all   [][]byte
		piece []byte
	)

	for _, c := range commands {
		if len(piece)+len(c) > maxWrite {
			all = append(all, piece)
			piece = nil
		}

		piece = append(piece, c...)
	}

	return append(all, piece)
}

// waitUntilReady waits for as long as the cutter is moving or paused, which has no limit.
func (l link) waitUntilReady(ctx context.Context) error {
	for {
		reply, err := l.ask(ctx, "status query", statusRequest, replyTimeout)
		if err != nil {
			return fmt.Errorf("waiting for the cutter: %w", err)
		}

		switch status := decodeStatus(reply); status.Value {
		case Ready:
			return nil
		case Busy, Paused:
		default:
			return fmt.Errorf("the cutter stopped during the job; its status is %s (raw %q)", status.Value, status.Raw)
		}
	}
}

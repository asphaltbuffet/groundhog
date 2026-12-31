// SPDX-License-Identifier: GPL-3.0-or-later

package cutter

import (
	"context"
	"errors"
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

// cancelRequest makes the cutter finish its current line and forget the rest of what it was sent. It has no
// end mark.
const cancelRequest = "\x1b\x09"

var (
	// ErrCanceled means that the job was canceled, and that the tool is back where the job started.
	ErrCanceled = errors.New("the job was canceled")

	// ErrLostConnection means that the cutter could not be reached during a job.
	ErrLostConnection = errors.New("lost the connection to the cutter")
)

// Watch is told what happens while a job runs. A function that is nil is not called.
type Watch struct {
	Paused    func() // somebody paused the cutter; called once for each pause
	Canceling func() // the cancel request is about to be sent
}

// Run sends a job to a cutter that is ready, and returns once the cutter has finished it. The caller has
// to check the cutter first. If anything fails, Run stops there: nothing is ever sent again.
//
// Canceling ctx cancels the job. Run then returns ErrCanceled once the tool is back at its start, or the
// context's own error if nothing was sent yet. After any other error, the tool may be anywhere.
func Run(ctx context.Context, t Transport, j job.Job, w Watch) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	to := link{transport: t, paused: w.Paused, sent: new(bool)}

	err := to.send(ctx, j)
	if ctx.Err() == nil || !errors.Is(err, ctx.Err()) || !*to.sent {
		return err
	}

	// The context is canceled, and this still has to be done.
	return to.cancel(context.WithoutCancel(ctx), w.Canceling)
}

// send does the whole job.
func (l link) send(ctx context.Context, j job.Job) error {
	if err := l.do(ctx, setup(j.Mat, j.Tool().Holder)); err != nil {
		return err
	}

	// Settings go once for each pass: with a blade, each change makes the cutter mark the mat's margin.
	for _, pass := range j.Passes {
		if err := l.do(ctx, settings(pass)); err != nil {
			return err
		}

		for _, shape := range pass.Shapes {
			for range pass.Repeat {
				if err := l.do(ctx, stroke(j.Correction.Shape(shape))); err != nil {
					return err
				}
			}
		}
	}

	return l.do(ctx, finish())
}

// cancel ends a job early, and brings the tool back to its start.
func (l link) cancel(ctx context.Context, canceling func()) error {
	// This comes first, so that the user is warned even if sending takes long.
	if canceling != nil {
		canceling()
	}

	if err := l.write([]byte(cancelRequest)); err != nil {
		return err
	}

	l.canceling = true

	if err := l.waitUntilReady(ctx); err != nil {
		return err
	}

	if err := l.do(ctx, finish()); err != nil {
		return err
	}

	return ErrCanceled
}

func (l link) write(data []byte) error {
	*l.sent = true // even if it fails, part of it may have arrived

	if err := l.transport.Write(data, writeTimeout); err != nil {
		return fmt.Errorf("%w: sending: %w", ErrLostConnection, err)
	}

	return nil
}

// do sends commands without waiting between them, then waits until the cutter has carried them out.
// Waiting halfway through a stroke would make the tool pause on the material.
func (l link) do(ctx context.Context, commands []command) error {
	for _, piece := range pieces(commands) {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := l.write(piece); err != nil {
			return err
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
	paused := false

	for {
		reply, err := l.ask(ctx, "status query", statusRequest, replyTimeout)
		if err != nil {
			return fmt.Errorf("%w: waiting for the cutter: %w", ErrLostConnection, err)
		}

		status := decodeStatus(reply)

		switch {
		case status.Value == Ready:
			return nil
		case status.Value == Busy, status.Value == Canceling && l.canceling:
		case status.Value == Paused:
			if !paused && !l.canceling && l.paused != nil {
				l.paused()
			}
		case status.Value == Canceling:
			return errors.New("the job was canceled at the cutter")
		default:
			return fmt.Errorf("the cutter stopped during the job; its status is %s (raw %q)", status.Value, status.Raw)
		}

		paused = status.Value == Paused
	}
}

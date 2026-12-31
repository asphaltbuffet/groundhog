// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/artwork"
	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/firmware"
	"github.com/asphaltbuffet/groundhog/internal/job"
	"github.com/asphaltbuffet/groundhog/internal/usb"
)

// cancelHelp ends the help of every command that moves the cutter.
const cancelHelp = `Ctrl+C cancels a job that has started, and the tool goes back to its start. The cutter usually stops within
a few seconds, but may go on drawing: press Pause then Unload to stop it. This isn't an emergency stop; use
the cutter's power button for that. A second Ctrl+C quits groundhog at once, and may leave the cutter moving.
Closing the terminal cancels too.`

// runOptions are the flags of every command that moves the cutter.
type runOptions struct {
	DryRun         bool
	Yes            bool
	IgnoreTool     bool
	IgnoreFirmware bool
	Picture        string // where to save a picture of the job; empty for none
}

func (o *runOptions) bind(b *sealeye.Binder) {
	b.Flag(&o.DryRun, "dry-run", "n", "check the job and show its summary, without a cutter")
	b.Flag(&o.Yes, "yes", "y", "start without asking; every check is still made")
	b.Flag(&o.IgnoreTool, "ignore-tool-check", "", "run the job even if the cutter reports another tool or none")
	b.Flag(&o.IgnoreFirmware, "ignore-firmware-check", "", "run the job even if the cutter's firmware isn't verified")
}

// jobRunner runs jobs on the cutter that is connected to a computer.
type jobRunner struct {
	host   usbHost
	record firmware.Record
}

// run checks the cutter, asks the user, and does the job. A dry run only returns the summary. The
// artwork is what the job was made from, if it was made from a file, and left out are its shapes that no pass has.
//
// The summary of a real run goes to stderr, above the question. It is the result only for JSON.
func (r jobRunner) run(
	ctx context.Context, streams *sealeye.IO, j job.Job, art artwork.Artwork, leftOut []artwork.Shape,
	opts runOptions,
) (*JobSummary, error) {
	summary := newJobSummary(j)
	summary.Warnings = art.Warnings
	summary.LeftOut = countLeftOut(leftOut)
	summary.Skipped = Skipped{Hidden: art.Hidden, Unpainted: art.Unpainted}

	// Saved before the cutter is used, so that a file that can't be written stops the job.
	if opts.Picture != "" {
		if err := savePicture(streams.Files, opts.Picture, j); err != nil {
			return nil, err
		}
	}

	if opts.DryRun {
		return &summary, nil
	}

	// The CLI library cancels the context on Ctrl+C and SIGTERM. Closing the terminal has to cancel too.
	jobCtx, stop := jobContext(ctx)
	defer stop()

	err := withCutter(streams, r.host, func(_ usb.Device, conn cutter.Transport) error {
		if err := r.prepare(jobCtx, streams, conn, j, opts, &summary); err != nil {
			return err
		}

		err := streams.Do(jobCtx, "Drawing", func(ctx context.Context, _ *sealeye.Task) error {
			return advise(cutter.Run(ctx, conn, j, watch(streams)))
		})

		// After Ctrl+C, the CLI library exits without printing the error.
		if err != nil && ctx.Err() != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(streams.Err, "groundhog: %s\n", err)
		}

		return err
	})
	if err != nil || !streams.JSON() {
		return nil, err
	}

	return &summary, nil
}

const (
	cancelingMessage = "canceling: the cutter usually stops within a few seconds, but may go on drawing. To stop it,\n" +
		"press Pause then Unload, or use its power button.\n" +
		"Pressing Ctrl+C again quits groundhog at once, and may leave the cutter moving;\n" +
		"if you do, unload and reload the mat before the next job."
	pausedMessage = "the cutter is paused; resume it there to go on with the job"
)

// watch tells the user what happens during a job. Not even --quiet hides it: somebody has to know why the
// cutter doesn't move, or still does.
func watch(streams *sealeye.IO) cutter.Watch {
	say := func(message string) func() {
		return func() { fmt.Fprintln(streams.Err, message) }
	}

	return cutter.Watch{Paused: say(pausedMessage), Canceling: say(cancelingMessage)}
}

// jobContext returns the context for using the cutter, which SIGHUP cancels too, unless that is ignored, as
// it is under nohup. Until stop is called, a broken pipe doesn't end groundhog either: whatever reads its
// output may be gone when the cutter still has to be told to cancel.
func jobContext(ctx context.Context) (context.Context, func()) {
	pipes := make(chan os.Signal, 1) // nothing reads it: asking for the signal is enough
	signal.Notify(pipes, syscall.SIGPIPE)

	ctx, cancel := context.WithCancel(ctx)
	if !signal.Ignored(syscall.SIGHUP) {
		ctx, cancel = signal.NotifyContext(ctx, syscall.SIGHUP)
	}

	return ctx, func() {
		cancel()
		signal.Stop(pipes)
	}
}

const (
	lostAdvice = "The connection is gone, so groundhog can't stop the cutter: it may keep going for a minute or " +
		"more. To stop it, press Pause then Unload, or use the power button."
	reloadAdvice = "Make sure to unload and reload the mat before the next job."
)

// advise adds what to do next to the error of a job that ended without the finish sequence. After a cancel,
// or if nothing was sent, there is nothing to do.
func advise(err error) error {
	switch {
	case err == nil, errors.Is(err, cutter.ErrCanceled), errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, cutter.ErrLostConnection):
		err = fmt.Errorf("%w\n%s", err, lostAdvice)
	}

	return fmt.Errorf("%w\n%s", err, reloadAdvice)
}

// prepare does everything that has to come before the cutter moves. It sends only queries.
func (r jobRunner) prepare(
	ctx context.Context, streams *sealeye.IO, conn cutter.Transport, j job.Job, opts runOptions, summary *JobSummary,
) error {
	report, err := cutter.Query(ctx, conn)
	if err != nil {
		return err
	}

	warnings, err := checkCutter(report, r.record, j, opts)
	if err != nil {
		return err
	}

	summary.Warnings = append(summary.Warnings, warnings...)
	summary.Tools = newTools(report.Tools, notRead)

	if err = confirm(ctx, streams, j, opts, *summary); err != nil {
		return err
	}

	return r.recheck(ctx, streams, conn, j, opts, summary)
}

// recheck looks at the cutter again, because it may have changed while the question was open. It
// updates the summary, and warns only about what the user hasn't seen yet.
func (r jobRunner) recheck(
	ctx context.Context, streams *sealeye.IO, conn cutter.Transport, j job.Job, opts runOptions, summary *JobSummary,
) error {
	report, err := cutter.Recheck(ctx, conn)
	if err != nil {
		return err
	}

	warnings, err := checkCutter(report, r.record, j, opts)
	if err != nil {
		return err
	}

	for _, warning := range warnings {
		if !slices.Contains(summary.Warnings, warning) {
			summary.Warnings = append(summary.Warnings, warning)
			warnAlways(streams, warning)
		}
	}

	summary.Tools = newTools(report.Tools, notRead)

	return nil
}

// confirm shows the summary and asks the user whether to start. With --yes it only shows it, unless that
// isn't wanted. The warnings are always shown.
func confirm(ctx context.Context, streams *sealeye.IO, j job.Job, opts runOptions, summary JobSummary) error {
	if opts.Yes && (streams.Quiet() > 0 || streams.JSON()) {
		for _, warning := range summary.Warnings {
			warnAlways(streams, warning)
		}

		return nil
	}

	if err := summary.WriteText(streams.Err); err != nil || opts.Yes {
		return err
	}

	agreed, err := streams.Confirm(ctx, question(j), "yes")
	if err == nil && !agreed {
		err = errors.New("nothing was drawn")
	}

	return err
}

// warnAlways prints a warning even with -qq, which hides those of [sealeye.IO.Warn]. Whoever overrides a
// check has to see it every time.
func warnAlways(streams *sealeye.IO, warning string) {
	fmt.Fprintf(streams.Err, "warning: %s\n", warning)
}

// question names what groundhog can't check.
func question(j job.Job) string {
	tool := j.Tool()

	return fmt.Sprintf(
		"%s in holder %d, %s mat, material in place. Start drawing?",
		strings.ToUpper(tool.Name[:1])+tool.Name[1:],
		tool.Holder,
		j.Mat.Name,
	)
}

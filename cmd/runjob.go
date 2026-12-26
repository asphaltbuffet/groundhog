// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/firmware"
	"github.com/asphaltbuffet/groundhog/internal/job"
	"github.com/asphaltbuffet/groundhog/internal/usb"
)

// runOptions are the flags of every command that moves the cutter.
type runOptions struct {
	DryRun         bool
	Yes            bool
	IgnoreTool     bool
	IgnoreFirmware bool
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
// warnings are those about the artwork.
//
// The summary of a real run goes to stderr, above the question. It is the result only for JSON.
func (r jobRunner) run(
	ctx context.Context, streams *sealeye.IO, j job.Job, warnings []string, opts runOptions,
) (*JobSummary, error) {
	summary := newJobSummary(j)
	summary.Warnings = warnings

	if opts.DryRun {
		return &summary, nil
	}

	err := withCutter(streams, r.host, func(_ usb.Device, conn cutter.Transport) error {
		if err := r.prepare(ctx, streams, conn, j, opts, &summary); err != nil {
			return err
		}

		return streams.Do(ctx, "Drawing", func(ctx context.Context, _ *sealeye.Task) error {
			return cutter.Run(ctx, conn, j)
		})
	})
	if err != nil || !streams.JSON() {
		return nil, err
	}

	return &summary, nil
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

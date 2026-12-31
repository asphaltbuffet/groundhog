// SPDX-License-Identifier: GPL-3.0-or-later

package cutter_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
	"github.com/asphaltbuffet/groundhog/internal/job"
)

// No command makes a stroke this long yet, so this can't be tested with a command line.
func TestRunSendsALongStrokeWithoutWaiting(t *testing.T) {
	t.Parallel()

	const points = 500

	mat, err := job.FindMat("12x12")
	require.NoError(t, err)

	wave := make(job.Shape, 0, points)
	for i := range points {
		wave = append(wave, job.Point{X: float64(100 + i%2), Y: float64(i) / 2})
	}

	long, err := job.New(mat, job.Placement{}, job.Correction{}, []job.Shape{wave}, []job.Pass{{
		Tool: job.Pen(), Force: 10, Speed: 10, Repeat: 2, Shapes: []job.Shape{wave},
	}}, nil)
	require.NoError(t, err)

	machine := cuttertest.WithPen()

	synctest.Test(t, func(t *testing.T) { require.NoError(t, cutter.Run(t.Context(), machine, long, cutter.Watch{})) })

	assert.Empty(t, machine.Faults)

	// The first stroke goes from its M to the M of the second one.
	isStart := func(write string) bool { return strings.HasPrefix(write, "M") }
	start := slices.IndexFunc(machine.Writes, isStart)
	length := 1 + slices.IndexFunc(machine.Writes[start+1:], isStart)
	stroke := machine.Writes[start : start+length]

	queries := slices.Index(stroke, cuttertest.StatusQuery)
	require.Greater(t, queries, 1, "the stroke should need several pieces")

	for _, write := range stroke[queries:] {
		assert.Equal(t, cuttertest.StatusQuery, write, "a query was sent inside a stroke")
	}

	for i, piece := range stroke[:queries] {
		assert.LessOrEqual(t, len(piece), 1024)
		assert.True(t, strings.HasSuffix(piece, "\x03"))

		if i < queries-1 {
			assert.Greater(t, len(piece), 1024-len("D6096,6096\x03"), "a piece is needlessly short")
		}
	}

	assert.Equal(t, points, strings.Count(strings.Join(stroke[:queries], ""), "\x03"))
}

// lateCancel is a context that is canceled right after it was first asked.
type lateCancel struct {
	context.Context

	asked *bool
}

func (c lateCancel) Err() error {
	if !*c.asked {
		*c.asked = true

		return nil
	}

	return context.Canceled
}

func TestRunSendsNothingWhenCanceledBeforeTheFirstWrite(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()

	synctest.Test(t, func(t *testing.T) {
		ctx := lateCancel{Context: t.Context(), asked: new(bool)}
		err := cutter.Run(ctx, machine, job.Job{Passes: []job.Pass{{}}}, cutter.Watch{})

		assert.ErrorIs(t, err, context.Canceled)
	})

	assert.Empty(t, machine.Writes)
}

// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
	"github.com/asphaltbuffet/groundhog/internal/usb"
)

const (
	cancelMessage  = "canceling: the cutter usually stops within a few seconds, but may go on drawing"
	reloadAdvice   = "Make sure to unload and reload the mat before the next job."
	longLineSVG    = "/long.svg"
	longLinePoints = 300 // enough for several writes
)

// TestMain starts the handling of signals before any test does. Its goroutine would otherwise belong to
// the first bubble that asks for a signal.
func TestMain(m *testing.M) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP)
	signal.Stop(signals)

	m.Run()
}

// drawCanceling runs a command line in a bubble, for somebody who can press Ctrl+C: arrange says when. If
// the question is asked, they press it then, and answer yes.
func drawCanceling(
	t *testing.T, machine *cuttertest.Machine, line string, arrange func(ctrlC context.CancelFunc),
) sealeyetest.Result {
	t.Helper()

	var (
		code           int
		stdout, stderr strings.Builder
	)

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		arrange(cancel)

		files := penFiles()
		require.NoError(t, writeFile(files, longLineSVG, longLine()))

		code = appWithFiles(hostWith(machine)).Invoke(ctx, sealeye.Invocation{
			Args: strings.Fields(line), Env: map[string]string{"HOME": "/home/me"}, Files: files, Dir: "/",
			Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
			Answer: func(string) (string, bool) {
				cancel()

				return "yes", true
			},
		}).Code
	})

	assert.Empty(t, machine.Faults)

	return sealeyetest.Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func writeFile(files *sealeyetest.Files, path, content string) error {
	file, err := files.Create(path, 0o600)
	if err != nil {
		return err
	}

	if _, err = file.Write([]byte(content)); err != nil {
		return err
	}

	return file.Close()
}

// longLine is artwork with one shape that takes several writes to send.
func longLine() string {
	var points strings.Builder
	for i := range longLinePoints {
		fmt.Fprintf(&points, "%d,%d ", 10+i%2*50, 10+i%100)
	}

	return `<svg xmlns="http://www.w3.org/2000/svg" width="100mm" height="150mm" viewBox="0 0 100 150">` +
		`<polyline fill="none" stroke="black" points="` + points.String() + `"/></svg>`
}

// onStroke calls do once, when the first stroke has been sent.
func onStroke(machine *cuttertest.Machine, do func()) {
	machine.OnCommands = func(text string) {
		if strings.HasPrefix(text, "M") {
			machine.OnCommands = nil

			do()
		}
	}
}

// onStatusAfter calls do at the first status query after the given time. The machine isn't safe to change from
// another goroutine, such as that of a timer.
func onStatusAfter(machine *cuttertest.Machine, after time.Duration, do func()) {
	at := time.Now().Add(after)
	machine.OnStatus = func(string) {
		if time.Now().After(at) {
			machine.OnStatus = nil

			do()
		}
	}
}

// assertCanceled checks that nothing but the cancel sequence followed the given number of writes.
func assertCanceled(t *testing.T, machine *cuttertest.Machine, got sealeyetest.Result, before int) {
	t.Helper()

	sent := machine.Commands()
	require.Len(t, sent, before+2, "%q", commands(sent))
	assert.Equal(t, cuttertest.CancelRequest, sent[before])
	assert.Equal(t, finishCommands, commands(sent)[before+1])

	assert.Equal(t, 130, got.Code)
	assert.Contains(t, got.Stderr, cancelMessage)
	assert.Contains(t, got.Stderr, "Pause then Unload")
	assert.Contains(t, got.Stderr, "power button")
	assert.Contains(t, got.Stderr, "Ctrl+C again")
	assert.Contains(t, got.Stderr, "may leave the cutter moving")
	assert.Contains(t, got.Stderr, "if you do, unload and reload the mat")
	assert.Contains(t, got.Stderr, "groundhog: the job was canceled\n")
	assert.NotContains(t, got.Stderr, reloadAdvice)
	assert.True(t, machine.Closed)
}

func TestDrawCancelDuringAStroke(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawCanceling(t, machine, "draw "+longLineSVG+" -p gel --yes", func(ctrlC context.CancelFunc) {
		onStroke(machine, ctrlC)
	})

	// The setup, the settings and the first write of the stroke: the rest is not sent.
	assertCanceled(t, machine, got, 3)
}

func TestDrawCancelBetweenStrokes(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawCanceling(t, machine, "test draw -p gel --yes", func(ctrlC context.CancelFunc) {
		machine.OnStatus = func(code string) {
			// The circle is done, and the square hasn't been sent.
			if code == cuttertest.StateReady && len(machine.Commands()) == 3 {
				machine.OnStatus = nil

				ctrlC()
			}
		}
	})

	assertCanceled(t, machine, got, 3)
}

func TestDrawCancelWhilePaused(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawCanceling(t, machine, "test draw -p gel --yes", func(ctrlC context.CancelFunc) {
		onStroke(machine, func() {
			machine.Pause(time.Hour)
			onStatusAfter(machine, time.Minute, ctrlC)
		})
	})

	assertCanceled(t, machine, got, 3)
	// Somebody who is canceling must not be told to resume.
	assert.Equal(t, 1, strings.Count(got.Stderr, "the cutter is paused"), got.Stderr)
}

// Nothing has moved yet, so there is nothing to cancel and no mat to reload.
func TestDrawCancelAtTheQuestion(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawCanceling(t, machine, "test draw -p gel", func(context.CancelFunc) {})

	assert.Equal(t, 130, got.Code)
	assert.Empty(t, machine.Commands(), "only queries may be sent")
	assert.NotContains(t, got.Stderr, cancelMessage)
	assert.NotContains(t, got.Stderr, reloadAdvice)
	assert.NotContains(t, got.Stderr, "groundhog:")
	assert.True(t, machine.Closed)
}

// Drawing goes on after a pause at the cutter, which then answers only the status query.
func TestDrawReportsAPause(t *testing.T) {
	t.Parallel()

	const pause = time.Hour

	machine := cuttertest.WithPen()

	var during []string // what was sent while paused

	onStroke(machine, func() {
		machine.Pause(pause)
		from := len(machine.Writes)
		onStatusAfter(machine, pause-time.Second, func() { during = slices.Clone(machine.Writes[from:]) })
	})

	got := drawWith(t, machine, "test draw -p gel --yes -qq")

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Equal(t, 1, strings.Count(got.Stderr, "the cutter is paused; resume it there"), got.Stderr)
	assert.NotEmpty(t, during)
	assert.Equal(t, []string{cuttertest.StatusQuery}, slices.Compact(during))
	assert.Len(t, machine.Commands(), 5)
}

// Each of these ends the job without the finish sequence.
func TestDrawEndsEarly(t *testing.T) {
	t.Parallel()

	const lost = "it may keep going for a minute or more. To stop it, press Pause then Unload, or use the power button."

	unload := func(m *cuttertest.Machine) { m.State = cuttertest.StateNoMat }
	unplug := func(m *cuttertest.Machine) { m.WriteErr = usb.ErrDisconnected }

	tests := map[string]struct {
		change func(m *cuttertest.Machine)
		want   []string
	}{
		"mat unloaded": {unload, []string{"the cutter stopped during the job; its status is no media loaded"}},
		"canceled at the cutter": {
			func(m *cuttertest.Machine) { m.State = cuttertest.StateCanceling },
			[]string{"the job was canceled at the cutter"},
		},
		"mat unloaded while paused": {
			func(m *cuttertest.Machine) {
				m.Pause(time.Hour)
				onStatusAfter(m, time.Minute, func() { unload(m) })
			},
			[]string{"the cutter is paused", "its status is no media loaded"},
		},
		"disconnected": {unplug, []string{"lost the connection to the cutter", lost, "disconnected"}},
		"disconnected while paused": {
			func(m *cuttertest.Machine) {
				m.Pause(time.Hour)
				onStatusAfter(m, time.Minute, func() { unplug(m) })
			},
			[]string{lost},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			machine := cuttertest.WithPen()
			onStroke(machine, func() { test.change(machine) })

			got := drawWith(t, machine, "test draw -p gel --yes")

			assert.Equal(t, 1, got.Code)

			for _, want := range append(test.want, reloadAdvice) {
				assert.Contains(t, got.Stderr, want)
			}

			assert.Len(t, machine.Commands(), 3, "nothing may be sent again, or after the failure")
			assert.True(t, machine.Closed)
		})
	}
}

// The command's context is canceled, so the library prints nothing: groundhog has to.
func TestDrawCancelThatFails(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawCanceling(t, machine, "test draw -p gel --yes", func(ctrlC context.CancelFunc) {
		onStroke(machine, func() {
			machine.WriteErr = usb.ErrDisconnected
			ctrlC()
		})
	})

	assert.Equal(t, 130, got.Code)
	assert.Contains(t, got.Stderr, "lost the connection to the cutter")
	assert.Contains(t, got.Stderr, reloadAdvice)
	assert.Equal(t, cuttertest.CancelRequest, machine.Writes[len(machine.Writes)-1],
		"it is sent once, with nothing after it")
}

// This one sends a real signal to the test process, so it runs in real time. It isn't parallel, because
// the signal would cancel the jobs of other tests too.
//
//nolint:paralleltest // see above
func TestDrawCancelsOnHangup(t *testing.T) {
	if signal.Ignored(syscall.SIGHUP) {
		t.Skip("SIGHUP is ignored here")
	}

	machine := cuttertest.WithPen()
	machine.Moving = time.Second

	onStroke(machine, func() {
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGHUP))
		time.Sleep(100 * time.Millisecond) // for the signal to arrive
	})

	got := runWithHost(t, hostWith(machine), "test draw -p gel --yes", penFiles())

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, cancelMessage)
	assert.Contains(t, got.Stderr, "groundhog: the job was canceled\n")
	assert.Contains(t, machine.Commands(), cuttertest.CancelRequest)
	assert.Equal(t, finishCommands, commands(machine.Commands())[len(machine.Commands())-1])
	assert.Empty(t, machine.Faults)
}

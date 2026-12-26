// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

const (
	penQuestion = "Pen in holder 1, 12x12 mat, material in place. Start drawing?"

	setupCommands  = `TG1 FN0 TB50,0 \0,0 Z6096,6096 J1`
	finishCommands = `L0 \0,0 M0,0 J0 FN0 TB50,0`

	// 20 units per mm, down the mat first. The circle's points were calculated outside of groundhog.
	circleCommands = "M100,160 D113,158 D126,154 D137,147 D147,137 D154,126 D158,113 D160,100 D158,87 D154,74 " +
		"D147,63 D137,53 D126,46 D113,42 D100,40 D87,42 D74,46 D63,53 D53,63 D46,74 D42,87 D40,100 D42,113 " +
		"D46,126 D53,137 D63,147 D74,154 D87,158 D100,160"
	squareCommands = "M0,0 D0,200 D200,200 D200,0 D0,0"
)

// drawWith runs a command line in a bubble with a fake clock, for a user with a pen preset and a usual mat.
func drawWith(
	t *testing.T, machine *cuttertest.Machine, line string, opts ...sealeyetest.Option,
) sealeyetest.Result {
	t.Helper()

	var got sealeyetest.Result

	synctest.Test(t, func(t *testing.T) {
		got = runWithHost(t, hostWith(machine), line, penFiles(), opts...)
	})

	assert.Empty(t, machine.Faults)

	return got
}

// drawAndAnswer is like drawWith, but calls answer when the question is asked. sealeyetest can only give
// an answer that is known beforehand. See https://github.com/asphaltbuffet/sealeye/issues/81.
func drawAndAnswer(t *testing.T, machine *cuttertest.Machine, line string, answer func() string) sealeyetest.Result {
	t.Helper()

	var (
		code           int
		stdout, stderr strings.Builder
	)

	synctest.Test(t, func(t *testing.T) {
		files := penFiles()

		code = appWithFiles(hostWith(machine), files).Invoke(t.Context(), sealeye.Invocation{
			Args: strings.Fields(line), Env: map[string]string{"HOME": "/home/me"}, Files: files, Dir: "/",
			Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
			Answer: func(question string) (string, bool) {
				assert.Equal(t, penQuestion, question)

				return answer(), true
			},
		}).Code
	})

	assert.Empty(t, machine.Faults)

	return sealeyetest.Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func penFiles() *sealeyetest.Files {
	return sealeyetest.NewFiles(map[string]string{configFile: usualMat, presetsDir + "gel.toml": penPreset})
}

// commands writes what was sent with a space for each end mark, as the spec does.
func commands(writes []string) []string {
	var readable []string
	for _, write := range writes {
		readable = append(readable, strings.TrimSuffix(strings.ReplaceAll(write, "\x03", " "), " "))
	}

	return readable
}

func TestDrawSendsTheWholeJob(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawWith(t, machine, "test draw -p gel", sealeyetest.Answer(penQuestion, "yes"))

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.True(t, machine.Closed)
	assert.Equal(t, []string{
		setupCommands,
		"FX10,1 TJ3 !12,1 FC0,1,1 FE0,1 FF0,0,1",
		circleCommands,
		squareCommands,
		finishCommands,
	}, commands(machine.Commands()))
}

// Each of these is wrong with the cutter, and is a warning instead if the user overrides it.
func TestDrawChecksTheCutter(t *testing.T) {
	t.Parallel()

	const reseat = "; reseat the tool, or use --ignore-tool-check if you are sure that it's the right one"

	tests := map[string]struct {
		change   func(m *cuttertest.Machine)
		want     string // the error
		override string // empty if there is none
		warning  string // with the override
	}{
		"unverified firmware": {
			func(m *cuttertest.Machine) { m.Firmware = "CAMEO 4 PRO V1.18    " },
			"the firmware CAMEO 4 PRO V1.18 isn't verified; use --ignore-firmware-check to run the job anyway",
			"--ignore-firmware-check",
			"the firmware CAMEO 4 PRO V1.18 isn't verified",
		},
		"unreadable firmware": {
			func(m *cuttertest.Machine) { m.Firmware = "CAMEO\x01" },
			`the firmware unknown (raw "CAMEO\x01") isn't verified`,
			"--ignore-firmware-check",
			`the firmware unknown (raw "CAMEO\x01") isn't verified`,
		},
		"empty holder": {
			func(m *cuttertest.Machine) { m.Tools = " 0, 7" },
			"holder 1 is empty, but the job needs a pen" + reseat,
			"--ignore-tool-check",
			"holder 1 is empty, but the job needs a pen",
		},
		"another tool": {
			func(m *cuttertest.Machine) { m.Tools = " 2, 0" },
			"holder 1 reports AutoBlade, but the job needs a pen" + reseat,
			"--ignore-tool-check",
			"holder 1 reports AutoBlade, but the job needs a pen",
		},
		"sensor error": {
			func(m *cuttertest.Machine) { m.Tools = " 255, 0" },
			"holder 1 reports sensor error, but the job needs a pen",
			"--ignore-tool-check",
			"holder 1 reports sensor error, but the job needs a pen",
		},
		"unreadable tools": {
			func(m *cuttertest.Machine) { m.Tools = "7,0" },
			`holder 1 reports unknown (raw "7,0"), but the job needs a pen`,
			"--ignore-tool-check",
			`holder 1 reports unknown (raw "7,0"), but the job needs a pen`,
		},
		"no mat": {
			func(m *cuttertest.Machine) { m.State = cuttertest.StateNoMat },
			"no mat is loaded; load it, then try again", "", "",
		},
		"busy": {
			func(m *cuttertest.Machine) { m.State = cuttertest.StateBusy },
			"the cutter is busy; try again when it has finished", "", "",
		},
		"paused": {
			func(m *cuttertest.Machine) { m.State = cuttertest.StatePaused },
			"the cutter is paused; finish or cancel its job, then try again", "", "",
		},
		"unknown status": {
			func(m *cuttertest.Machine) { m.State = "9" },
			`the cutter isn't ready; its status is unknown (raw "9")`, "", "",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// Everything that isn't the right override, to show that it makes no difference.
			others := strings.Replace(" --yes --ignore-firmware-check --ignore-tool-check", test.override, "", 1)

			for _, flags := range []string{"", others} {
				machine := cuttertest.WithPen()
				test.change(machine)

				got := drawWith(t, machine, "test draw -p gel"+flags)

				assert.Equal(t, 1, got.Code)
				assert.Empty(t, got.Stdout)
				assert.Contains(t, got.Stderr, test.want)
				assert.Empty(t, machine.Commands(), "only queries may be sent")
				assert.True(t, machine.Closed)
			}

			if test.override == "" {
				return
			}

			machine := cuttertest.WithPen()
			test.change(machine)

			got := drawWith(t, machine, "test draw -p gel "+test.override, sealeyetest.Answer(penQuestion, "yes"))

			assert.Equal(t, 0, got.Code, got.Stderr)
			assert.Equal(t, 1, strings.Count(got.Stderr, "warning: "+test.warning+"\n"), got.Stderr)
			assert.NotEmpty(t, machine.Commands())
		})
	}
}

// What the other holder has is shown, but it never blocks a job.
func TestDrawShowsTheOtherHolder(t *testing.T) {
	t.Parallel()

	for code, name := range map[string]string{"0": "empty", "5": "rotary blade", "255": "sensor error", "99": "unknown"} {
		machine := cuttertest.WithPen()
		machine.Tools = " 7, " + code

		got := drawWith(t, machine, "test draw -p gel", sealeyetest.Answer(penQuestion, "yes"))

		assert.Equal(t, 0, got.Code, got.Stderr)
		assert.Contains(t, got.Stderr, "\nTool 1        sketch pen\nTool 2        "+name)
		assert.NotContains(t, got.Stderr, "warning")
	}
}

// Here something changes at the cutter while the question is open.
func TestDrawChecksAgainAfterTheAnswer(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		change func(m *cuttertest.Machine)
		args   string
		want   string
		runs   bool
	}{
		"tool taken out": {
			func(m *cuttertest.Machine) { m.Tools = " 0, 0" }, "",
			"holder 1 is empty, but the job needs a pen", false,
		},
		"tool taken out, overridden": {
			func(m *cuttertest.Machine) { m.Tools = " 0, 0" }, " --ignore-tool-check",
			"warning: holder 1 is empty, but the job needs a pen\n", true,
		},
		"mat unloaded": {
			func(m *cuttertest.Machine) { m.State = cuttertest.StateNoMat }, " --ignore-tool-check",
			"no mat is loaded", false,
		},
		"paused": {
			func(m *cuttertest.Machine) { m.State = cuttertest.StatePaused }, "",
			"the cutter is paused", false,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			machine := cuttertest.WithPen()
			got := drawAndAnswer(t, machine, "test draw -p gel"+test.args, func() string {
				test.change(machine)

				return "yes"
			})

			assert.Contains(t, got.Stderr, test.want)

			if test.runs {
				assert.Equal(t, 0, got.Code)
				assert.NotEmpty(t, machine.Commands())
			} else {
				assert.Equal(t, 1, got.Code)
				assert.Empty(t, machine.Commands(), "only queries may be sent")
			}
		})
	}
}

func TestDrawRefusesABadJobBeforeOpeningTheCutter(t *testing.T) {
	t.Parallel()

	for args, want := range map[string]string{
		"-p gel --offset 300,0": "the job covers 300 to 310 mm across",
		"-p none":               `there is no preset "none"`,
		"-p gel --force 34":     "must be between 1 and 33",
		"-p gel --mat 24x24":    `the mat "24x24" isn't supported yet`,
	} {
		host := hostWith(cuttertest.WithPen())
		got := runWithHost(
			t, host, "test draw --yes --ignore-tool-check --ignore-firmware-check "+args, penFiles(),
		)

		assert.NotEqual(t, 0, got.Code)
		assert.Contains(t, got.Stderr, want)
		assert.Empty(t, host.opened, args)
	}
}

// The result tells what the cutter had when the job started, not when the question was asked.
func TestDrawJSONAfterAChange(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawAndAnswer(t, machine, "test draw -p gel --json -qq --ignore-tool-check", func() string {
		machine.Tools = " 2, 0"

		return "yes"
	})

	assert.Equal(t, 0, got.Code)
	assert.Contains(t, got.Stderr, "warning: holder 1 reports AutoBlade, but the job needs a pen\n")
	assert.Contains(t, got.Stdout, `"holder 1 reports AutoBlade, but the job needs a pen"`)
	assert.Contains(t, got.Stdout, `"value": "AutoBlade"`)
	assert.NotContains(t, got.Stdout, "sketch pen")
}

func TestDrawWithoutACutter(t *testing.T) {
	t.Parallel()

	got := runWithHost(t, &fakeHost{}, "test draw -p gel --yes", penFiles())

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "no cutter found")
}

func TestDrawShowsTheSummaryAndAsks(t *testing.T) {
	t.Parallel()

	got := drawWith(t, cuttertest.WithPen(), "test draw -p gel --offset 20,35.5",
		sealeyetest.Terminal(), sealeyetest.Stdin("y\n"))

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Empty(t, got.Stdout)
	assert.Contains(t, got.Stderr, `Mat           12x12
Offset        20 mm across, 35.5 mm down
Size          10 x 10 mm
Tool 1        sketch pen
Tool 2        empty

The job starts from the cutter's current origin, which groundhog can't check. Unload and reload the mat if
the last job didn't finish cleanly, or if you aren't sure.
`)
	assert.Contains(t, got.Stderr, penQuestion+" [y/N]: ")
}

func TestDrawWarningsComeLast(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	machine.Tools = " 2, 0"

	got := drawWith(t, machine, "test draw -p gel --ignore-tool-check",
		sealeyetest.Terminal(), sealeyetest.Stdin("n\n"))

	assert.Contains(t, got.Stderr,
		"if you aren't sure.\n\nwarning: holder 1 reports AutoBlade, but the job needs a pen\n"+penQuestion)
}

func TestDrawDeclined(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]string{"Enter": "\n", "no": "no\n", "end of input": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			machine := cuttertest.WithPen()
			got := drawWith(t, machine, "test draw -p gel", sealeyetest.Terminal(), sealeyetest.Stdin(answer))

			assert.Equal(t, 1, got.Code)
			assert.Empty(t, machine.Commands(), "only queries may be sent")
			assert.True(t, machine.Closed)
		})
	}
}

func TestDrawWithoutATerminal(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawWith(t, machine, "test draw -p gel", sealeyetest.Stdin("y\n"))

	assert.Equal(t, 2, got.Code)
	assert.Contains(t, got.Stderr, "without a terminal; use --yes")
	assert.Empty(t, machine.Commands(), "only queries may be sent")
}

func TestDrawYes(t *testing.T) {
	t.Parallel()

	const warning = "warning: holder 1 is empty, but the job needs a pen\n"

	tests := map[string]struct {
		flags            string
		summary, warning bool
	}{
		"plain":      {"", true, true},
		"quiet":      {"-q", false, true},
		"very quiet": {"-qq", false, true},
		"JSON":       {"--json", false, true},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			machine := cuttertest.WithPen()
			machine.Tools = " 0, 0"

			got := drawWith(t, machine, "test draw -p gel --yes --ignore-tool-check "+test.flags)

			assert.Equal(t, 0, got.Code, got.Stderr)
			assert.NotContains(t, got.Stderr, penQuestion)
			assert.Equal(t, test.summary, strings.Contains(got.Stderr, "Pass 1"))
			assert.Equal(t, test.warning, strings.Contains(got.Stderr, warning))
			assert.NotEmpty(t, machine.Commands())
		})
	}
}

// Nobody should be asked about something they can't see.
func TestDrawAlwaysShowsWhatItAsksAbout(t *testing.T) {
	t.Parallel()

	got := drawWith(t, cuttertest.WithPen(), "test draw -p gel -qq", sealeyetest.Answer(penQuestion, "no"))

	assert.Contains(t, got.Stderr, "Pass 1")
}

func TestDrawJSON(t *testing.T) {
	t.Parallel()

	got := drawWith(t, cuttertest.WithPen(), "test draw -p gel --yes --json")

	assert.Equal(t, 0, got.Code)
	assert.Empty(t, got.Stderr)
	assert.Contains(t, got.Stdout, `"warnings": []`)
	assert.Contains(t, got.Stdout, `"value": "sketch pen"`)
}

// Each shape is repeated before the next one begins, and the settings go only once.
func TestDrawOverridesAndRepeats(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	got := drawWith(t, machine, "test draw -p gel --yes --force 33 --speed 1 --repeat 2 --offset 20,35.5")

	assert.Equal(t, 0, got.Code, got.Stderr)

	sent := commands(machine.Commands())
	if !assert.Len(t, sent, 7) {
		return
	}

	const square = "M710,400 D710,600 D910,600 D910,400 D710,400"

	assert.Equal(t, "FX33,1 TJ3 !1,1 FC0,1,1 FE0,1 FF0,0,1", sent[1])
	assert.True(t, strings.HasPrefix(sent[2], "M810,560 "))
	assert.Equal(t, sent[2], sent[3])
	assert.Equal(t, []string{square, square, finishCommands}, sent[4:])
}

// Drawing goes on after a pause at the cutter, which then answers only the status query.
func TestDrawWaitsWhilePaused(t *testing.T) {
	t.Parallel()

	machine := cuttertest.WithPen()
	machine.OnCommands = func(text string) {
		if strings.HasPrefix(text, "M") {
			machine.Pause(time.Hour)
		}
	}

	got := drawWith(t, machine, "test draw -p gel --yes")

	assert.Equal(t, 0, got.Code, got.Stderr)
	assert.Len(t, machine.Commands(), 5)
}

func TestDrawStopsWhenSomethingFails(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		change func(m *cuttertest.Machine)
		want   string
	}{
		"mat unloaded": {
			func(m *cuttertest.Machine) { m.State = cuttertest.StateNoMat },
			"the cutter stopped during the job; its status is no media loaded",
		},
		"write fails": {
			func(m *cuttertest.Machine) { m.WriteErr = errors.New("unplugged") }, "unplugged",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			machine := cuttertest.WithPen()
			machine.OnCommands = func(text string) {
				if strings.HasPrefix(text, "M") {
					test.change(machine)
				}
			}

			got := drawWith(t, machine, "test draw -p gel --yes")

			assert.Equal(t, 1, got.Code)
			assert.Contains(t, got.Stderr, test.want)
			assert.True(t, machine.Closed)
			assert.Len(t, machine.Commands(), 3, "nothing may be sent again, or after the failure")
		})
	}
}

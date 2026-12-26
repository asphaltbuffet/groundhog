// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/cmd"
	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
	"github.com/asphaltbuffet/groundhog/internal/firmware"
	"github.com/asphaltbuffet/groundhog/internal/usb"
)

func TestApp(t *testing.T) {
	t.Parallel()

	sealeyetest.Check(t, cmd.NewApp)
}

// fakeHost is a computer with the given devices, all of which lead to the same cutter.
type fakeHost struct {
	devices []usb.Device
	scanErr error
	cutter  cutter.Transport
	openErr error
	opened  []usb.Device
}

func (h *fakeHost) Devices(uint16) ([]usb.Device, error) { return h.devices, h.scanErr }

func (h *fakeHost) Open(d usb.Device) (cutter.Transport, error) {
	h.opened = append(h.opened, d)

	if h.openErr != nil {
		return nil, h.openErr
	}

	return h.cutter, nil
}

func pro() usb.Device { return usb.Device{Vendor: 0x0b4d, Product: 0x1139, Bus: 1, Address: 14} }

func hostWith(fake cutter.Transport) *fakeHost {
	return &fakeHost{devices: []usb.Device{pro()}, cutter: fake}
}

// verifiedRecord has the firmware of the fake and the recorded cutters, so that tests about other
// things see no remarks about it.
func verifiedRecord() firmware.Record {
	return firmware.Record{Verified: []firmware.Verified{
		{Text: "CAMEO 4 PRO V5.05", Evidence: "https://example.com/5.05"},
		{Text: "CAMEO 4 PRO V1.20", Evidence: "https://example.com/1.20"},
	}}
}

// run runs a command line in a bubble with a fake clock. The cutter's firmware is verified.
func run(t *testing.T, host *fakeHost, line string, opts ...sealeyetest.Option) sealeyetest.Result {
	t.Helper()

	return runWithRecord(t, host, verifiedRecord(), line, opts...)
}

// runWithRecord is like run, with the given facts about firmware.
func runWithRecord(
	t *testing.T, host *fakeHost, record firmware.Record, line string, opts ...sealeyetest.Option,
) sealeyetest.Result {
	t.Helper()

	var got sealeyetest.Result

	synctest.Test(t, func(t *testing.T) {
		got = sealeyetest.Run(t, cmd.NewAppWith(host, record), line, opts...)
	})

	return got
}

func TestStatus(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	got := run(t, hostWith(fake), "status")

	assert.Equal(t, 0, got.Code)
	assert.Empty(t, got.Stderr)
	assert.True(t, fake.Closed)
	assert.Equal(t, `Cameo 4 Pro   USB 0b4d:1139
Status        ready
Firmware      CAMEO 4 PRO V5.05
Tool 1        AutoBlade
Tool 2        empty
`, got.Stdout)
}

func TestStatusJSON(t *testing.T) {
	t.Parallel()

	got := run(t, hostWith(cuttertest.Ready()), "status --json")

	assert.Equal(t, 0, got.Code)
	assert.JSONEq(t, `{
		"model": "Cameo 4 Pro",
		"usb_id": "0b4d:1139",
		"status": {"value": "ready", "raw": "0"},
		"firmware": {
			"value": "CAMEO 4 PRO V5.05", "raw": "CAMEO 4 PRO V5.05    ",
			"verified": true, "newer_listed": null
		},
		"tools": [
			{"holder": 1, "value": "AutoBlade", "raw": "2"},
			{"holder": 2, "value": "empty", "raw": "0"}
		],
		"warnings": []
	}`, got.Stdout)
}

func TestStatusVerbose(t *testing.T) {
	t.Parallel()

	got := run(t, hostWith(cuttertest.Ready()), "status --verbose")

	assert.Equal(t, 0, got.Code)
	assert.Contains(t, got.Stdout, `
first status query
  sent      1b 05  "\x1b\x05"
  received  30 03  "0\x03"
firmware query
  sent      46 47 03  "FG\x03"
`)
	assert.Contains(t, got.Stdout, `
tools query
  sent      1b 15  "\x1b\x15"
  received  20 32 2c 20 30 03  " 2, 0\x03"
`)
}

func TestStatusVerboseJSON(t *testing.T) {
	t.Parallel()

	got := run(t, hostWith(&cuttertest.Fake{
		Input:   []cuttertest.Read{{Data: "\xff"}},
		Answers: []cuttertest.Answer{cuttertest.Reply("3\x03")},
	}), "status --verbose --json")

	assert.JSONEq(t, `{
		"model": "Cameo 4 Pro",
		"usb_id": "0b4d:1139",
		"status": {"value": "paused", "raw": "3"},
		"firmware": {
			"value": "unavailable while paused", "raw": null,
			"verified": null, "newer_listed": null
		},
		"tools": [
			{"holder": 1, "value": "unavailable while paused", "raw": null},
			{"holder": 2, "value": "unavailable while paused", "raw": null}
		],
		"warnings": [],
		"exchanges": [
			{
				"query": "discarded input",
				"sent": {"hex": "", "text": ""},
				"received": {"hex": "ff", "text": "\\xff"}
			},
			{
				"query": "first status query",
				"sent": {"hex": "1b 05", "text": "\\x1b\\x05"},
				"received": {"hex": "33 03", "text": "3\\x03"}
			}
		]
	}`, got.Stdout)
}

func TestStatusColors(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	fake.Answers[3] = cuttertest.Reply(" 255, 0\x03")
	got := run(t, hostWith(fake), "status", sealeyetest.Marked())

	assert.Contains(t, got.Stdout, "Status        «good:ready»\n")
	assert.Contains(t, got.Stdout, "Tool 1        «error:sensor error»\n")
	assert.Contains(t, got.Stdout, "Tool 2        empty\n")

	fake = cuttertest.Ready()
	fake.Answers[2] = cuttertest.Reply("2\x03")
	got = run(t, hostWith(fake), "status", sealeyetest.Marked())

	assert.Equal(t, 0, got.Code, "the cutter answered, even though it isn't ready")
	assert.Contains(t, got.Stdout, "Status        «warning:no media loaded»\n")
}

func TestStatusPaused(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	fake.Answers[2] = cuttertest.Reply("3\x03")
	got := run(t, hostWith(fake), "status")

	assert.Equal(t, 0, got.Code)
	assert.Equal(t, `Cameo 4 Pro   USB 0b4d:1139
Status        paused
Firmware      CAMEO 4 PRO V5.05
Tool 1        unavailable while paused
Tool 2        unavailable while paused
`, got.Stdout)
}

func TestStatusUnknownReplies(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	fake.Answers[2] = cuttertest.Reply(" 0\x03")
	fake.Answers[3] = cuttertest.Reply(" 9, 0\x03")
	got := run(t, hostWith(fake), "status")

	assert.Contains(t, got.Stdout, `Status        unknown (raw " 0")`)
	assert.Contains(t, got.Stdout, `Tool 1        unknown (raw "9")`)
}

// Whatever a cutter sends, it can't reach the terminal as a control character.
func TestStatusControlCharacters(t *testing.T) {
	t.Parallel()

	const nasty = "\x1b]0;x\x07\x1b[2J\r\n\u009b31m\x7f\x00\xff\u202e\x9b"

	for _, line := range []string{"status", "status --verbose", "status --json", "status --verbose --json"} {
		fake := &cuttertest.Fake{Input: []cuttertest.Read{{Data: nasty}}}
		for range 4 {
			fake.Answers = append(fake.Answers, cuttertest.Reply(nasty+"\x03"))
		}

		got := run(t, hostWith(fake), line)

		assert.Equal(t, 0, got.Code)
		assert.NotEmpty(t, got.Stdout)

		for _, b := range []byte(strings.ReplaceAll(got.Stdout+got.Stderr, "\n", "")) {
			assert.True(t, b >= ' ' && b <= '~', "%s printed %#x", line, b)
		}
	}
}

func TestStatusNothingToOpen(t *testing.T) {
	t.Parallel()

	other := usb.Device{Vendor: 0x0b4d, Product: 0x1137, Bus: 2, Address: 3}
	second := pro()
	second.Address = 15

	tests := []struct {
		name    string
		devices []usb.Device
		want    []string
	}{
		{"no cutter", nil, []string{"no cutter found", "switched on", "cable"}},
		{"other device", []usb.Device{other}, []string{"0b4d:1137", "not supported"}},
		{
			"two cutters",
			[]usb.Device{pro(), second},
			[]string{"bus 1 device 14", "bus 1 device 15", "connect only one"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			host := &fakeHost{devices: tt.devices}
			got := run(t, host, "status")

			assert.Equal(t, 1, got.Code)
			assert.Empty(t, got.Stdout)
			assert.Empty(t, host.opened)

			for _, want := range tt.want {
				assert.Contains(t, got.Stderr, want)
			}
		})
	}
}

func TestStatusIgnoresOtherDevicesBesideTheCutter(t *testing.T) {
	t.Parallel()

	host := hostWith(cuttertest.Ready())
	host.devices = append([]usb.Device{{Vendor: 0x0b4d, Product: 0x1137}}, host.devices...)

	assert.Equal(t, 0, run(t, host, "status").Code)
	assert.Equal(t, []usb.Device{pro()}, host.opened)
}

func TestStatusOpenFails(t *testing.T) {
	t.Parallel()

	for err, want := range map[error]string{
		usb.ErrPermission:   "groundhog udev-rule",
		usb.ErrBusy:         "CUPS",
		usb.ErrDisconnected: "disconnected",
		usb.ErrNoPrinter:    "printer interface",
	} {
		host := hostWith(nil)
		host.openErr = err
		got := run(t, host, "status")

		assert.Equal(t, 1, got.Code)
		assert.Empty(t, got.Stdout)
		assert.Contains(t, got.Stderr, want)
	}
}

func TestStatusScanFails(t *testing.T) {
	t.Parallel()

	got := run(t, &fakeHost{scanErr: errors.New("no sysfs")}, "status")

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "no sysfs")
}

// Values that were read before a failure are still shown.
func TestStatusQueryFails(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	fake.Answers[2] = cuttertest.Answer{Reads: []cuttertest.Read{{Err: usb.ErrDisconnected}}}
	got := run(t, hostWith(fake), "status --verbose")

	assert.Equal(t, 1, got.Code)
	assert.True(t, fake.Closed)
	assert.Contains(t, got.Stderr, "second status query")
	assert.Contains(t, got.Stderr, "disconnected")
	assert.Contains(t, got.Stdout, `Firmware      CAMEO 4 PRO V5.05
Tool 1        not read
Tool 2        not read
`)
	assert.Contains(t, got.Stdout, "  received  nothing\n")
}

func TestStatusSilence(t *testing.T) {
	t.Parallel()

	got := run(t, hostWith(&cuttertest.Fake{}), "status")

	assert.Equal(t, 1, got.Code)
	assert.Contains(t, got.Stderr, "first status query")
	assert.Contains(t, got.Stderr, "did not reply")
}

func TestStatusWarnsIfClosingFails(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	fake.CloseErr = errors.New("stuck")
	got := run(t, hostWith(fake), "status")

	assert.Equal(t, 0, got.Code)
	assert.Contains(t, got.Stdout, "ready")
	assert.Contains(t, got.Stderr, "warning: ")
	assert.Contains(t, got.Stderr, "stuck")
}

func TestStatusInterrupted(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, cancel)

		var stdout, stderr strings.Builder

		fake := &cuttertest.Fake{}
		got := cmd.NewAppWith(hostWith(fake), verifiedRecord()).Invoke(ctx, sealeye.Invocation{
			Args: []string{"status"}, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		})

		assert.Equal(t, 130, got.Code)
		assert.True(t, fake.Closed)
	})
}

func TestStatusUsage(t *testing.T) {
	t.Parallel()

	host := hostWith(cuttertest.Ready())
	got := run(t, host, "status FG")

	require.Equal(t, 2, got.Code)
	assert.Empty(t, host.opened)
}

// SPDX-License-Identifier: GPL-3.0-or-later

package cutter_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
)

func TestQueryReadsEverything(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := cuttertest.Ready()

		got, err := cutter.Query(t.Context(), fake)

		require.NoError(t, err)
		assert.Equal(t, []string{"\x1b\x05", "FG\x03", "\x1b\x05", "\x1b\x15"}, fake.Sent)
		assert.Equal(t, &cutter.Reading{Value: "ready", Raw: "0"}, got.Status)
		assert.Equal(t, &cutter.Reading{Value: "CAMEO 4 PRO V5.05", Raw: "CAMEO 4 PRO V5.05    "}, got.Firmware)
		assert.Equal(t, []cutter.Reading{{Value: "AutoBlade", Raw: "2"}, {Value: "empty", Raw: "0"}}, got.Tools)
	})
}

// query runs Query against a cutter in a bubble with a fake clock, and says how long it took.
func query(t *testing.T, fake *cuttertest.Fake) (cutter.Report, time.Duration, error) {
	t.Helper()

	var (
		report cutter.Report
		took   time.Duration
		err    error
	)

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		report, err = cutter.Query(t.Context(), fake)
		took = time.Since(start)
	})

	return report, took, err
}

func TestStatusCodes(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]string{
		"0":       "ready",
		"1":       "busy",
		"2":       "no media loaded",
		"4":       "canceling",
		"5":       "rejected",
		"6":       "unknown",
		"":        "unknown",
		" 0":      "unknown",
		"0 ":      "unknown",
		"00":      "unknown",
		"0\r\n":   "unknown",
		"\x1b[2J": "unknown",
	} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			fake := cuttertest.Ready()
			fake.Answers[2] = cuttertest.Reply(raw + "\x03")

			got, _, err := query(t, fake)

			require.NoError(t, err)
			assert.Equal(t, &cutter.Reading{Value: want, Raw: raw}, got.Status)
		})
	}
}

func TestFirmware(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]string{
		"CAMEO 4 V5.05    ": "CAMEO 4 V5.05",
		"SOMETHING ELSE":    "SOMETHING ELSE",
		"":                  "unknown",
		"    ":              "unknown",
		"CAMEO\x1b[2J":      "unknown",
		"CAMEO\u009b2J":     "unknown",
		"CAMEO\xff":         "unknown",
	} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			fake := cuttertest.Ready()
			fake.Answers[1] = cuttertest.Reply(raw + "\x03")

			got, _, err := query(t, fake)

			require.NoError(t, err)
			assert.Equal(t, &cutter.Reading{Value: want, Raw: raw}, got.Firmware)
		})
	}
}

func TestToolCodes(t *testing.T) {
	t.Parallel()

	tests := map[string][]cutter.Reading{
		" 0, 1":   {{Value: "empty", Raw: "0"}, {Value: "ratchet blade", Raw: "1"}},
		" 2, 3":   {{Value: "AutoBlade", Raw: "2"}, {Value: "deep-cut blade", Raw: "3"}},
		" 4, 5":   {{Value: "kraft blade", Raw: "4"}, {Value: "rotary blade", Raw: "5"}},
		" 6, 7":   {{Value: "punch tool", Raw: "6"}, {Value: "sketch pen", Raw: "7"}},
		" 8, 255": {{Value: "foil tool", Raw: "8"}, {Value: "sensor error", Raw: "255"}},
		" 9, 02":  {{Value: "unknown", Raw: "9"}, {Value: "unknown", Raw: "02"}},
	}

	// None of these has the expected form, so nothing says which part belongs to which holder.
	for _, raw := range []string{"", "2, 0", " 2,0", " 2", " 2, 0, 1", " 2, 0 ", " x, 0", " 2,  0"} {
		tests[raw] = []cutter.Reading{{Value: "unknown", Raw: raw}, {Value: "unknown", Raw: raw}}
	}

	for raw, want := range tests {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			fake := cuttertest.Ready()
			fake.Answers[3] = cuttertest.Reply(raw + "\x03")

			got, _, err := query(t, fake)

			require.NoError(t, err)
			assert.Equal(t, want, got.Tools)
		})
	}
}

func TestPausedAtFirstStatus(t *testing.T) {
	t.Parallel()

	fake := &cuttertest.Fake{Answers: []cuttertest.Answer{cuttertest.Reply("3\x03")}}

	got, _, err := query(t, fake)

	require.NoError(t, err)
	assert.Equal(t, []string{"\x1b\x05"}, fake.Sent)
	assert.Equal(t, &cutter.Reading{Value: "paused", Raw: "3"}, got.Status)
	assert.True(t, got.Paused())
	assert.Nil(t, got.Firmware)
	assert.Nil(t, got.Tools)
}

func TestPausedAtSecondStatus(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	fake.Answers[2] = cuttertest.Reply("3\x03")

	got, _, err := query(t, fake)

	require.NoError(t, err)
	assert.Equal(t, []string{"\x1b\x05", "FG\x03", "\x1b\x05"}, fake.Sent)
	assert.True(t, got.Paused())
	assert.NotNil(t, got.Firmware)
	assert.Nil(t, got.Tools)
}

func TestSplitReply(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	fake.Answers[1] = cuttertest.Answer{Reads: []cuttertest.Read{
		{Data: "CAM"},
		{Data: ""},
		{Data: "EO 4 PRO", After: 3 * time.Second},
		{Data: " V1.20"},
		{Data: "\x03", After: time.Second},
	}}

	got, _, err := query(t, fake)

	require.NoError(t, err)
	assert.Equal(t, "CAMEO 4 PRO V1.20", got.Firmware.Value)
	assert.Len(t, fake.Sent, 4)
}

// Data that nobody asked for must never be taken for the next answer.
func TestExtraDataAfterReply(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]cuttertest.Answer{
		"in the same read": cuttertest.Reply("1\x03EXTRA\x03"),
		"in its own read":  cuttertest.Reply("1\x03", "EXTRA\x03"),
		"a moment later": {Reads: []cuttertest.Read{
			{Data: "1\x03"}, {Data: "EXTRA\x03", After: 20 * time.Millisecond},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := cuttertest.Ready()
			fake.Answers[0] = answer

			got, _, err := query(t, fake)

			require.NoError(t, err)
			assert.Equal(t, "ready", got.Status.Value)
			assert.Equal(t, "CAMEO 4 PRO V5.05", got.Firmware.Value)
			assert.Contains(t, received(got), "EXTRA\x03")
		})
	}
}

func TestStaleInputIsDiscarded(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	fake.Input = []cuttertest.Read{{Data: "3\x03"}, {}, {Data: "5\x03"}}

	got, _, err := query(t, fake)

	require.NoError(t, err)
	assert.Equal(t, "ready", got.Status.Value)
	assert.Equal(t, cutter.Exchange{Query: "discarded input", Received: []byte("3\x035\x03")}, got.Exchanges[0])
}

func TestEndlessInput(t *testing.T) {
	t.Parallel()

	fake := cuttertest.Ready()
	for range 1000 {
		fake.Input = append(fake.Input, cuttertest.Read{Data: "x", After: 50 * time.Millisecond})
	}

	_, took, err := query(t, fake)

	require.ErrorIs(t, err, cutter.ErrNotQuiet)
	assert.Empty(t, fake.Sent)
	assert.Less(t, took, 5*time.Second)
}

func TestSilence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		query   string
		timeout time.Duration
	}{
		{"first status query", 5 * time.Second},
		{"firmware query", 10 * time.Second},
		{"second status query", 5 * time.Second},
		{"tools query", 5 * time.Second},
	}

	for i, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			t.Parallel()

			fake := cuttertest.Ready()
			fake.Answers = fake.Answers[:i]

			got, took, err := query(t, fake)

			require.ErrorIs(t, err, cutter.ErrNoReply)
			require.ErrorContains(t, err, tt.query)
			assert.Len(t, fake.Sent, i+1, "nothing is sent again")
			assert.InDelta(t, tt.timeout.Seconds(), took.Seconds(), 0.6)
			assert.Equal(t, i > 0, got.Status != nil)
			assert.Equal(t, i > 1, got.Firmware != nil)
			assert.Nil(t, got.Tools)
			assert.Len(t, got.Exchanges, i+1)
		})
	}
}

// A reply without its end isn't a reply.
func TestUnfinishedReply(t *testing.T) {
	t.Parallel()

	fake := &cuttertest.Fake{Answers: []cuttertest.Answer{cuttertest.Reply("0")}}

	got, _, err := query(t, fake)

	require.ErrorIs(t, err, cutter.ErrNoReply)
	assert.Nil(t, got.Status)
	assert.Equal(t, "0", string(got.Exchanges[0].Received))
}

func TestZeroLengthReadsDoNotSpin(t *testing.T) {
	t.Parallel()

	fake := &cuttertest.Fake{Answers: []cuttertest.Answer{{Reads: make([]cuttertest.Read, 100_000)}}}

	_, took, err := query(t, fake)

	require.ErrorIs(t, err, cutter.ErrNoReply)
	assert.InDelta(t, 5, took.Seconds(), 0.6)
	assert.Less(t, len(fake.Timeouts), 1000)
}

func TestReadsAreShortEnoughToCancel(t *testing.T) {
	t.Parallel()

	fake := &cuttertest.Fake{}

	_, _, _ = query(t, fake)

	for _, timeout := range fake.Timeouts {
		assert.LessOrEqual(t, timeout, 250*time.Millisecond)
		assert.Positive(t, timeout)
	}
}

func TestCancel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		fake := cuttertest.Ready()
		fake.Answers = fake.Answers[:1]

		time.AfterFunc(2*time.Second, cancel)

		start := time.Now()
		_, err := cutter.Query(ctx, fake)

		require.ErrorIs(t, err, context.Canceled)
		assert.LessOrEqual(t, time.Since(start), 2250*time.Millisecond)
		assert.Len(t, fake.Sent, 2)
	})
}

func TestCanceledBeforeTheStart(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		fake := cuttertest.Ready()
		_, err := cutter.Query(ctx, fake)

		require.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, fake.Sent)
	})
}

func TestDisconnect(t *testing.T) {
	t.Parallel()

	errGone := errors.New("gone")

	t.Run("while reading", func(t *testing.T) {
		t.Parallel()

		fake := cuttertest.Ready()
		fake.Answers[1] = cuttertest.Answer{Reads: []cuttertest.Read{{Data: "CAM"}, {Err: errGone}}}

		got, _, err := query(t, fake)

		require.ErrorIs(t, err, errGone)
		require.ErrorContains(t, err, "firmware query")
		assert.Equal(t, "ready", got.Status.Value)
		assert.Nil(t, got.Firmware)
		assert.Equal(t, "CAM", string(got.Exchanges[1].Received))
	})

	t.Run("while writing", func(t *testing.T) {
		t.Parallel()

		fake := cuttertest.Ready()
		fake.Answers[3] = cuttertest.Answer{WriteErr: errGone}

		got, _, err := query(t, fake)

		require.ErrorIs(t, err, errGone)
		require.ErrorContains(t, err, "tools query")
		assert.Len(t, fake.Sent, 4)
		assert.NotNil(t, got.Firmware)
	})

	t.Run("before the first query", func(t *testing.T) {
		t.Parallel()

		_, _, err := query(t, &cuttertest.Fake{Input: []cuttertest.Read{{Err: errGone}}})

		require.ErrorIs(t, err, errGone)
		require.ErrorContains(t, err, "first status query")
	})
}

func TestInputBeforeADisconnectIsKept(t *testing.T) {
	t.Parallel()

	errGone := errors.New("gone")

	got, _, err := query(t, &cuttertest.Fake{Input: []cuttertest.Read{{Data: "CAM", Err: errGone}}})

	require.ErrorIs(t, err, errGone)
	assert.Equal(t, []cutter.Exchange{{Query: "discarded input", Received: []byte("CAM")}}, got.Exchanges)
}

func TestReplyLongerThanOneRead(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("A", 2000)
	fake := cuttertest.Ready()
	fake.Answers[1] = cuttertest.Reply(long + "\x03")

	got, _, err := query(t, fake)

	require.NoError(t, err)
	assert.Equal(t, long, got.Firmware.Value)
}

func TestExchanges(t *testing.T) {
	t.Parallel()

	got, _, err := query(t, cuttertest.Ready())

	require.NoError(t, err)
	assert.Equal(t, []cutter.Exchange{
		{Query: "first status query", Sent: []byte("\x1b\x05"), Received: []byte("0\x03")},
		{Query: "firmware query", Sent: []byte("FG\x03"), Received: []byte("CAMEO 4 PRO V5.05    \x03")},
		{Query: "second status query", Sent: []byte("\x1b\x05"), Received: []byte("0\x03")},
		{Query: "tools query", Sent: []byte("\x1b\x15"), Received: []byte(" 2, 0\x03")},
	}, got.Exchanges)
}

// received is everything that came back from the cutter.
func received(report cutter.Report) string {
	var all strings.Builder
	for _, exchange := range report.Exchanges {
		all.Write(exchange.Received)
	}

	return all.String()
}

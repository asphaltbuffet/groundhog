// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"

	"github.com/asphaltbuffet/groundhog/internal/cutter/cuttertest"
	"github.com/asphaltbuffet/groundhog/internal/firmware"
)

const unverifiedRemark = "warning: Jobs need --ignore-firmware-check, because this firmware isn't verified.\n"

// cutterWith is a ready cutter that gives the text as its firmware.
func cutterWith(text string) *fakeHost {
	fake := cuttertest.Ready()
	fake.Answers[1] = cuttertest.Reply(text + "\x03")

	return hostWith(fake)
}

func TestStatusUnverifiedFirmware(t *testing.T) {
	t.Parallel()

	got := runWithRecord(t, cutterWith("CAMEO 4 PRO V1.20    "), firmware.Record{}, "status")

	assert.Equal(t, 0, got.Code)
	assert.Empty(t, got.Stderr)
	assert.Equal(t, `Cameo 4 Pro   USB 0b4d:1139
Status        ready
Firmware      CAMEO 4 PRO V1.20
Tool 1        AutoBlade
Tool 2        empty

`+unverifiedRemark, got.Stdout)
}

// These use the built-in facts. No version is verified yet: V1.20 has to pass the procedure first,
// see https://github.com/asphaltbuffet/groundhog/issues/61.
func TestStatusBuiltInFirmwareFacts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		text  string
		newer string // empty if there should be no remark about a newer version
	}{
		{"older in the first line", "CAMEO 4 PRO V1.18    ", "V1.20"},
		{"older in the fifth line", "CAMEO 4 PRO V5.04    ", "V5.05"},
		{"compared as numbers", "CAMEO 4 PRO V1.9", "V1.20"},
		{"newest in the first line", "CAMEO 4 PRO V1.20    ", ""},
		{"newest in the fifth line", "CAMEO 4 PRO V5.05    ", ""},
		{"newer than listed", "CAMEO 4 PRO V1.21", ""},
		{"unlisted line", "CAMEO 4 PRO V2.00", ""},
		{"other model", "CAMEO 4 V1.18", ""},
		{"more text", "CAMEO 4 PRO V1.18 B", ""},
		{"no version", "CAMEO 4 PRO", ""},
		{"huge number", "CAMEO 4 PRO V1.99999999999999999999", ""},
		{"unreadable", "CAMEO 4 PRO V1.18\x00", ""},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			want := "\n" + unverifiedRemark
			if tt.newer != "" {
				want += "warning: Silhouette lists a newer version, " + tt.newer + ", as of 2026-12-25:\n" +
					"https://www.silhouetteamerica.com/software/release-notes/id/29\n"
			}

			got := runWithRecord(t, cutterWith(tt.text), firmware.BuiltIn(), "status")

			assert.Equal(t, 0, got.Code)
			assert.Empty(t, got.Stderr)
			assert.NotContains(t, got.Stdout, "up to date")

			_, remarks, _ := strings.Cut(got.Stdout, "Tool 2        empty\n")
			assert.Equal(t, want, remarks)
		})
	}
}

func TestStatusOlderFirmwareJSON(t *testing.T) {
	t.Parallel()

	got := runWithRecord(t, cutterWith("CAMEO 4 PRO V1.18    "), firmware.BuiltIn(), "status --json")

	assert.Equal(t, 0, got.Code)
	assert.JSONEq(t, `{
		"model": "Cameo 4 Pro",
		"usb_id": "0b4d:1139",
		"status": {"value": "ready", "raw": "0"},
		"firmware": {
			"value": "CAMEO 4 PRO V1.18", "raw": "CAMEO 4 PRO V1.18    ",
			"verified": false,
			"newer_listed": {
				"version": "V1.20",
				"checked": "2026-12-25",
				"page": "https://www.silhouetteamerica.com/software/release-notes/id/29"
			}
		},
		"tools": [
			{"holder": 1, "value": "AutoBlade", "raw": "2"},
			{"holder": 2, "value": "empty", "raw": "0"}
		],
		"warnings": [
			"Jobs need --ignore-firmware-check, because this firmware isn't verified.",
			"Silhouette lists a newer version, V1.20, as of 2026-12-25:\nhttps://www.silhouetteamerica.com/software/release-notes/id/29"
		]
	}`, got.Stdout)
}

func TestStatusWarningColors(t *testing.T) {
	t.Parallel()

	got := runWithRecord(t, cutterWith("CAMEO 4 PRO V1.20"), firmware.Record{}, "status", sealeyetest.Marked())

	assert.Contains(t, got.Stdout, "«warning:warning:» Jobs need")
}

func TestStatusWarningsComeBeforeExchanges(t *testing.T) {
	t.Parallel()

	got := runWithRecord(t, cutterWith("CAMEO 4 PRO V1.20"), firmware.Record{}, "status --verbose")

	assert.Contains(t, got.Stdout, "\n\n"+unverifiedRemark+"\nfirst status query\n")
}

// Being verified and being the newest are separate facts.
func TestStatusOlderVerifiedFirmware(t *testing.T) {
	t.Parallel()

	record := firmware.BuiltIn()
	record.Verified = []firmware.Verified{{Text: "CAMEO 4 PRO V1.18", Evidence: "https://example.com/1.18"}}

	got := runWithRecord(t, cutterWith("CAMEO 4 PRO V1.18    "), record, "status")

	assert.Equal(t, 0, got.Code)
	assert.NotContains(t, got.Stdout, "--ignore-firmware-check")
	assert.Contains(t, got.Stdout, "\n\nwarning: Silhouette lists a newer version, V1.20, as of 2026-12-25:\n")
}

// The whole text has to match, so a verified version says nothing about another model.
func TestStatusVerifiedFirmwareMatchesWholeText(t *testing.T) {
	t.Parallel()

	for text, verified := range map[string]bool{
		"CAMEO 4 PRO V1.20":        true,
		"  CAMEO 4 PRO V1.20     ": true,
		"CAMEO 4 V1.20":            false,
		"V1.20":                    false,
		"cameo 4 pro v1.20":        false,
		"CAMEO 4 PRO V1.20 B":      false,
		"CAMEO 4 PRO V1.20\x00":    false,
	} {
		got := run(t, cutterWith(text), "status")

		assert.Equal(t, 0, got.Code)
		assert.Equal(t, !verified, strings.Contains(got.Stdout, unverifiedRemark), "%q", text)
	}
}

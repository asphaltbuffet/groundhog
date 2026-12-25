// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/asphaltbuffet/groundhog/cmd"
)

const rule = `SUBSYSTEM=="usb", ENV{DEVTYPE}=="usb_device", ATTR{idVendor}=="0b4d", ATTR{idProduct}=="1139", ` +
	`MODE="0660", GROUP="lp", TAG+="uaccess"`

// The output can be saved as it is, so everything but the rule must be a comment.
func TestUdevRule(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, cmd.NewApp(), "udev-rule")

	require.Equal(t, 0, got.Code)
	assert.Contains(t, got.Stdout, "70-groundhog.rules")
	assert.Contains(t, got.Stdout, "SSH")
	assert.Contains(t, got.Stdout, "group lp")

	var rules []string

	for line := range strings.Lines(got.Stdout) {
		if !strings.HasPrefix(line, "#") {
			rules = append(rules, line)
		}
	}

	assert.Equal(t, []string{rule + "\n"}, rules)
}

func TestUdevRuleForNixOS(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, cmd.NewApp(), "udev-rule --nixos")

	require.Equal(t, 0, got.Code)
	assert.Contains(t, got.Stdout, "services.udev.packages")
	assert.Contains(t, got.Stdout, "/70-groundhog.rules")
	assert.Contains(t, got.Stdout, rule)
	assert.Contains(t, got.Stdout, "SSH")
	assert.NotContains(t, got.Stdout, "extraRules")
}

func TestUdevRuleJSON(t *testing.T) {
	t.Parallel()

	for line, wantNixOS := range map[string]bool{"udev-rule --json": false, "udev-rule --nixos --json": true} {
		got := sealeyetest.Run(t, cmd.NewApp(), line)

		var result map[string]string

		require.NoError(t, json.Unmarshal([]byte(got.Stdout), &result))
		assert.Equal(t, "70-groundhog.rules", result["file"])
		assert.Equal(t, rule, result["rule"])
		assert.Contains(t, result["note"], "SSH")
		assert.Equal(t, wantNixOS, result["nixos"] != "")
	}
}

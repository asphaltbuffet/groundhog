// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"fmt"
	"io"

	"github.com/asphaltbuffet/sealeye"
)

const (
	// udevRuleFile must sort before systemd's 73-seat-late.rules, which acts on the uaccess tag.
	udevRuleFile = "70-groundhog.rules"

	udevRule = `SUBSYSTEM=="usb", ENV{DEVTYPE}=="usb_device", ATTR{idVendor}=="0b4d", ATTR{idProduct}=="1139", ` +
		`MODE="0660", GROUP="lp", TAG+="uaccess"`

	udevRuleNote = "The rule covers whoever is logged in at this computer. SSH users must be in group lp."

	udevRuleText = `# Lets groundhog use a Cameo 4 Pro without root.
# ` + udevRuleNote + `
# Save this as /etc/udev/rules.d/` + udevRuleFile + ` and keep the name: the rule must come before
# 73-seat-late.rules. Then run 'sudo udevadm control --reload' and reconnect the cutter.
` + udevRule + "\n"

	// services.udev.extraRules would put the rule in 99-local.rules, which is too late.
	udevRuleNixOS = `# Lets groundhog use a Cameo 4 Pro without root. Import this module, rebuild, and reconnect the cutter.
# ` + udevRuleNote + `
{pkgs, ...}: {
  services.udev.packages = [
    (pkgs.writeTextDir "etc/udev/rules.d/` + udevRuleFile + `" ''
      ` + udevRule + `
    '')
  ];
}
`
)

type udevRuleInput struct {
	NixOS bool
}

// UdevRuleResult is a udev rule that lets users open the cutter.
type UdevRuleResult struct {
	File  string `json:"file"`
	Rule  string `json:"rule"`
	Note  string `json:"note"`
	NixOS string `json:"nixos,omitempty"` // a NixOS module that installs the rule
}

// WriteText prints the NixOS module if there is one, and otherwise a rules file.
func (r UdevRuleResult) WriteText(w io.Writer) error {
	text := udevRuleText
	if r.NixOS != "" {
		text = r.NixOS
	}

	if _, err := io.WriteString(w, text); err != nil {
		return fmt.Errorf("printing the udev rule: %w", err)
	}

	return nil
}

func newUdevRuleCommand() sealeye.CommandOrGroup {
	return &sealeye.Command[udevRuleInput, UdevRuleResult]{
		Name:  "udev-rule",
		Short: "print the udev rule that lets you use the cutter without root",
		Long: `print the udev rule that lets you use the cutter without root

This only prints the rule. The output says where to save it.`,
		Examples: []string{"udev-rule", "udev-rule --nixos"},
		Input: func(b *sealeye.Binder, in *udevRuleInput) {
			b.Flag(&in.NixOS, "nixos", "", "print a NixOS module that installs the rule")
		},
		Run: func(_ context.Context, _ *sealeye.IO, in udevRuleInput) (UdevRuleResult, error) {
			result := UdevRuleResult{File: udevRuleFile, Rule: udevRule, Note: udevRuleNote}
			if in.NixOS {
				result.NixOS = udevRuleNixOS
			}

			return result, nil
		},
	}
}

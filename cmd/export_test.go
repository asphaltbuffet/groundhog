// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/firmware"
)

// NewAppWith returns the program with replacements for the computer's USB system and the built-in
// facts about firmware.
func NewAppWith(host usbHost, record firmware.Record) *sealeye.App {
	return newApp(host, record)
}

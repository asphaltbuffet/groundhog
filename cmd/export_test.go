// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import "github.com/asphaltbuffet/sealeye"

// NewAppWith returns the program with a replacement for the computer's USB system.
func NewAppWith(host usbHost) *sealeye.App {
	return newApp(host)
}

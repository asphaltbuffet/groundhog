// SPDX-License-Identifier: GPL-3.0-or-later

// Package main is the entry point for the CLI.
package main

import (
	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/cmd"
)

func main() {
	sealeye.Main(cmd.NewApp())
}

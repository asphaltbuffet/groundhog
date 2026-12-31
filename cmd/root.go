// SPDX-License-Identifier: GPL-3.0-or-later

// Package cmd contains all CLI commands used by the application.
package cmd

import (
	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/charmui"

	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/firmware"
	"github.com/asphaltbuffet/groundhog/internal/usb"
)

// NewApp returns the groundhog command-line program.
func NewApp() *sealeye.App {
	return newApp(systemHost{usb.System()}, firmware.BuiltIn())
}

// usbHost is a computer that cutters may be connected to.
type usbHost interface {
	Devices(vendor uint16) ([]usb.Device, error)
	Open(d usb.Device) (cutter.Transport, error)
}

// systemHost is the computer that groundhog runs on.
type systemHost struct{ usb.Host }

func (h systemHost) Open(d usb.Device) (cutter.Transport, error) {
	conn, err := h.Host.Open(d)
	if err != nil {
		return nil, err // a nil *usb.Conn would not be a nil Transport
	}

	return conn, nil
}

func newApp(host usbHost, record firmware.Record) *sealeye.App {
	return &sealeye.App{
		UI:    charmui.New(),
		Name:  "groundhog",
		Short: "groundhog communicates with Silhouette cutters",
		Commands: sealeye.Commands{
			newStatusCommand(host, record),
			newPresetsCommand(),
			newDrawCommand(jobRunner{host: host, record: record}),
			newTestCommand(jobRunner{host: host, record: record}),
			newCalibrateCommand(jobRunner{host: host, record: record}),
			newUdevRuleCommand(),
		},
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/firmware"
	"github.com/asphaltbuffet/groundhog/internal/usb"
)

// The USB ID alone decides whether a cutter is supported.
const (
	vendorSilhouette  = 0x0b4d
	productCameo4Pro  = 0x1139
	modelCameo4Pro    = "Cameo 4 Pro"
	unavailablePaused = "unavailable while paused"
	notRead           = "not read"
)

type statusInput struct {
	Verbose bool
}

func newStatusCommand(host usbHost, record firmware.Record) sealeye.CommandOrGroup {
	return &sealeye.Command[statusInput, StatusResult]{
		Name:  "status",
		Short: "show the cutter's status, firmware and tools",
		Long: `show the cutter's status, firmware and tools

This finds a Cameo 4 Pro that is connected by USB and asks it about itself.
Nothing moves and no setting changes.`,
		Examples: []string{"status", "status --json", "status --verbose"},
		Input: func(b *sealeye.Binder, in *statusInput) {
			b.Flag(&in.Verbose, "verbose", "", "also show every query and reply as it was sent")
		},
		Run: func(ctx context.Context, streams *sealeye.IO, in statusInput) (StatusResult, error) {
			return runStatus(ctx, streams, host, record, in)
		},
	}
}

func runStatus(
	ctx context.Context, streams *sealeye.IO, host usbHost, record firmware.Record, in statusInput,
) (StatusResult, error) {
	var result StatusResult

	err := withCutter(streams, host, func(device usb.Device, conn cutter.Transport) error {
		report, err := cutter.Query(ctx, conn)
		result = newStatusResult(device, report, record, in.Verbose)

		return sealeye.KeepResult(err)
	})

	return result, err
}

// withCutter opens the only supported cutter, and closes it again after use.
func withCutter(
	streams *sealeye.IO, host usbHost, use func(device usb.Device, conn cutter.Transport) error,
) error {
	device, err := findCutter(host)
	if err != nil {
		return err
	}

	conn, err := host.Open(device)
	if err != nil {
		return adviseOpen(err)
	}

	err = use(device, conn)

	if closeErr := conn.Close(); closeErr != nil {
		streams.Warn("could not give the cutter back to the system: %v", closeErr)
	}

	return err
}

// findCutter returns the only supported cutter. It sends nothing to any device.
func findCutter(host usbHost) (usb.Device, error) {
	devices, err := host.Devices(vendorSilhouette)
	if err != nil {
		return usb.Device{}, err
	}

	var cutters []usb.Device

	var others, locations []string

	for _, d := range devices {
		if d.Product == productCameo4Pro {
			cutters = append(cutters, d)
			locations = append(locations, d.Location())
		} else {
			others = append(others, d.ID())
		}
	}

	switch {
	case len(cutters) == 1:
		return cutters[0], nil
	case len(cutters) > 1:
		return usb.Device{}, fmt.Errorf(
			"found %d %s cutters (%s); connect only one",
			len(cutters), modelCameo4Pro, strings.Join(locations, ", "),
		)
	case len(others) > 0:
		return usb.Device{}, fmt.Errorf(
			"found Silhouette device %s, which is not supported; groundhog only supports the %s",
			strings.Join(others, ", "), modelCameo4Pro,
		)
	default:
		return usb.Device{}, errors.New(
			"no cutter found; check that it is switched on and that its USB cable is connected",
		)
	}
}

// adviseOpen adds what the user can do about a cutter that can't be opened.
func adviseOpen(err error) error {
	switch {
	case errors.Is(err, usb.ErrPermission):
		return fmt.Errorf("%w; 'groundhog udev-rule' prints a rule that gives you access", err)
	case errors.Is(err, usb.ErrBusy):
		return fmt.Errorf("%w; close other cutter software, or remove a CUPS queue for the cutter", err)
	default:
		return err
	}
}

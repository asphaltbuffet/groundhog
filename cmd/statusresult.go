// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/cutter"
	"github.com/asphaltbuffet/groundhog/internal/firmware"
	"github.com/asphaltbuffet/groundhog/internal/usb"
)

// holders is how many tool holders a Cameo 4 Pro has.
const holders = 2

// StatusResult is what a cutter said about itself.
type StatusResult struct {
	Model     string           `json:"model"`
	USBID     string           `json:"usb_id"`
	Status    Fact             `json:"status"`
	Firmware  Firmware         `json:"firmware"`
	Tools     []Tool           `json:"tools"`
	Warnings  sealeye.Warnings `json:"warnings"`            // remarks about the firmware
	Exchanges []Exchange       `json:"exchanges,omitempty"` // only if the user asked for them
}

// Fact is one value that the cutter gave.
type Fact struct {
	Value string `json:"value"` // or why there is none

	// Raw is the part of the reply that the value comes from, escaped as in a Go string. It is nil
	// if the value wasn't read.
	Raw *string `json:"raw"`
}

// Firmware is what the cutter runs, and what groundhog knows about it.
type Firmware struct {
	Fact

	// Verified is nil if the firmware wasn't read. Jobs need --ignore-firmware-check if it is false.
	Verified *bool `json:"verified"`

	// NewerListed is nil if no newer version is known, which doesn't mean that there is none.
	NewerListed *ListedFirmware `json:"newer_listed"`
}

// ListedFirmware is a version that Silhouette's page listed on the day it was checked.
type ListedFirmware struct {
	Version string `json:"version"`
	Checked string `json:"checked"`
	Page    string `json:"page"`
}

// Tool is what a tool holder contains.
type Tool struct {
	Fact

	Holder int `json:"holder"`
}

// Exchange is a query and its reply.
type Exchange struct {
	Query    string `json:"query"`
	Sent     Data   `json:"sent"`
	Received Data   `json:"received"`
}

// Data is bytes in two readable forms.
type Data struct {
	Hex  string `json:"hex"`
	Text string `json:"text"` // escaped as in a Go string
}

func newStatusResult(device usb.Device, report cutter.Report, record firmware.Record, verbose bool) StatusResult {
	missing := notRead
	if report.Paused() {
		missing = unavailablePaused
	}

	result := StatusResult{
		Model:    modelCameo4Pro,
		USBID:    device.ID(),
		Status:   newFact(report.Status, missing),
		Firmware: newFirmware(report.Firmware, missing, record),
		Tools:    newTools(report.Tools, missing),
	}

	result.Warnings = result.Firmware.remarks()

	if verbose {
		for _, e := range report.Exchanges {
			result.Exchanges = append(result.Exchanges, Exchange{
				Query: e.Query, Sent: newData(e.Sent), Received: newData(e.Received),
			})
		}
	}

	return result
}

// newTools describes what is in each holder, or says why that is missing.
func newTools(readings []cutter.Reading, missing string) []Tool {
	tools := make([]Tool, 0, holders)

	for i := range holders {
		var reading *cutter.Reading
		if i < len(readings) {
			reading = &readings[i]
		}

		tools = append(tools, Tool{Holder: i + 1, Fact: newFact(reading, missing)})
	}

	return tools
}

// newFact describes a reading, or says why it is missing.
func newFact(reading *cutter.Reading, missing string) Fact {
	if reading == nil {
		return Fact{Value: missing}
	}

	return Fact{Value: reading.Value, Raw: new(escape(reading.Raw))}
}

func newFirmware(reading *cutter.Reading, missing string, record firmware.Record) Firmware {
	result := Firmware{Fact: newFact(reading, missing)}
	if reading == nil {
		return result
	}

	result.Verified = new(record.IsVerified(reading.Value))

	if newer := record.Listed.NewerThan(reading.Value); newer != "" {
		result.NewerListed = &ListedFirmware{
			Version: newer, Checked: record.Listed.Checked, Page: record.Listed.Page,
		}
	}

	return result
}

func newData(data []byte) Data {
	return Data{Hex: fmt.Sprintf("% x", data), Text: escape(string(data))}
}

// escape makes a reply safe to print: control characters could change the user's terminal.
func escape(raw string) string {
	quoted := strconv.QuoteToASCII(raw)

	return quoted[1 : len(quoted)-1]
}

// WriteText prints a line for each fact, then the warnings, and then the exchanges.
func (r StatusResult) WriteText(w io.Writer) error {
	paint := sealeye.Paint(w)

	var text strings.Builder

	line := func(label, value string) { fmt.Fprintf(&text, "%-14s%s\n", label, value) }

	line(r.Model, "USB "+r.USBID)
	line("Status", paint(statusRole(r.Status), r.Status.text()))
	line("Firmware", r.Firmware.text())

	for _, tool := range r.Tools {
		value := tool.text()
		if tool.Value == cutter.SensorError {
			value = paint(sealeye.RoleError, value)
		}

		line(fmt.Sprintf("Tool %d", tool.Holder), value)
	}

	if len(r.Warnings) > 0 {
		text.WriteString("\n")
	}

	// The warnings are styled for w, so they are printed to it between the rest.
	_, err := io.WriteString(w, text.String())
	if err == nil {
		err = r.Warnings.Print(w)
	}

	var exchanges strings.Builder

	for i, e := range r.Exchanges {
		if i == 0 {
			exchanges.WriteString("\n")
		}

		fmt.Fprintf(&exchanges, "%s\n  sent      %s\n  received  %s\n", e.Query, e.Sent.text(), e.Received.text())
	}

	if err == nil {
		_, err = io.WriteString(w, exchanges.String())
	}

	if err != nil {
		return fmt.Errorf("printing the status: %w", err)
	}

	return nil
}

func statusRole(status Fact) sealeye.Role {
	if status.Value == cutter.Ready {
		return sealeye.RoleGood
	}

	return sealeye.RoleWarning
}

// text is the value, with the reply itself if groundhog doesn't know what it means.
func (f Fact) text() string {
	if f.Value == cutter.Unknown && f.Raw != nil {
		return fmt.Sprintf(`%s (raw "%s")`, f.Value, *f.Raw)
	}

	return f.Value
}

// remarks are what the user should know about the firmware. Firmware that wasn't read has none.
func (f Firmware) remarks() []string {
	var remarks []string

	if f.Verified != nil && !*f.Verified {
		remarks = append(remarks, "Jobs need --ignore-firmware-check, because this firmware isn't verified.")
	}

	if newer := f.NewerListed; newer != nil {
		remarks = append(remarks, fmt.Sprintf(
			"Silhouette lists a newer version, %s, as of %s:\n%s", newer.Version, newer.Checked, newer.Page,
		))
	}

	return remarks
}

func (d Data) text() string {
	if d.Hex == "" {
		return "nothing"
	}

	return fmt.Sprintf(`%s  "%s"`, d.Hex, d.Text)
}

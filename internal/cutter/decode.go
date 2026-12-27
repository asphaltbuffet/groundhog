// SPDX-License-Identifier: GPL-3.0-or-later

package cutter

import (
	"regexp"
	"strings"
)

// The values that callers may want to tell apart.
const (
	Ready       = "ready"
	Busy        = "busy"
	NoMedia     = "no media loaded"
	Paused      = "paused"
	Canceling   = "canceling"
	Empty       = "empty" // nothing is in the tool holder
	SensorError = "sensor error"
	Unknown     = "unknown" // the reply isn't one that groundhog knows
)

// Reading is one fact from a reply.
type Reading struct {
	Value string // what the reply means, in printable ASCII
	Raw   string // the part of the reply it comes from, exactly as received
}

// decodeStatus accepts only an exact digit, so that nothing else can pass for ready.
func decodeStatus(reply string) Reading {
	value := Unknown

	switch reply {
	case "0":
		value = Ready
	case "1":
		value = Busy
	case "2":
		value = NoMedia
	case "3":
		value = Paused
	case "4":
		value = Canceling
	case "5":
		value = "rejected"
	}

	return Reading{Value: value, Raw: reply}
}

// decodeFirmware shows the text without its padding, unless it holds more than printable ASCII.
func decodeFirmware(reply string) Reading {
	value := strings.Trim(reply, " ")
	if value == "" || strings.ContainsFunc(value, unprintable) {
		value = Unknown
	}

	return Reading{Value: value, Raw: reply}
}

func unprintable(r rune) bool {
	return r < ' ' || r > '~'
}

// decodeTools reads the codes of both holders. If the reply doesn't have the expected form, nothing
// says which part belongs to which holder, so both are unknown and hold the whole reply.
func decodeTools(reply string) []Reading {
	codes := regexp.MustCompile(`^ ([0-9]+), ([0-9]+)$`).FindStringSubmatch(reply)
	if codes == nil {
		return []Reading{{Value: Unknown, Raw: reply}, {Value: Unknown, Raw: reply}}
	}

	return []Reading{decodeTool(codes[1]), decodeTool(codes[2])}
}

func decodeTool(code string) Reading {
	value := Unknown

	switch code {
	case "0":
		value = Empty
	case "1":
		value = "ratchet blade"
	case "2":
		value = "AutoBlade"
	case "3":
		value = "deep-cut blade"
	case "4":
		value = "kraft blade"
	case "5":
		value = "rotary blade"
	case "6":
		value = "punch tool"
	case "7":
		value = "sketch pen"
	case "8":
		value = "foil tool"
	case "255":
		value = SensorError
	}

	return Reading{Value: value, Raw: code}
}

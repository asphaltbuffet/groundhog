// SPDX-License-Identifier: GPL-3.0-or-later

// Package firmware holds what groundhog knows about the firmware of the Cameo 4 Pro. The facts are
// built in, and updated by hand with groundhog releases.
package firmware

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Record is a set of facts about firmware versions. Being verified and being the newest have
// nothing to do with each other.
type Record struct {
	Verified []Verified
	Listed   Listed
}

// Verified is a version that completed the whole verification procedure.
type Verified struct {
	Text     string // everything the cutter reports, without padding: "CAMEO 4 PRO V1.20"
	Evidence string // a link to the issue with the results
}

// Listed is what Silhouette's page said when somebody last looked at it.
type Listed struct {
	Page    string
	Checked string   // the date, such as 2026-12-25
	Newest  []string // one for each major number, such as V1.20
}

// BuiltIn returns the facts that this release of groundhog knows.
func BuiltIn() Record {
	return Record{
		// V1.20 must not be here in a published release until it completes the procedure.
		// See https://github.com/asphaltbuffet/groundhog/issues/61.
		Verified: nil,
		Listed: Listed{
			Page:    "https://www.silhouetteamerica.com/software/release-notes/id/29",
			Checked: "2026-12-25",
			Newest:  []string{"V1.20", "V5.05"},
		},
	}
}

// IsVerified reports whether the firmware with this text, without padding, is verified.
func (r Record) IsVerified(text string) bool {
	return slices.ContainsFunc(r.Verified, func(v Verified) bool { return v.Text == text })
}

// NewerThan returns the newest listed version if the firmware with this text is older, or else "".
// Major numbers are separate lines of firmware, not older and newer ones, so it never compares
// those. The listed versions are for a Cameo 4 Pro, so text in any other form isn't compared.
func (l Listed) NewerThan(text string) string {
	number, ok := strings.CutPrefix(text, "CAMEO 4 PRO ")
	if !ok {
		return ""
	}

	installed, ok := parseVersion(number)
	if !ok {
		return ""
	}

	for _, newest := range l.Newest {
		listed, valid := parseVersion(newest)
		if valid && listed.major == installed.major && listed.minor > installed.minor {
			return newest
		}
	}

	return ""
}

type version struct{ major, minor int }

// parseVersion reads a version such as V1.20.
func parseVersion(text string) (version, bool) {
	numbers := regexp.MustCompile(`^V([0-9]+)\.([0-9]+)$`).FindStringSubmatch(text)
	if numbers == nil {
		return version{}, false
	}

	major, errMajor := strconv.Atoi(numbers[1])
	minor, errMinor := strconv.Atoi(numbers[2])

	return version{major, minor}, errMajor == nil && errMinor == nil
}

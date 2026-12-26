// SPDX-License-Identifier: GPL-3.0-or-later

// Package artwork reads artwork files. Only this package knows the library that reads them, and it does no
// input or output. Lengths are in millimeters.
package artwork

import "github.com/asphaltbuffet/groundhog/internal/job"

// Artwork is what a file holds that a tool can follow, and what is wrong with the rest of it.
type Artwork struct {
	// Shapes are the outlines of everything visible, where they are on the page. Curves are straight lines
	// within 0.02 mm of them.
	Shapes []job.Shape

	// Problems are what can't be reproduced, each with its fix. No job may use artwork that has any.
	Problems []string

	// Warnings are what the user should know before using the artwork.
	Warnings []string
}

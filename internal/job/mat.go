// SPDX-License-Identifier: GPL-3.0-or-later

package job

import "fmt"

// Mat is a mat that groundhog can use, with the size of its cutting area.
type Mat struct {
	Name          string
	Code          int // the cutter's number for it
	Width, Height float64
}

// FindMat returns the mat with the given name. A mat is supported once a job near its far edges
// has worked on a real cutter.
func FindMat(name string) (Mat, error) {
	const (
		side = 304.8 // 12 inches
		only = "groundhog only supports 12x12"
	)

	switch name {
	case "12x12":
		return Mat{Name: name, Code: 1, Width: side, Height: side}, nil
	case "12x24", "24x24":
		return Mat{}, fmt.Errorf("the mat %q isn't supported yet; %s", name, only)
	case "none":
		return Mat{}, fmt.Errorf("jobs without a mat aren't supported yet; %s", only)
	default:
		return Mat{}, fmt.Errorf("there is no mat %q; %s", name, only)
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/asphaltbuffet/sealeye"

	"github.com/asphaltbuffet/groundhog/internal/job"
)

// pictureHelp is part of the help of every command that takes --picture.
const pictureHelp = `--picture saves an SVG of the mat's cutting area with the job on it, at real size, with or without --dry-run.`

// jobPicture returns an SVG at real size that shows where the job's shapes go on the mat's cutting area,
// with a legend of the passes below it. Shapes that no pass selects are faint gray. One unit of the SVG is a millimeter.
func jobPicture(j job.Job) string {
	const (
		legendRow    = 8.0 // the height of one pass's line in the legend
		swatchDown   = 2.0 // from the top of that line to the top of the color's rectangle
		textDown     = 6.0 // and to the baseline of the text
		firstHue     = 210 // blue
		hueStep      = 137 // the golden angle, which keeps the hues of neighboring passes far apart
		fullCircle   = 360
		leftOutColor = "#ddd" // faint gray
	)

	var shapes, legend strings.Builder

	group := func(color string, outlines []job.Shape) {
		fmt.Fprintf(&shapes, "<g fill=\"none\" stroke=\"%s\" stroke-width=\"0.3\">\n", color)

		for _, shape := range outlines {
			points := make([]string, 0, len(shape))
			for _, p := range shape {
				points = append(points, decimal(roundLength(p.X))+","+decimal(roundLength(p.Y)))
			}

			fmt.Fprintf(&shapes, "<polyline points=\"%s\"/>\n", strings.Join(points, " "))
		}

		shapes.WriteString("</g>\n")
	}

	// Drawn first, so that what the tool follows is on top.
	if len(j.LeftOut) > 0 {
		group(leftOutColor, j.LeftOut)
	}

	for i, pass := range j.Passes {
		color := fmt.Sprintf("hsl(%d, 80%%, 40%%)", (firstHue+i*hueStep)%fullCircle)

		group(color, pass.Shapes)

		top := j.Mat.Height + float64(i)*legendRow
		fmt.Fprintf(&legend, "<rect x=\"2\" y=\"%s\" width=\"8\" height=\"4\" fill=\"%s\"/>\n",
			decimal(roundLength(top+swatchDown)), color)
		fmt.Fprintf(&legend, "<text x=\"13\" y=\"%s\" font-family=\"sans-serif\" font-size=\"5\">",
			decimal(roundLength(top+textDown)))
		fmt.Fprintf(&legend, "Pass %d: %s (%s)</text>\n", i+1, pass.Preset, pass.Tool.Name)
	}

	width := decimal(j.Mat.Width)
	height := decimal(roundLength(j.Mat.Height + float64(len(j.Passes))*legendRow))

	return fmt.Sprintf(
		"<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%smm\" height=\"%smm\" viewBox=\"0 0 %s %s\">\n"+
			"<rect width=\"%s\" height=\"%s\" fill=\"white\" stroke=\"black\" stroke-width=\"0.5\"/>\n"+
			"%s%s</svg>\n",
		width, height, width, height, width, decimal(j.Mat.Height), shapes.String(), legend.String(),
	)
}

// savePicture writes the picture of a job to a file, replacing what is there.
func savePicture(files sealeye.Files, path string, j job.Job) error {
	const perm = 0o644

	file, err := files.Create(path, perm)
	if err == nil {
		_, err = file.Write([]byte(jobPicture(j)))
		err = errors.Join(err, file.Close())
	}

	if err != nil {
		return fmt.Errorf("saving the picture: %w", err)
	}

	return nil
}

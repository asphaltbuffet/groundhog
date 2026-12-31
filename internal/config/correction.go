// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/asphaltbuffet/groundhog/internal/job"
)

// CorrectionPath is the file that holds the scale correction, beside the main config.
func (c Config) CorrectionPath() string {
	return filepath.Join(filepath.Dir(c.Path), "calibration.toml")
}

// LoadCorrection reads the scale correction. A missing file is no correction.
func (c Config) LoadCorrection(files Files) (job.Correction, error) {
	path := c.CorrectionPath()

	text, err := readFile(files, path)
	if errors.Is(err, fs.ErrNotExist) {
		return job.Correction{}, nil
	}

	if err != nil {
		return job.Correction{}, fmt.Errorf("reading the correction: %w", err)
	}

	// The last thing written is a newline, so without one the file may be cut short, and a factor with it.
	if !strings.HasSuffix(text, "\n") {
		return job.Correction{}, fmt.Errorf(
			"%s: the file doesn't end with a newline, so it may be cut short; fix it, or run 'groundhog calibrate' again",
			path,
		)
	}

	t, err := parse(text)
	if err != nil {
		return job.Correction{}, fmt.Errorf("%s: %w", path, err)
	}

	correction := job.Correction{Across: t.factor("across"), Down: t.factor("down")}

	if problems := t.finish(); len(problems) > 0 {
		return job.Correction{}, fmt.Errorf(
			"%s: %s; fix it, or run 'groundhog calibrate' again", path, strings.Join(problems, "; "),
		)
	}

	return correction, nil
}

// CorrectionText is what the correction file holds.
func CorrectionText(c job.Correction) string {
	number := func(factor float64) string {
		text := strconv.FormatFloat(factor, 'f', -1, 64)
		if !strings.Contains(text, ".") {
			text += ".0" // or TOML would take it for a whole number
		}

		return text
	}

	c = c.Factors()

	return fmt.Sprintf("across = %s\ndown = %s\n", number(c.Across), number(c.Down))
}

// SaveCorrection writes the scale correction, replacing any that was there. A file that couldn't be written
// is left as it is: jobs refuse a broken one, but would run uncorrected without one.
func (c Config) SaveCorrection(files WritableFiles, correction job.Correction) error {
	const header = "# Written by 'groundhog calibrate'. Lengths sent to the cutter are multiplied by these.\n"

	path := c.CorrectionPath()

	if err := files.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return fmt.Errorf("creating the config folder: %w", err)
	}

	return writeFile(files, path, []byte(header+CorrectionText(correction)))
}

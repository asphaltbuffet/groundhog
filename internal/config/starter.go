// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
)

const starterDir = "starter"

// The presets that come with groundhog. They are never read by a job; InitPresets copies them into
// the presets directory.
//
//go:embed starter/*.toml
var starterFiles embed.FS

// The permissions of what InitPresets creates, before the umask.
const (
	dirPerm  = 0o755
	filePerm = 0o644
)

// WritableFiles is Files that can also add to the presets directory.
type WritableFiles interface {
	Files
	Create(path string, perm fs.FileMode) (io.WriteCloser, error)
	MkdirAll(path string, perm fs.FileMode) error
	Remove(path string) error
}

// InitResult says what InitPresets found and did, by file name.
type InitResult struct {
	Added     []string
	Different []string // the user's own files, which were left as they are
}

// InitPresets adds the starter presets that are missing from the presets directory, and creates the
// directory if needed. It never overwrites a file.
func (c Config) InitPresets(files WritableFiles) (InitResult, error) {
	var result InitResult

	if err := files.MkdirAll(c.PresetsDir, dirPerm); err != nil {
		return result, fmt.Errorf("creating the presets directory: %w", err)
	}

	entries, err := starterFiles.ReadDir(starterDir)
	if err != nil {
		return result, fmt.Errorf("listing the starter presets: %w", err)
	}

	// A name can be listed but lead nowhere, such as a link whose target is gone. Creating it would
	// write wherever the link points.
	present, err := listDir(files, c.PresetsDir)
	if err != nil {
		return result, fmt.Errorf("listing the presets: %w", err)
	}

	for _, entry := range entries {
		name := entry.Name()
		if err = c.initPreset(files, name, slices.Contains(present, name), &result); err != nil {
			return result, err
		}
	}

	return result, nil
}

// initPreset adds one starter preset, or compares it with the file that is there already.
func (c Config) initPreset(
	files WritableFiles, name string, present bool, result *InitResult,
) error {
	text, err := starterFiles.ReadFile(path.Join(starterDir, name))
	if err != nil {
		return fmt.Errorf("reading the starter preset %s: %w", name, err)
	}

	target := filepath.Join(c.PresetsDir, name)
	info, err := files.Stat(target)

	switch {
	case errors.Is(err, fs.ErrNotExist) && !present:
		if err = addFile(files, target, text); err != nil {
			return err
		}

		result.Added = append(result.Added, name)
	case errors.Is(err, fs.ErrNotExist): // a link to nothing
		result.Different = append(result.Different, name)
	case err != nil:
		return fmt.Errorf("checking %s: %w", target, err)
	case !info.Mode().IsRegular(): // opening a pipe would wait forever
		result.Different = append(result.Different, name)
	default:
		mine, readErr := readFile(files, target)
		if readErr != nil {
			return fmt.Errorf("comparing with the starter preset: %w", readErr)
		}

		if mine != string(text) {
			result.Different = append(result.Different, name)
		}
	}

	return nil
}

// addFile creates a file that wasn't there.
func addFile(files WritableFiles, path string, data []byte) error {
	err := writeFile(files, path, data)
	// A partly written preset would be taken for the user's own the next time.
	if _, statErr := files.Stat(path); err != nil && statErr == nil {
		err = errors.Join(err, files.Remove(path))
	}

	return err
}

// writeFile creates or replaces a file. If writing fails, part of it may be there.
func writeFile(files WritableFiles, path string, data []byte) error {
	file, err := files.Create(path, filePerm)
	if err != nil {
		return fmt.Errorf("creating %s: %w", path, err)
	}

	_, err = file.Write(data)
	if err = errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	return nil
}

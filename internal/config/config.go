// SPDX-License-Identifier: GPL-3.0-or-later

// Package config reads groundhog's main config and its material presets.
package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// Files is where the config and the presets are. It has no way to write, because the user owns the config.
type Files interface {
	Open(path string) (fs.File, error)
	Stat(path string) (fs.FileInfo, error)
}

// Config is the user's main config, with defaults for what it leaves out.
type Config struct {
	Path       string // of the config file, which may not exist
	PresetsDir string // an absolute path; the directory may not exist
	Mat        string // the usual mat, such as "12x12"; "none" is no mat, and empty is not set
}

// Load reads the main config. A missing file is not an error.
func Load(files Files, getenv func(name string) (string, bool)) (Config, error) {
	folder, err := findFolder(getenv)
	if err != nil {
		return Config{}, err
	}

	path := filepath.Join(folder, "config.toml")

	text, err := readFile(files, path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("reading the config: %w", err)
	}

	t, err := parse(text)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}

	home, _ := getenv("HOME")
	config := Config{Path: path, PresetsDir: takePresetsDir(t, folder, home), Mat: takeMat(t)}

	if problems := t.finish(); len(problems) > 0 {
		return Config{}, fmt.Errorf("%s: %s", path, strings.Join(problems, "; "))
	}

	return config, nil
}

// takePresetsDir takes the presets directory as an absolute path. A relative one starts from the
// config's folder.
func takePresetsDir(t *table, folder, home string) string {
	const key = "presets_dir"

	if !t.has(key) {
		return filepath.Join(folder, "presets")
	}

	dir, ok := t.text(key)
	if !ok {
		return ""
	}

	first, rest, _ := strings.Cut(dir, "/")

	switch {
	case dir == "":
		t.problemf("%s is empty", key)
	case first == "~" && !filepath.IsAbs(home):
		t.problemf("%s starts with \"~\", but HOME is not set to an absolute path", key)
	case first == "~":
		return filepath.Join(home, rest)
	case strings.HasPrefix(first, "~"):
		t.problemf("%s can only use \"~\" for your own home", key)
	case filepath.IsAbs(dir):
		return filepath.Clean(dir)
	default:
		return filepath.Join(folder, dir)
	}

	return ""
}

// takeMat takes the name of a mat. Whether groundhog supports it yet is for a job to say.
func takeMat(t *table) string {
	const key = "mat"

	if !t.has(key) {
		return ""
	}

	mat, ok := t.text(key)
	if ok && !slices.Contains([]string{"12x12", "12x24", "24x24", "none"}, mat) {
		t.problemf("%s must be 12x12, 12x24, 24x24 or none, not %q", key, mat)
	}

	return mat
}

// findFolder returns groundhog's folder in the XDG config directory.
func findFolder(getenv func(name string) (string, bool)) (string, error) {
	// The XDG specification says to ignore a relative path.
	if base, _ := getenv("XDG_CONFIG_HOME"); filepath.IsAbs(base) {
		return filepath.Join(base, "groundhog"), nil
	}

	home, _ := getenv("HOME")
	if !filepath.IsAbs(home) {
		return "", errors.New("can't find the config folder; set HOME or XDG_CONFIG_HOME to an absolute path")
	}

	return filepath.Join(home, ".config", "groundhog"), nil
}

func readFile(files Files, path string) (string, error) {
	file, err := files.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}

	return string(data), nil
}

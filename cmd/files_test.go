// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"context"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"

	"github.com/asphaltbuffet/groundhog/cmd"
)

// runWithFiles runs a command line for a user whose home is /home/me. The cutter host has no devices.
func runWithFiles(
	t *testing.T, line string, files *sealeyetest.Files, opts ...sealeyetest.Option,
) sealeyetest.Result {
	t.Helper()

	return runWithHost(t, &fakeHost{}, line, files, opts...)
}

// runWithHost is like runWithFiles, on a computer that may have a cutter.
func runWithHost(
	t *testing.T, host *fakeHost, line string, files *sealeyetest.Files, opts ...sealeyetest.Option,
) sealeyetest.Result {
	t.Helper()

	opts = append([]sealeyetest.Option{sealeyetest.Env("HOME", "/home/me"), sealeyetest.WithFiles(files)}, opts...)

	return sealeyetest.Run(t, appWithFiles(host, files), line, opts...)
}

// appWithFiles is a program that can list the directories in files. The cutter's firmware is verified.
func appWithFiles(host *fakeHost, files *sealeyetest.Files) *sealeye.App {
	app := cmd.NewAppWith(host, verifiedRecord())
	app.Around = func(ctx context.Context, streams *sealeye.IO, next func(context.Context) error) error {
		streams.Files = listableFiles{Files: streams.Files, memory: files}

		return next(ctx)
	}

	return app
}

// listableFiles adds to files in memory what sealeyetest lacks: reading a directory, as on a disk.
// See https://github.com/asphaltbuffet/sealeye/issues/75.
type listableFiles struct {
	sealeye.Files

	memory *sealeyetest.Files
}

func (f listableFiles) Open(path string) (fs.File, error) {
	file, err := f.Files.Open(path)
	if err != nil {
		return nil, err
	}

	info, err := file.Stat()
	if err != nil || !info.IsDir() {
		return file, err
	}

	// In no particular order on a disk, so in reverse here.
	var names []string

	for _, child := range slices.Backward(f.memory.Paths()) {
		if below, ok := strings.CutPrefix(child, filepath.Clean(path)+"/"); ok {
			name, _, _ := strings.Cut(below, "/")
			names = append(names, name)
		}
	}

	return &openDir{File: file, names: slices.Compact(names)}, nil
}

type openDir struct {
	fs.File

	names []string
}

func (d *openDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n > 0 {
		return nil, io.ErrUnexpectedEOF // only reading everything at once is faked
	}

	entries := make([]fs.DirEntry, 0, len(d.names))
	for _, name := range d.names {
		entries = append(entries, linkEntry(name))
	}

	return entries, nil
}

// linkEntry is a directory entry for a symbolic link, which doesn't say what it leads to. NixOS and
// home-manager install config files as links, so these tests treat everything as one.
type linkEntry string

func (e linkEntry) Name() string               { return string(e) }
func (e linkEntry) IsDir() bool                { return false }
func (e linkEntry) Type() fs.FileMode          { return fs.ModeSymlink }
func (e linkEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

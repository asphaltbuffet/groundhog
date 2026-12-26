// SPDX-License-Identifier: GPL-3.0-or-later

package cmd_test

import (
	"context"
	"io/fs"
	"slices"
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

	return sealeyetest.Run(t, appWithFiles(host), line, opts...)
}

// appWithFiles is a program whose directory entries are all links. The cutter's firmware is verified.
func appWithFiles(host *fakeHost) *sealeye.App {
	app := cmd.NewAppWith(host, verifiedRecord())
	app.Around = func(ctx context.Context, streams *sealeye.IO, next func(context.Context) error) error {
		streams.Files = linkedFiles{Files: streams.Files}

		return next(ctx)
	}

	return app
}

// linkedFiles makes every directory list its entries as links, which files in memory can't hold.
type linkedFiles struct{ sealeye.Files }

func (f linkedFiles) Open(path string) (fs.File, error) {
	file, err := f.Files.Open(path)
	if dir, ok := file.(fs.ReadDirFile); ok && err == nil {
		return linkedDir{dir}, nil
	}

	return file, err
}

type linkedDir struct{ fs.ReadDirFile }

func (d linkedDir) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := d.ReadDirFile.ReadDir(n)
	slices.Reverse(entries) // in no particular order on a disk, so in reverse here

	for i, entry := range entries {
		entries[i] = linkEntry(entry.Name())
	}

	return entries, err
}

// linkEntry is a directory entry for a symbolic link, which doesn't say what it leads to. NixOS and
// home-manager install config files as links, so these tests treat everything as one.
type linkEntry string

func (e linkEntry) Name() string               { return string(e) }
func (e linkEntry) IsDir() bool                { return false }
func (e linkEntry) Type() fs.FileMode          { return fs.ModeSymlink }
func (e linkEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

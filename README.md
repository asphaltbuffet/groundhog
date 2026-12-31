# groundhog

Communicate with Silhouette cutters from the command line.

[![CI](https://github.com/asphaltbuffet/groundhog/actions/workflows/ci.yml/badge.svg)](https://github.com/asphaltbuffet/groundhog/actions/workflows/ci.yml)
[![Coverage](https://codecov.io/gh/asphaltbuffet/groundhog/branch/main/graph/badge.svg)](https://codecov.io/gh/asphaltbuffet/groundhog)
[![License](https://img.shields.io/github/license/asphaltbuffet/groundhog)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/asphaltbuffet/groundhog)](go.mod)

[What it is](#what-it-is) · [Install](#install) · [Quickstart](#quickstart) · [Config](#config) ·
[Development](#development)

```mermaid
flowchart LR
    svg[SVG file] --> draw[groundhog draw]
    preset[material preset] --> draw
    draw -->|--dry-run| summary[job summary]
    draw -->|you confirm| cutter[cutter, over USB]
```

---

## What it is

A cutter needs to be told where to move, how hard to press and how fast to go. groundhog does that from a
terminal: it reads your artwork, takes the settings from a small file that you own, and shows you the job before
anything moves.

- **Draw** the outlines in an SVG with a pen, at their real size, so what you laid out is what you get.
- **Check** a job with `--dry-run`, which needs no cutter, so mistakes cost no material.
- **Refuse** text, clipping, masks and filters, and say how to fix each one, so that they don't go missing unnoticed.
- **Keep** your settings in material presets, so that you don't retype force and speed for every job.
- **Test** a pen and its settings with a small shape before committing a whole sheet to them.

> [!IMPORTANT]
> groundhog is in early development and has no release yet. It works with the Silhouette Cameo 4 Pro over USB,
> with a pen and a 12x12 mat. It draws; it does not cut yet. Ctrl+C cancels a running job, but it isn't
> an emergency stop; use the cutter's power button for that.

<details>
<summary>How it treats your artwork</summary>

- Every visible outline is drawn, whether it is stroked, filled or both.
- The page's top-left corner is that of the cutting area. `--scale` and `--rotate` keep the artwork's top-left
  corner in place, `--offset` moves it, and `--copies 3x2 --gap 5` repeats it in columns and rows.
- Text, clipping, masks and filters stop the job, and every problem is listed with its fix.
- Embedded images are left out, with a warning.
- A file without a physical size is read at 96 px per inch, with a warning that shows the size.
- CSS that sets a size or position is ignored without a warning. Check the size in the job summary.

</details>

## Install

### Requirements

| What         | Detail                                                                       |
|--------------|------------------------------------------------------------------------------|
| System       | Linux; releases are built for x86_64                                         |
| Go           | 1.27.5 or newer; with `GOTOOLCHAIN=auto`, an older Go downloads it           |
| Cutter       | Silhouette Cameo 4 Pro on USB; not needed for `--dry-run` or `presets`       |
| Permissions  | a udev rule, to use the cutter without root                                  |

```sh
go install github.com/asphaltbuffet/groundhog@latest
```

Check that it works:

```sh
groundhog --version
```

To use the cutter without root, save the output of this command where it tells you to:

```sh
groundhog udev-rule
```

On NixOS, `groundhog udev-rule --nixos` prints a module instead. For shell completion, see
`groundhog completion --help`.

## Quickstart

Add the starter presets, and say which mat you use. The `pen` values are not confirmed on a cutter yet, so
try them on scrap first.

```sh
groundhog presets init
printf 'mat = "12x12"\n' > "${XDG_CONFIG_HOME:-$HOME/.config}/groundhog/config.toml"
```

The last line replaces any `config.toml` that you already have. Then check a drawing without a cutter:

```sh
groundhog draw card.svg --preset pen --dry-run
```

For a 100 x 60 mm page with a rounded rectangle and a circle, this prints:

```text
Pass 1        2 shapes, 367.4 mm of lines
  Preset      pen
  Tool        pen in holder 1
  Force       7
  Speed       5 cm/s
  Repeat      1
Mat           12x12
Offset        0 mm across, 0 mm down
Size          90 x 50 mm

The job starts from the cutter's current origin, which groundhog can't check. Unload and reload the mat if
the last job didn't finish cleanly, or if you aren't sure.
```

Without `--preset`, `groundhog draw card.svg --dry-run` lists the file's size, colors, layers and problems
instead.

To give shapes different settings, use `--pass` in place of `--preset`, once for each color or layer. The passes
run in the order given, and shapes that no pass selects are left out and listed:

```sh
groundhog draw card.svg --pass red=pen --pass layer:Outline=pen,force=12 --dry-run
```

Before drawing, groundhog joins open lines whose ends meet, if they have the same color and layer, so that the
pen doesn't lift at every corner; `--no-join` turns this off. It draws identical shapes once, and draws what
is inside a shape before the shape itself.

To see where it lands on the mat, add `--picture card-on-mat.svg` to the command with `--preset`. This saves
an SVG at real size, with or without `--dry-run`.

With the cutter connected and the mat loaded, check the cutter, try the pen, then draw:

```sh
groundhog status
groundhog test draw --preset pen
groundhog draw card.svg --preset pen
```

### Calibration

If sizes come out wrong, draw two 200 mm lines on material of at least 210 x 210 mm, then enter the measured
lengths when asked:

```sh
groundhog calibrate --preset pen
```

To enter them later without drawing again, use `groundhog calibrate --measured 199.5,200.3`. The correction
applies to every other job.

### Scripts

`draw`, `test draw` and `calibrate` ask before anything moves. `--yes` starts without asking, and still makes every check.
`--json` prints results as JSON.

```sh
groundhog draw card.svg --preset pen --yes --json
```

## Config

groundhog's config folder is `$XDG_CONFIG_HOME/groundhog`, or `~/.config/groundhog` if that variable isn't set.
groundhog never writes `config.toml`. It only adds to the
presets when you run `groundhog presets init`, which never overwrites a file, and writes `calibration.toml` when
you run `groundhog calibrate`.

| Path               | Holds                              |
|--------------------|------------------------------------|
| `config.toml`      | settings for every job; optional   |
| `presets/*.toml`   | one material preset each           |
| `calibration.toml` | the scale correction; optional     |

`config.toml` has two keys:

```toml
mat = "12x12"                # the usual mat; --mat overrides it
presets_dir = "~/cutting"    # where the presets are, if not in presets/
```

A preset's file name is its name, in lowercase letters, digits and hyphens. A pen preset looks like this:

```toml
description = "black fineliner on card"
tool = "pen"
force = 10       # 1 to 33
speed = 5        # 1 to 30, in cm/s
repeat = 1       # 1 to 10; optional
```

`groundhog presets` lists your presets, and says what is wrong with any that can't be used.
`groundhog presets --help` describes every key.

## Development

The tools come from [`flake.nix`](flake.nix), and [`justfile`](justfile) has the tasks.

```sh
nix develop
just test    # tests with the race detector
just lint    # linters and format checks
just fmt     # format Go, Nix and the justfile
```

Tests run against a fake cutter, so they need no hardware.

### Architecture in 30 seconds

A command in `cmd` turns its input into a job, which `internal/job` checks against the mat. The job then runs on
the cutter. The terms are defined in [`GLOSSARY.md`](GLOSSARY.md).

```text
cmd/         # commands, job summary and confirmation
internal/    # artwork, config, jobs and the cutter
docs/        # research notes and agent guidance
scripts/     # release, completion, man page and notice scripts
```

### Further reading

- [How the Cameo 4 Pro communicates](docs/research/cameo-4-pro-communication.md)
- [Tools and settings of the Cameo 4 Pro](docs/research/cameo-4-pro-tools-and-settings.md)
- [SVG and DXF in Go](docs/research/svg-and-dxf-in-go.md)
- [Issues and specs](https://github.com/asphaltbuffet/groundhog/issues)

## License

SPDX-License-Identifier: `GPL-3.0-or-later`

groundhog is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License
as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version.

It is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See [LICENSE](LICENSE) for details.

Releases list the licenses of the software that groundhog includes in `THIRD_PARTY_NOTICES`.

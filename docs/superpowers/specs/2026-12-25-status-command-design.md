# Design: `groundhog status`

Date: 2026-12-25. Status: revised, awaiting approval.
Background: [research note](../../research/cameo-4-pro-communication.md).

## Intent

The owner can only use their Silhouette Cameo 4 Pro from a separate Windows machine and has to move files there to cut.
groundhog should let them use the cutter from their Linux machines. This first command proves the USB connection that
cutting will depend on, and records how this cutter actually replies.

## Goals

- `groundhog status` finds a USB-connected Cameo 4 Pro and reports status, firmware and the tool in each holder.
- It works whether or not NixOS printing is enabled.
- When it can't connect, it says why and what to do.
- It leaves a USB layer and a query layer that later commands and Bluetooth can build on.

## Non-goals

Moving, cutting, changing settings, Bluetooth, file handling, other cutter models, macOS and Windows, choosing between
several cutters, and fixing the leftover `ohm` file names in `scripts/`.

## Anti-goals

- Sending anything outside the three queries below. No option may send arbitrary bytes.
- Guessing: an unexpected reply is shown as received, never mapped to the nearest known value.

## Approaches

| Approach | Trade-off |
|---|---|
| **A. Linux usbfs from pure Go (chosen)** | Single static binary, easy ARM builds, independent of `usblp`. We maintain a small USB layer |
| B. `/dev/usb/lpN` | Least code, but NixOS blacklists `usblp` when printing is enabled, and undoing that can break USB printers in CUPS |
| C. `gousb` with libusb | Most proven, but needs cgo and libusb. Fine for Nix-only installs, awkward for release binaries and ARM |

The owner chose A. The USB code sits behind an interface, so C remains a fallback.

## What the user sees

Reply values here are illustrative.

```text
$ groundhog status
Cameo 4 Pro   USB 0b4d:1139
Status        ready
Firmware      CAMEO 4 PRO V5.05
Tool 1        AutoBlade
Tool 2        empty
```

The command returns a struct, so sealeye's built-in `--json` prints the same facts for scripts. It includes the raw code
beside each decoded value. With charmui, `ready` is green, other states yellow, and errors red; the words alone carry
the meaning.

`--verbose` adds every exchange to the result, as hex and quoted text, in both text and JSON. The first real run supplies
the test fixtures.

`groundhog udev-rule` prints the udev rule; `--nixos` prints it as a NixOS module snippet. It only prints.

| Situation | Result |
|---|---|
| No cutter found | Says so; suggests checking power and cable |
| Other Silhouette device (`0b4d`, different product) | Names the USB ID, says it is unsupported, sends nothing |
| More than one Cameo 4 Pro | Lists them, asks the user to connect one, sends nothing |
| Permission denied | Points to `groundhog udev-rule` |
| Another program holds the cutter | Says it is in use; suggests closing other cutter software or a CUPS queue for it |
| Unplugged, or no reply | Names the query that failed |
| Paused | Reports `paused`; firmware and tools show as `unavailable while paused` |

Exit codes are sealeye's: 0 when the cutter answered every query it was sent, even if it isn't ready; 1 for the failures
above; 2 for wrong usage; 130 after Ctrl+C. If a later query fails, `sealeye.KeepResult` still prints the values already
read, including the exchanges. Errors go to stderr.

## Behavior

### Finding and opening

1. Scan `/sys/bus/usb/devices` for vendor `0b4d`. This needs no permission and sends nothing.
2. For product `1139`, read its descriptors and pick the printer-class interface (class 7) and its bulk IN and OUT
   endpoints. Do not hardcode endpoint numbers. If there is no such interface, stop.
3. Open `/dev/bus/usb/BBB/DDD` and claim the interface with `USBDEVFS_DISCONNECT_CLAIM`, detaching the current driver only
   if it is `usblp`. Any other holder means "in use".
4. On every return path, release the interface, and reattach `usblp` if we detached it. The first Ctrl+C only cancels the
   command's context, so reads wait in slices of at most 250 ms and check it between slices. A second Ctrl+C ends the
   program at once and skips this cleanup. Linux still releases the interface; `usblp` returns when the cutter is
   reconnected.

### Queries

One at a time, in this order. Each waits for its reply before the next is sent.

| Step | Bytes | Expected reply before ETX (`03`) | Timeout |
|---|---|---|---|
| 1. Status | `1b 05` | One digit | 5 s |
| 2. Firmware | `46 47 03` | Model, version, padding | 10 s |
| 3. Status again | `1b 05` | One digit; this is the value shown | 5 s |
| 4. Tools | `1b 15` | ` t1, t2` | 5 s |

- Discard any stale input before step 1.
- Status is read twice because OpenCutter reports that `FG` can change a Cameo 4 from `1` to `2` on a new connection.
- If step 1 or 3 returns `3` (paused), stop there. OpenCutter reports that a paused Cameo 4 answers only status.
- Collect input until ETX. One USB read is not necessarily one reply.
- If a query times out, stop. Never resend: replies carry no ID, so a late one could be taken for another answer.
- Never trim before interpreting. Only an exact `0` is ready. Padding may be trimmed for display.

**Status:** 0 ready, 1 busy, 2 no media loaded, 3 paused, 4 canceling, 5 rejected.
**Tools:** 0 empty, 1 ratchet blade, 2 AutoBlade, 3 deep-cut blade, 4 kraft blade, 5 rotary blade, 6 punch tool,
7 sketch pen, 8 foil tool, 255 sensor error. Anything else in either reply prints as `unknown` with the raw value.

The USB ID decides whether this is a supported cutter. The firmware text is displayed, not used as a gate, because no
source shows a reply captured from a real Pro.

### udev rule

File `70-groundhog.rules`; it must sort before systemd's `73-seat-late.rules` for `uaccess` to work.

```text
SUBSYSTEM=="usb", ENV{DEVTYPE}=="usb_device", ATTR{idVendor}=="0b4d", ATTR{idProduct}=="1139", MODE="0660", GROUP="lp", TAG+="uaccess"
```

`uaccess` covers whoever is logged in at the machine. Someone connecting over SSH must be in group `lp`; the command's
output says so. The NixOS form uses `services.udev.packages`, since `extraRules` lands in `99-local.rules`, too late.

## Structure

| Part | Responsibility |
|---|---|
| `main.go`, `cmd` | The sealeye app and its commands, as in `ohm`; result types and their text |
| `internal/cutter` | The three queries, ETX framing, reply decoding. Knows nothing about USB |
| `internal/usb` | Discovery, claiming, bulk transfers, release. Knows nothing about the cutter's commands |

`internal/cutter` depends on a small transport interface: write bytes, read bytes with a deadline, close. Queries are
fixed values inside the package; no exported function accepts raw command bytes.

## Testing

- Reply decoding and query order: table tests against a fake transport that scripts replies, including split replies, two
  replies in one read, stale input, silence, paused, unknown codes and disconnects. Assert the exact bytes sent.
- Commands: `sealeyetest.Check` on the app, and `sealeyetest.Run` for text, `--json`, `--verbose` and each failure in the
  table above. `NewApp` takes no arguments, so the commands get their cutter from a replaceable dependency.
- Discovery: a fake sysfs tree in a temporary directory.
- usbfs: check request numbers and struct layout against the kernel header for amd64 and arm64. Real transfers can only be
  tested on the cutter.
- **Hardware check, run by the owner:** run `groundhog status --verbose` with no mat loaded, with a mat loaded, and
  paused. Nothing should move. Compare with the cutter's screen and save the output as fixtures. Then confirm printing
  still works.

The work isn't finished until that hardware check passes.

## Constraints and calls made for the builder

- Go module `github.com/asphaltbuffet/groundhog`; builds with `CGO_ENABLED=0`. The race-detector tests in `just test` still
  need cgo, which is fine for development.
- **Owner's decision:** [sealeye][sealeye] v0.2.0 with `charmui` for the CLI, not cobra. It provides `completion`, `man`,
  `--version` and `--json`, and matches the release scripts' version flag. It is pre-1.0, so pin the version. It is MIT,
  which GPL-3.0-or-later allows.
- `golang.org/x/sys/unix` for system calls. No other direct runtime dependencies expected.
- **Owner's decision:** `.golangci.yml` is based on [maratori/golangci-lint-config][lint] v2.16.0, the same version as the
  golangci-lint in the dev shell. Set the `goimports` prefix to this module, keep its MIT notice and link, and explain
  any other change in a comment. Prefer fixing code; use a narrow, explained `nolint` where system calls need `unsafe`.
- Every Go file starts with `// SPDX-License-Identifier: GPL-3.0-or-later`.
- Write the code from the facts here. Do not port inkscape-silhouette code; if anything is ported from another project,
  keep its notices.
- In `just lint`, `readme-lint` will keep failing until the README has
  install and usage sections; writing those is separate.

## Left to the builder

File names within packages, exact message wording, and table formatting.

## Evidence

- Status `0` to `2`, the query bytes, and most tool codes: inkscape-silhouette's working driver.
- Status `3` and `4`: seen on a real Cameo 4. Their meanings, status `5`, tool codes 6 and 8, the `FG` side effect and the
  paused behavior: [OpenCutter][oc], partly from firmware analysis of the Cameo 4. None is confirmed on a Pro.

[oc]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L213-L415
[sealeye]: https://github.com/asphaltbuffet/sealeye/tree/v0.2.0
[lint]: https://github.com/maratori/golangci-lint-config/tree/v2.16.0

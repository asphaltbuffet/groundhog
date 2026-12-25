# Driving a Silhouette Cameo 4 Pro from a Go CLI

Date: 2026-12-24. Desk research only. No hardware was available and nothing was sent to a machine.

Labels: **Confirmed** = read in the cited source. **Inferred** = my reasoning from cited facts.
**Unknown** = no adequate source found. A "confirmed" protocol fact usually means "confirmed that this
driver sends it" or "one person observed it"; Silhouette publishes no protocol document, and told one
driver contributor it would not ([user report][is72-no]).

## Short answer

- **Feasible: yes, over USB.** The Cameo 4 Pro is USB `0b4d:1139`, supported by inkscape-silhouette since
  2021, with a user reporting successful USB plots in 2026 ([ID][g-ids], [report][is392]). It takes a
  plain-text command stream (GPGL). It does not take design files from the host.
- **Bluetooth: very likely.** The Cameo 4 family is dual mode. The same command bytes run over Bluetooth
  Classic (RFCOMM channel 1) and over a vendor BLE GATT service. Independent projects report driving a plain
  Cameo 4 each way. **I found no report of anyone doing it with a Pro.**
- **Files:** groundhog must convert artwork into moves and cuts. Start with SVG, then DXF.
- **Correction (2026-12-25):** NixOS [blacklists `usblp`][nix-cups] when printing is enabled, so `/dev/usb/lpN` is
  unavailable there. groundhog uses Linux usbfs directly instead; this replaces the `usblp`-first advice below.
- **Recommended path:** a small transport interface; Linux `usblp` (`/dev/usb/lpN`) first, pure Go; then
  RFCOMM through `golang.org/x/sys/unix`; then BLE only if needed. No cgo anywhere.
- **Biggest unknown:** how *this* unit behaves: its firmware version, whether its Bluetooth matches the plain
  Cameo 4, and whether a software stop interrupts a running cut. The first two need only read-only tests.

## 1. USB

### Identity

| Model | USB ID |
|---|---|
| Cameo 4 | `0b4d:1137` |
| Cameo 4 Plus | `0b4d:1138` |
| **Cameo 4 Pro** | **`0b4d:1139`** |

Confirmed in [inkscape-silhouette][g-ids]; the Pro entry came from an owner adding "the proper USB ID ... for
my Cameo 4 Pro" ([PR 136][is136]). [py_silhouette][pys-pro] has the same ID from another contributor.

### Interface and endpoints

- Confirmed for siblings, by observation: printer class 7, subclass 1, protocol 2 (bidirectional), bulk OUT
  `0x01`, bulk IN `0x82`, 64-byte packets, on a [Portrait 4][bp-usb] and a [Portrait 2][sw-usb].
- Confirmed: inkscape-silhouette uses fixed endpoints [`0x01` and `0x82`][t-ep] for every model, including the Pro.
- Inferred: the Pro has the same descriptor. I found no published descriptor dump for `1139`. Read endpoints
  from the descriptor instead of hardcoding them.

### Transfers and pacing

- inkscape-silhouette writes in chunks of at most [4096 bytes][g-write], and its comment says the need for this is
  uncertain. Cutting data uses [1024-byte chunks cut back to a whole command][g-safe], waiting for `ready`
  after each.
- That wait has a cost: a [Cameo 4 Pro owner][is216] saw the pen pause mid-path between chunks. Replacing it with
  one unpaced write [stopped the job midway][is216-stop]. Silhouette Studio did [not pause][is216-studio].
  How to stream smoothly is unresolved. End chunks at pen-up moves where possible (recommendation).
- USB transfer boundaries are not reply boundaries. Buffer input until ETX (`0x03`), and never resend cutting
  data after an uncertain timeout ([Cameo 4 observations][is-usbprint]).

### Linux `usblp`

- `usblp` matches any printer-class interface with [subclass 1, protocol 1 to 3][usblp-ids], so it will claim the
  Pro if the descriptor matches its siblings (inferred). It has been [logged binding][is53] to an original Cameo
  and a Cameo 3.
- Two ways to deal with it:
  1. **Use it.** Open `/dev/usb/lpN` read/write. It allows [one opener at a time][usblp-open], supports
     [poll][usblp-poll], and splits writes into [8192-byte transfers][usblp-write]. PlotStudio, tried on a real
     Cameo 4, keeps this as its [fallback transport][ps-lp].
  2. **Detach it.** Talk to `/dev/bus/usb/BBB/DDD` after detaching the driver, then reattach on close
     ([example][ps-usb]). The kernel offers a single [disconnect-and-claim ioctl][usbfs-h].
- Do not hardcode `lp0`. Match vendor and product through sysfs, as that fallback does.
- CUPS or Silhouette Studio may hold the device; report "busy" clearly (recommendation).

### Permissions and NixOS

- Upstream systemd gives [`lp*` nodes, and devices marked as printers, to group `lp`][udev-lp]. Adding the user to
  `lp` should therefore be enough for `/dev/usb/lpN` (inferred).
- Better for a desktop user is `TAG+="uaccess"`. That tag is acted on in [`73-seat-late.rules`][udev-73], but NixOS
  writes `services.udev.extraRules` to [`99-local.rules`][nix-extra], which is later. So a `uaccess` tag set there
  comes too late (inferred). Use [`services.udev.packages`][nix-pkgs] with a lower number:

```nix
services.udev.packages = [
  (pkgs.writeTextFile {
    name = "groundhog-udev";
    destination = "/etc/udev/rules.d/70-groundhog.rules";
    text = ''
      SUBSYSTEM=="usb", ATTR{idVendor}=="0b4d", ATTR{idProduct}=="1139", TAG+="uaccess"
      SUBSYSTEM=="usbmisc", KERNEL=="lp*", ATTRS{idVendor}=="0b4d", ATTRS{idProduct}=="1139", TAG+="uaccess"
    '';
  })
];
```

This snippet is untested. Avoid copying the world-writable `MODE="666"` in [upstream's rules][is-udev].

## 2. Bluetooth

### What it is

Both. Silhouette's [product page][sa-pro] lists "USB 2.0 high speed / Bluetooth" without naming a profile.

| | Bluetooth Classic | Bluetooth Low Energy |
|---|---|---|
| Channel | Serial over RFCOMM, [channel 1][t-bt] | Vendor GATT service [`e2088282-4fde-42f9-bb22-6ec3c7ed8f91`][ble-uuid] |
| Commands | Same bytes as USB ([Portrait 4][bp-bt]) | Same byte stream ([OpenCutter][oc-gatt]) |
| Host to machine | Socket write | Write `6d92661d-f429-4d67-929b-28e7a9780912` |
| Replies | Socket read | Indicate `8dcf199a-30e7-4bd4-beb6-beb57dca866c` |
| Status changes | Not separate | Indicate `61490654-b5b4-458c-a867-9e15bc1471e0` |

### Evidence without Silhouette's software

| Machine | Link | Evidence |
|---|---|---|
| Cameo 4 | Classic | PlotStudio: ["tried on the real machine, over USB and Bluetooth"][ps-models], [using RFCOMM][ps-bt] |
| Cameo 4 | BLE | OpenCutter: [cuts on firmware V5.05][oc-tested]; separately, a [fork author's report][is375-ble] |
| Portrait 4 | Classic | BladePilot: [hardware test][bp-bt] |
| Cameo 5 Alpha | Classic and BLE | inkscape-silhouette [PR 375][is375] and [PR 382][is382] |
| **Cameo 4 Pro** | Either | **None found.** PlotStudio and OpenCutter both list it as untested. One owner could [pair but not stay connected][is216-bt], with software that then had no Bluetooth support |

OpenCutter says the Pro runs the [same firmware image as the Cameo 4][oc-pro], from its analysis of the firmware
that Studio ships. That is strong support for the Pro behaving alike, but it is one young project's claim and I
did not check it.

### Names, pairing and PIN

- Name: `CAMEO 4 PRO-<serial>` per [OpenCutter's firmware analysis][oc-pro]; not observed on a machine in any source
  I found. Match loosely, then identify by firmware reply.
- **Two entries, one name.** On a [Portrait 4][bp-le], Classic uses `00:1B:41:…` and BLE uses `C0:1B:41:…` with the same
  lower bytes. PlotStudio relies on [the same mapping for a Cameo 4][ps-addr]. Desktop Bluetooth settings may pair the
  BLE side, and RFCOMM then fails.
- PIN: a [Portrait 2 owner][is88] needed none, and the [Portrait 4][bp-bt] paired as "Just Works". Unknown for the Pro,
  probably none (inferred).
- **Whether to pair at all is contradictory.** Silhouette says [not to pair in the operating system][sa-bt];
  BladePilot needed no pairing for RFCOMM; PlotStudio [requires Classic pairing][ps-models]; OpenCutter
  [requires bonding][oc-gatt] for BLE; inkscape-silhouette says [BLE needs none][is-guide].
- Timing: the Portrait 4 took up to about [40 s to accept a new connection][bp-bt] after a disconnect. OpenCutter
  saw the Cameo 4 usually accept BLE [only for a while after power-on][oc-gatt].

### BLE limits

Write with response, one whole command group at a time. OpenCutter caps writes at [182 bytes and MTU minus 3][oc-size];
inkscape-silhouette uses [20 bytes][ble-uuid]. Both see ATT error `0x0e` under load. inkscape-silhouette
[retries][ble-retry]; OpenCutter [never repeats a motion write][oc-busy], which is the safer rule.

## 3. Command protocol

### Framing, units, axes

- Commands are ASCII ending in ETX (`0x03`). Immediate commands are ESC (`0x1b`) plus one byte, with no ETX
  ([code][g-codes]).
- **20 units per mm** (0.05 mm), 508 per inch ([code][g-units]). OpenCutter measured a 508-unit square at
  [exactly one inch][oc-units] on a Cameo 4.
- Order is **feed axis first, then carriage axis**. Origin is top-left; the first value grows down the mat, the
  second to the right ([code comment][g-axes], [OpenCutter][oc-units]). An SVG point `(x, y)` in mm becomes
  `M<20y>,<20x>`.

### Queries

| Purpose | Bytes | Reply | Source |
|---|---|---|---|
| Status | `1b 05` | `0` ready, `1` moving, `2` unloaded, then `03` | [code][g-codes], [parser][g-status] |
| Firmware | `46 47 03` (`FG`) | Model and version; `CAMEO 4 V5.05` plus four spaces on a Cameo 4 | [code][g-version], [observed][oc-fg] |
| Tools | `1b 15` | ` t1, t2` | [code][g-tools], [format][oc-tools] |
| Mark sensor offset | `TB71` ETX | Two numbers | [code][g-init] |
| Axis calibration | `FA` ETX | Two numbers | [code][g-init] |
| Area corners | `[` ETX, `U` ETX | Two numbers each | [notes][c-query] |

- Status also returns [`3` and `4`][is-usbprint] on a Cameo 4. OpenCutter reads them as [paused and cancelling, and adds
  `5` rejected][oc-status], mostly from firmware analysis. Treat only an exact `0` as ready.
- Keep leading spaces: `    0` (mark search succeeded) is [not the same][is-usbprint] as `0` (ready).
- Tool codes: 0 empty, 1 ratchet, 2 AutoBlade, 3 deep cut, 4 kraft, 5 rotary, 7 pen, 255 error
  ([code][g-toolcodes]). OpenCutter adds [6 punch, and 8 foil in holder 2][oc-tools].
- **Trap in the notes.** `Commands.md` lists a firmware query [`^[^K`][c-escs] and a tool query `^[^O`, but the working code
  uses [`0x15`][g-codes] for tools. `^O` is decimal 15 and `^K` is decimal 11, so I infer the notes misread hex `0x15`
  and `0x11` as decimal. Never send the literal `^K` or `^O`.
- OpenCutter reports that `1b 11` [also arms the firmware update path][oc-never]. Use `FG` only.

### Setup and job commands

`n` is the tool holder (1 or 2). Every command below ends in ETX.

| Command | Meaning | Cameo 4 range | Source |
|---|---|---|---|
| `1b 04` (no ETX) | Initialize | OpenCutter treats it as [unnecessary][oc-never] | [code][g-init] |
| `TG<m>` | Mat: 0 none, 1 12x12, 2 12x24, 8 15x15, **9 24x24** (inches) | Pro accepts 9 | [table][g-mats] |
| `FN0`, `TB50,0` | Portrait orientation | Always 0 | [code][g-mat] |
| `FM1` | Widens the carriage window for the 24-inch mat | **Pro, with `TG9`** | [capture][c-pro], [meaning][oc-fm] |
| `\<a>,<b>`, `Z<c>,<d>` | Cutting area corners | See below | [code][g-cmds] |
| `J<n>` | Select holder | 1, 2 | [code][g-tool] |
| `!<s>,<n>` | Speed | 1 to 30 | [clamp][g-setup] |
| `FX<f>,<n>` | Force | 1 to 33 | [clamp][g-setup] |
| `TJ<a>` | Acceleration | Driver sends 0 then 3; OpenCutter allows [1 to 10][oc-cmds] | [code][g-setup] |
| `FC<x>,<y>,<n>` | Blade offset, in units | `18,1` for a 0.9 mm blade; `0,1` for a pen | [code][g-setup] |
| `FE<0 or 1>,<n>` | Lift at sharp corners | 0 or 1 | [code][g-tool] |
| `FF<s>,<e>,<n>` | Corner overcut, start and end | 0 to 9; step is disputed: [0.1 mm][g-setup] or [1/9 mm][oc-cmds] | [code][g-tool] |
| `TF<d>,1` | AutoBlade depth; **holder 1 only, and it moves** | 0 to 10, [0.1 mm steps][oc-cmds] | [code][g-depth] |
| `M<a>,<b>` | Move, tool up | | [code][g-cmds] |
| `D<a>,<b>` | Draw or cut to a point | | [code][g-cmds] |
| `L0`, `J0` | Line type reset, deselect tool; used at job end | | [code][g-end] |
| `SO0` | Set the current position as origin | | [code][g-end] |

Details:

- **Speed.** One step is about 1 cm/s ([OpenCutter][oc-cmds]). py_silhouette instead assumes [100 mm/s per
  step][pys-speed], but a Cameo 4 owner's [timing test][pys6] took about 7.1 s for about 340 mm of travel at what that
  library sends as `!5`, which fits 5 cm/s (inferred). The same test showed no gain above `!30`.
- **Force.** py_silhouette maps one step to [7 grams][pys-force], so 33 is about 231 gf. Silhouette's page rates
  [210 gf for carriage 1 and 5000 gf for carriage 2][sa-pro]. How `FX<f>,2` maps to 5 kgf is **unknown**.
- **Curves.** Flatten to `D` lines. `BZ1` cubic curves are [verified only on a Cameo Pro MK-II][is-bezier].
  Studio used a binary relative draw, [`BE1` to `BE3`][is-be], with a Cameo 4 Pro; it is not needed.
- **Track enhancement.** `FY0` is on and `FY1` off, but the driver [sends nothing for Cameo 3 and later][g-track] unless
  enabled. OpenCutter calls it [stored][oc-never]. Skip it.

### What is specific to the Pro

- Cutting area: 24 x 24 in with a mat; [23.6 in wide by 60 ft][sa-spec] without
  (Silhouette's [product page][sa-pro] says 24 x 120 in with lined media). The driver uses [600 mm][g-pro], and its
  comment calls the margin uncertain.
- `TG9` and `FM1`. OpenCutter's analysis: `TG9` alone gives a 590 mm window, and `FM1` [widens it to 610 mm][oc-fm].
  inkscape-silhouette sends `TG9` [without `FM1`][g-mat], so full-width behavior may differ.
- Studio used area `\30,30` and `Z12162,12162` for the 24-inch mat, `\30,9` and `Z7590,7320` for 15-inch.
- Two holders with different roles: [blades and pen in 1; kraft, rotary and punch in 2][sa-manual].
- Force and speed ranges match the Cameo 4 in the driver; nothing Pro-specific was found.

The only published Studio capture from a Cameo 4 Pro ([Studio 4.4.476, 2021][c-pro]), spaces standing for ETX,
polling removed:

```text
FG  TI  TO  TB71  FA  <firmware escape>
TG9 FN0 TB50,0 FM1 \30,30 Z12162,12162
J1 FX15,1 TJ0 !10,1 FC0,1,1
FE0,1 FF1,0,1 FF1,1,1 FX15,1 TJ3
FC18,1,1
M301,356 BE2<binary>
L0 \0,0 M0,0 J0 FN0 TB50,0
```

OpenCutter reports a full Cameo 4 cut with [plain `M` and `D`][oc-example], a better model for groundhog.

### Registration marks

`TB99`, `TB52,2` (type), `TB51,<length>`, `TB53,<thickness>`, `TB55,1`, then `TB123,<h>,<w>,<top>,<left>` to search
automatically or `TB23,<h>,<w>` manually. Success is `    0` + ETX; allow up to 40 s ([code][g-reg]). The search moves
the machine. I found no Pro-specific report, so leave it for late.

### End of job and abort

- End, returning to the start: `L0 \0,0 M0,0 J0 FN0 TB50,0`. End, for roll media: `M<bottom>,0 SO0`
  ([code][g-end]). On a mat, `SO0` [shifted the next job's origin][bp-so] on a Portrait 4, so avoid it there.
- **Abort.** inkscape-silhouette has none. OpenCutter sends `1b 09`, then `1b 09` again 0.3 s later. By its own account
  that ended a paused state on a Cameo 4 but [has never been seen to interrupt a running cut][oc-stop].
- The reliable stops are physical: Pause, then [Unload, or hold Pause for five seconds][sa-manual]; then the power button.
- Closing the connection does not stop what is already buffered (inferred from
  [BladePilot's note][bp-open]). Send small batches.

## 4. Configuration

| Setting | Lifetime | Read back? |
|---|---|---|
| Speed, force, acceleration, offset, overcut, area, mat | Sent per job | Mostly no. `U` and `[` return the area. `FQ0` and `FQ2` [may be speed and offset][c-query], a guess in the notes |
| AutoBlade depth | Per job, but the blade [physically stays][is403] where set (Portrait 2 report) | No query found |
| Media, loaded tools, firmware | Physical state | Yes: status, tools, `FG` |
| Axis calibration `FB<c>,<r>` | [Permanent][c-perm] | Yes, `FA` |
| Mark sensor offset `TB72,<v>,<h>` | [Permanent][c-perm] | Yes, `TB71` |
| Orientation `FN` | Stored, per [OpenCutter][oc-cmds] | Unknown |
| Machine name `TH` and others | Stored, per [OpenCutter][oc-never] | Unknown |

Recommendation: keep all user configuration (materials, tools, defaults) in groundhog's own files, send every
parameter for every job, and refuse to send the permanent commands.

## 5. File types

**Over USB or Bluetooth the machine accepts commands, not files.** Every driver reviewed converts artwork first.

**USB stick:** Silhouette documents cutting Studio files from a stick for the
[Cameo 2 and 3 only][sa-usbstick]. The [Cameo 4 Pro manual][sa-manual] does not mention it. So: no (inferred).

| Format | Assessment for groundhog |
|---|---|
| **SVG** | **First.** Open format and Go parsers exist. Handle units, `viewBox`, transforms and curves; ask users to convert text to paths |
| **DXF** | **Second.** A Go reader exists. Units may be missing. Studio itself supports only [arc, circle, ellipse, line, polyline, spline and text][sa-dxf] |
| HPGL/PLT | Convertible (pen up, pen down). The machine is not documented to accept it; no evidence of native support found |
| GPGL | Native. Useful as dry-run output. A raw "send file" command would bypass safety checks, so gate or omit it |
| PDF | Possible but costly: extracting vectors is a project of its own. Suggest converting to SVG first |
| `.studio3` | Undocumented by Silhouette. [studio3svg][s3] (MIT) decodes Studio 5 outlines and has a [format write-up][s3-spec]; not older versions, colors or layers. Optional later |
| `.studio` | Older format. [BladePilot][bp-studio] claims outline import. Not assessed further |
| G-code | A poor fit: no blade or tool model. No evidence the machine accepts it |

Whatever the source, the host must also place, clip, order (inner shapes first), overcut and flatten the paths.

## 6. Go implementation options

### USB

| Option | cgo | State | Fit |
|---|---|---|---|
| `/dev/usb/lpN` with `os` | No | Kernel driver | **Recommended first.** Linux only |
| [samuel/go-usb][go-usb] (MIT) | No | Active, but little adoption yet; [Linux, macOS, FreeBSD][go-usb-req]; no Windows | Good candidate for detaching or macOS |
| [rafaelmartins/usbfs][go-usbfs] (BSD-3) | No | Minimal, Linux only, moved off GitHub | Possible |
| [google/gousb][gousb] (Apache-2.0) | Yes, needs libusb | Active and established | Most proven; costs cgo |

### Bluetooth

- **Classic:** `x/sys/unix` has [`SockaddrRFCOMM`][xsys], so this is an ordinary socket and pure Go. Its address bytes
  are little-endian. Sillinux says this [needs no privileges][sil-bt].
- **BLE:** [tinygo-org/bluetooth][tinybt] is active and uses BlueZ over D-Bus on Linux. It has
  [write-with-response, notifications and MTU reads][tinybt-gatt]. Subscribing goes through BlueZ `StartNotify`; test
  that it delivers indications. Its Classic support on Linux is [L2CAP, not RFCOMM][tinybt-classic]. License:
  BSD-style text.
- **Avoid:** `muka/go-bluetooth` is [archived][muka]; `go-ble/ble` was last [pushed in March 2024][goble].

Recommendation: Classic before BLE on Linux. It is a plain stream like USB, with no 20-to-182-byte writes.

### Artwork

- [tdewolff/canvas][canvas] (MIT, active): [`ParseSVGPath`][canvas-parse] and [`Flatten(tolerance)`][canvas-flat] are what is
  needed. Its whole-file [`ParseSVG`][canvas-svg] renders to a canvas and has no `use` case, so walk the XML in groundhog
  and hand it only path data and transforms.
- [srwiley/oksvg][oksvg] (BSD-3): an icon rasterizer with [partial SVG support][oksvg-list]; a weaker fit.
- [yofu/dxf][dxf] (MIT, active): reads R12 and later, including lines, arcs, splines and polylines.

### Builds and other platforms

- cgo is [off by default when cross-compiling][cgo] and then needs a C cross-compiler; GoReleaser calls cgo
  cross-compiling [tricky and not out of the box][gor]. The options recommended above keep `CGO_ENABLED=0` and
  static binaries.
- macOS: no RFCOMM socket route was found (inkscape-silhouette uses [BLE there][is382]); USB needs IOKit or libusb.
- Windows: the machine binds to the system printer driver. The [USBPRINT interface][is-usbprint] works without replacing it;
  libusb-style access needs a WinUSB swap, after which Studio [may not see the cutter][sw-win].

## 7. Prior art and licensing

| Project | Language, license | Use to groundhog |
|---|---|---|
| [inkscape-silhouette][g-ids] | Python, GPL-2.0 | Richest source; supports the Pro over USB |
| [robocut][robocut] | C++, GPL-3.0 | Older models; no Pro ID found |
| [OpenCutter][oc-gatt] | Python, GPL-3.0 | Most detailed Cameo 4 safety notes. New; relies partly on firmware analysis |
| [PlotStudio][ps-models] | TypeScript, GPL-3.0 | USB and RFCOMM on a real Cameo 4 |
| [BladePilot][bp-usb] | Rust, MIT | Clear protocol notes and captures; Portrait 4 |
| [Sillinux][sil-bt] | Rust, Apache-2.0 | USB and RFCOMM; Cameo 5 focus |
| [py_silhouette][pys-pro] | Python, LGPL-3.0 | Clean library; lists the Pro |
| [vishnubob/silhouette][vish] | Python, MIT | Old (2017) |

I found **no Go driver** for these machines in GitHub searches for Silhouette plotters and vinyl cutters.
Most of the newer projects are weeks to months old and have few users, so treat their claims as leads to verify.

What this means (not legal advice):

- GPL-2.0 counts [translation into another language][gpl] as modification. Porting GPL Python or C++ to Go would bring
  GPL obligations to groundhog. Check version compatibility before mixing GPL-2.0 and GPL-3.0 code.
- U.S. copyright does not extend to a [procedure, process, system or method of operation][usc]. Command bytes, ranges
  and UUIDs are facts of that kind (inferred).
- **Decision (2026-12-24):** groundhog is GPL-3.0-or-later. Code from the GPL-3.0, MIT and Apache-2.0 projects above can be
  ported with attribution.
- inkscape-silhouette is [effectively GPL-2.0 only][is239], according to its original author, who adds that their consent
  alone cannot change that because many people contributed. Without permission from the authors of the code concerned,
  use it for protocol facts only; do not port it.
- Keep a source for each constant. OpenCutter's facts partly come from analyzing Silhouette's firmware, so prefer your
  own measurement of them.

## 8. Risks

- **Permanent changes.** `FB` and `TB72` rewrite calibration ([notes][c-perm]). OpenCutter's
  [never-send list][oc-never] adds rename, diagnostics and more. Record `FA` and `TB71` before the first cut.
- **Firmware path.** Firmware updates are a [raw stream of `S…` lines with no handshake][c-fw] on a Portrait 3. Never pass
  arbitrary bytes or files to the port. Send only from an allowlist.
- **Parser quirks.** OpenCutter reports that unknown escapes [swallow following bytes][oc-never] and that swapped area corners
  mirror later coordinates.
- **Physical harm.** Wrong depth or force cuts the mat or strip. A wrong width can drive the carriage to its limit on a
  24-inch machine. `TF`, `TG`, `FN0` and mark searches move parts, so they are not queries.
- **Buffered motion** continues after a crash or lost link.
- **Firmware variation.** Sources cite Cameo 4 V1.20 and V5.05. Yours is unknown; gate features on the `FG` reply.
- **Swapped axes.** Coordinates are feed axis first. Test with a pen and an asymmetric shape.

## Suggested build order (recommendation)

1. **Enumerate.** List sysfs for `0b4d:1139`; show descriptor, bound driver and permissions. Sends nothing.
2. **Read-only identity.** `1b 05`, then `FG`, `1b 15`, `TB71`, `FA`. Save replies as fixtures. Refuse unknown models.
3. **Simulator and dry run.** Command encoder, allowlist, range checks, and a fake transport. No raw passthrough.
4. **SVG to paths.** Flatten, place, clip; preview as SVG and as readable GPGL.
5. **Motion with no tool fitted.** 12-inch mat, tool-up `M` box only, hand on the power button.
6. **Pen.** An asymmetric 25.4 mm test shape; measure scale and orientation.
7. **Blade.** Scrap vinyl, holder 1, low force and speed, then AutoBlade depth.
8. **24-inch mat** with `TG9` and `FM1`, starting well inside the edges.
9. **Bluetooth Classic**, repeating steps 2, 5 and 6; BLE only if Classic fails or macOS matters.
10. **Later:** DXF, holder 2, registration marks, `.studio3`.

## Open questions and how to settle them

| Question | Experiment |
|---|---|
| Descriptor and `usblp` binding for `1139` | `lsusb -v -d 0b4d:1139`; `ls /dev/usb`; `dmesg` |
| Firmware version and exact `FG` text | Step 2 |
| Pro's Bluetooth: Classic, BLE or both | `bluetoothctl` scan; note names and `00:`/`C0:` addresses. `bluetoothctl info` for services. Then RFCOMM channel 1: `1b 05` and `FG` only |
| Is pairing needed, and any PIN | Try RFCOMM unpaired, then paired on the Classic address; record prompts |
| If neither link works | Capture Studio on Windows through a USB Bluetooth adapter with [USBPcap and Wireshark][bp-cap] |
| Does `1b 09` stop a cut | Pen, long slow lines, one small batch buffered; send it; time the stop. Power button ready |
| Smooth streaming | Pen; compare wait-for-ready at pen-up only, against 1024-byte chunks; watch for dots and lost data |
| Is `FM1` needed; true width | No tool; `TG9`, read `U`; then `FM1`, read `U`. OpenCutter predicts [12200,11800 then 12200,12200][oc-pro-u] |
| Overcut step size | Pen; `FF0`, `FF5` and `FF9` on one square; measure |
| Holder 2 force scale | Scale or gauge under the tool. Avoid until needed |
| What `1b 04` changes | Compare status, `U` and `FA` before and after; otherwise omit it |

## Sources and access notes

Code links are pinned to commits read on 2026-12-24. User reports in issue trackers are first-hand but unverified.

- The Cameo 4 Pro manual and spec sheet are Silhouette documents served from store file hosts that I could not tie to
  Silhouette. The force figures were also read on Silhouette's own site.
- Graphtec's official command list, [bundled by inkscape-silhouette][gpgl], covers CraftROBO Pro and CE5000 machines, not
  Silhouette models. It defines `M`, `D`, `J`, `!`, `FC`, `\`, `Z` and `BZ`, but not `FX`, `TG`, `TF`, `TJ` or `TB`.
  A 200-page [scanned Graphtec manual][gpgl-manual] has no text layer; I did not read it.
- Several Silhouette support articles returned 404, including a dedicated Bluetooth-compatibility article.
- The GNU GPL FAQ site did not respond; the license text itself is cited instead.

[g-ids]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L145-L166
[g-mats]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L134-L142
[g-codes]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L186-L210
[g-toolcodes]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L212-L219
[g-pro]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L255-L264
[g-units]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L355-L388
[g-tool]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L406-L442
[g-write]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L779-L801
[g-safe]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L860-L879
[g-status]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L936-L950
[g-tools]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L952-L966
[g-init]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L991-L1051
[g-version]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1053-L1055
[g-mat]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1057-L1094
[g-setup]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1189-L1235
[g-depth]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1294-L1308
[g-track]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1313-L1322
[g-cmds]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1372-L1390
[g-axes]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1443-L1454
[g-reg]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1586-L1613
[g-end]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1672-L1689
[t-ep]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Transport.py#L53-L61
[t-bt]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Transport.py#L116-L124
[ble-uuid]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/BLETransport.py#L39-L48
[ble-retry]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/BLETransport.py#L426-L448
[c-escs]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L52-L56
[c-query]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L336-L341
[c-perm]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L391-L407
[c-pro]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L469-L497
[c-fw]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L499-L503
[is-be]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/beutil.py#L9-L45
[is-bezier]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/doc/Graphtec_Bezier_Splines_and_Physical_Observations.md?plain=1#L5-L25
[is-usbprint]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/docs/cameo4-usbprint-observations.md?plain=1#L14-L81
[is-udev]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette-udev.rules#L5
[is-guide]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/USERGUIDE.md?plain=1#L88-L122
[gpgl]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/doc/GP-GL.pdf
[gpl]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/LICENSE#L62-L71
[gpgl-manual]: https://github.com/Snow4DV/graphtec-gp-gl-manual/tree/f6854822c37562ca5debce59c1c072cd6511218b
[is53]: https://github.com/fablabnbg/inkscape-silhouette/issues/53#issuecomment-382555349
[is72-no]: https://github.com/fablabnbg/inkscape-silhouette/issues/72#issuecomment-455716402
[is88]: https://github.com/fablabnbg/inkscape-silhouette/issues/88
[is136]: https://github.com/fablabnbg/inkscape-silhouette/pull/136
[is216]: https://github.com/fablabnbg/inkscape-silhouette/issues/216
[is216-stop]: https://github.com/fablabnbg/inkscape-silhouette/issues/216#issuecomment-1305325718
[is216-studio]: https://github.com/fablabnbg/inkscape-silhouette/issues/216#issuecomment-1310229668
[is216-bt]: https://github.com/fablabnbg/inkscape-silhouette/issues/216#issuecomment-1304571950
[nix-cups]: https://github.com/NixOS/nixpkgs/blob/nixos-unstable-small/nixos/modules/services/printing/cupsd.nix
[is239]: https://github.com/fablabnbg/inkscape-silhouette/issues/239
[is375]: https://github.com/fablabnbg/inkscape-silhouette/pull/375
[is375-ble]: https://github.com/fablabnbg/inkscape-silhouette/pull/375#issuecomment-4887759429
[is382]: https://github.com/fablabnbg/inkscape-silhouette/pull/382
[is392]: https://github.com/fablabnbg/inkscape-silhouette/pull/392
[is403]: https://github.com/fablabnbg/inkscape-silhouette/issues/403
[oc-gatt]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L45-L79
[oc-size]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L114-L129
[oc-busy]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L144-L155
[oc-status]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L213-L225
[oc-tools]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L291-L320
[oc-fg]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L360-L364
[oc-units]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L417-L430
[oc-cmds]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L445-L465
[oc-fm]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L490-L509
[oc-never]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L511-L560
[oc-example]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L630-L642
[oc-stop]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L644-L728
[oc-pro]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L920-L949
[oc-pro-u]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/src/opencutter/machines/cameo4_plus_pro.py#L97-L112
[oc-tested]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/README.md?plain=1#L45-L56
[ps-models]: https://github.com/Vollstrecker1981/plotstudio/blob/36666faf9c4034bd39d9d077b0a3f69536c3d027/README.md?plain=1#L78-L90
[ps-bt]: https://github.com/Vollstrecker1981/plotstudio/blob/36666faf9c4034bd39d9d077b0a3f69536c3d027/src/engine/bluetooth.ts#L8-L51
[ps-addr]: https://github.com/Vollstrecker1981/plotstudio/blob/36666faf9c4034bd39d9d077b0a3f69536c3d027/src/core/bluetooth.ts#L2-L3
[ps-usb]: https://github.com/Vollstrecker1981/plotstudio/blob/36666faf9c4034bd39d9d077b0a3f69536c3d027/src/engine/transport.ts#L31-L64
[ps-lp]: https://github.com/Vollstrecker1981/plotstudio/blob/36666faf9c4034bd39d9d077b0a3f69536c3d027/src/engine/transport.ts#L73-L100
[bp-usb]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/docs/PROTOCOL.md?plain=1#L8-L17
[bp-bt]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/docs/PROTOCOL.md?plain=1#L19-L39
[bp-le]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/docs/PROTOCOL.md?plain=1#L53-L59
[bp-so]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/docs/PROTOCOL.md?plain=1#L104
[bp-open]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/docs/PROTOCOL.md?plain=1#L154-L155
[bp-cap]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/docs/HARDWARE-DAY.md?plain=1#L50-L60
[bp-studio]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/docs/ROADMAP.md?plain=1#L145
[sw-usb]: https://github.com/Thulrus/swivel/blob/c6dd1060631c592534710b24f80a46d53e654801/docs/PROPOSAL.md?plain=1#L18-L27
[sw-win]: https://github.com/Thulrus/swivel/blob/c6dd1060631c592534710b24f80a46d53e654801/docs/HARDWARE.md?plain=1#L39-L46
[sil-bt]: https://github.com/racxusdev/Sillinux/blob/63b8d5d0fc28b1719a4a307b2b52d0e15200ec16/crates/silhouette-driver/src/bt.rs#L1-L10
[pys-pro]: https://github.com/mossblaser/py_silhouette/blob/d0f27fa6a72b93a4665449a212c4085c71d9a97a/py_silhouette/device.py#L297-L310
[pys-force]: https://github.com/mossblaser/py_silhouette/blob/d0f27fa6a72b93a4665449a212c4085c71d9a97a/py_silhouette/device.py#L46-L48
[pys-speed]: https://github.com/mossblaser/py_silhouette/blob/d0f27fa6a72b93a4665449a212c4085c71d9a97a/py_silhouette/device.py#L51-L53
[pys6]: https://github.com/mossblaser/py_silhouette/issues/6
[vish]: https://github.com/vishnubob/silhouette
[robocut]: https://github.com/Timmmm/robocut/tree/0f0311abd8c0848ba619505d687dd1842aee0613
[s3]: https://github.com/zaydmulani09/studio3svg/blob/e8c3a58c3f9ddce0291cc04c2087c658acc748f5/README.md?plain=1#L65-L84
[s3-spec]: https://github.com/zaydmulani09/studio3svg/blob/e8c3a58c3f9ddce0291cc04c2087c658acc748f5/SPEC.md
[usblp-ids]: https://github.com/torvalds/linux/blob/b38e53cbfb9d84732e5984fbd73e128d592415c5/drivers/usb/class/usblp.c#L1458-L1467
[usblp-open]: https://github.com/torvalds/linux/blob/b38e53cbfb9d84732e5984fbd73e128d592415c5/drivers/usb/class/usblp.c#L429-L443
[usblp-poll]: https://github.com/torvalds/linux/blob/b38e53cbfb9d84732e5984fbd73e128d592415c5/drivers/usb/class/usblp.c#L497
[usblp-write]: https://github.com/torvalds/linux/blob/b38e53cbfb9d84732e5984fbd73e128d592415c5/drivers/usb/class/usblp.c#L744-L767
[usbfs-h]: https://github.com/torvalds/linux/blob/b38e53cbfb9d84732e5984fbd73e128d592415c5/include/uapi/linux/usbdevice_fs.h#L189-L217
[udev-lp]: https://github.com/systemd/systemd/blob/82d27c00b71e454641f6567fa7671116ad7599f5/rules.d/50-udev-default.rules.in#L88-L93
[udev-73]: https://github.com/systemd/systemd/blob/82d27c00b71e454641f6567fa7671116ad7599f5/rules.d/73-seat-late.rules.in#L15-L18
[nix-extra]: https://github.com/NixOS/nixpkgs/blob/3f1259cfc05f3c961aea27bc3bc79345aad69647/nixos/modules/services/hardware/udev.nix#L269-L280
[nix-pkgs]: https://github.com/NixOS/nixpkgs/blob/3f1259cfc05f3c961aea27bc3bc79345aad69647/nixos/modules/services/hardware/udev.nix#L244-L255
[go-usb]: https://github.com/samuel/go-usb/tree/850edbd75caa584c35df528594f51ef419971f06
[go-usb-req]: https://github.com/samuel/go-usb/blob/850edbd75caa584c35df528594f51ef419971f06/README.md?plain=1#L58-L75
[go-usbfs]: https://github.com/rafaelmartins/usbfs/tree/010d15c32e511d2ee012fd591d5060e64d0a212a
[gousb]: https://github.com/google/gousb/blob/70cf9cf0f68a097d5250545e6d7aeed00e174844/README.md?plain=1#L38-L42
[xsys]: https://github.com/golang/sys/blob/cbc2f6131de562a16438d9f5b56a35495326bf55/unix/syscall_linux.go#L534-L564
[tinybt]: https://github.com/tinygo-org/bluetooth/tree/d5f35a92eb9223923ed53a6493ee4df6e8a7804b
[tinybt-gatt]: https://github.com/tinygo-org/bluetooth/blob/d5f35a92eb9223923ed53a6493ee4df6e8a7804b/gattc_linux.go#L282-L369
[tinybt-classic]: https://github.com/tinygo-org/bluetooth/blob/d5f35a92eb9223923ed53a6493ee4df6e8a7804b/README.md?plain=1#L203-L209
[muka]: https://github.com/muka/go-bluetooth
[goble]: https://github.com/go-ble/ble
[canvas]: https://github.com/tdewolff/canvas/tree/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a
[canvas-parse]: https://github.com/tdewolff/canvas/blob/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a/path.go#L1995
[canvas-flat]: https://github.com/tdewolff/canvas/blob/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a/path.go#L1447-L1448
[canvas-svg]: https://github.com/tdewolff/canvas/blob/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a/svg.go#L1050-L1117
[oksvg]: https://github.com/srwiley/oksvg/tree/de4b483dcb4878303d42ac37a14b462ef48a3352
[oksvg-list]: https://github.com/srwiley/oksvg/blob/de4b483dcb4878303d42ac37a14b462ef48a3352/doc/SVG_Element_List.txt
[dxf]: https://github.com/yofu/dxf/tree/b17aa67668c3d3b320722e825e4c4fbccf28e457
[cgo]: https://pkg.go.dev/cmd/cgo
[gor]: https://goreleaser.com/limitations/cgo/
[usc]: https://www.law.cornell.edu/uscode/text/17/102
[sa-pro]: https://www.silhouetteamerica.com/cameo-pro
[sa-spec]: https://cdn.shopify.com/s/files/1/0224/5205/files/Silhouettte_Cameo_4_Pro_24_Spec_Sheet.pdf
[sa-manual]: https://cdn.shopify.com/s/files/1/0229/1646/4718/files/cameo-4-pro-en.pdf
[sa-bt]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000275242
[sa-usbstick]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000280291-cameo-3
[sa-dxf]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000276938

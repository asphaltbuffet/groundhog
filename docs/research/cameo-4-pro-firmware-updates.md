# Firmware updates for the Cameo 4 Pro

Date: 2026-12-25. Desk research for [issue #8][i8]. Nothing was sent to a cutter, and no firmware or installer was
downloaded or run (two download links were checked with HTTP `HEAD` only).

Labels: **Confirmed** = read in the cited source. **Inferred** = my reasoning from cited facts.
**Unknown** = no adequate source found. "Confirmed" for a third-party project means only that the project says so.

## Short answer

- **V1.20 is the newest version Silhouette lists for a Pro.** Its [Cameo 4 Pro firmware page][rn-pro] ends at
  `1.20/5.05`. **V5.05 is the same release on a second numbering line**, not a newer one. Pro numbering is not
  separate: the Cameo 4, 4 Plus and 4 Pro pages list the same three versions.
- **A program can check, but only by scraping.** That page is public server-rendered HTML at a predictable URL. I found
  no documented feed or API, and Silhouette lets sibling pages go stale. Good enough for "newer version listed", not for
  "you are up to date".
- **Upgrades run from Silhouette Studio or a standalone updater,** on Windows or macOS. I found no Linux tool.
- **Recovery is only partly documented.** Silhouette's "Bricked Firmware" article has a Cameo 4 section, but it just
  says to run the updater again. It does not name the Pro or cover a machine that no longer connects.
- **The upgrade protocol is undocumented,** and the two third-party accounts of it differ. Not a basis for writing an
  upgrader.

## Is V1.20 current?

| Claim | Label | Evidence |
|---|---|---|
| Newest listed Pro version is `1.20/5.05` | Confirmed | [Pro page][rn-pro]; earlier entries are `1.18/5.03` and `1.19/5.04` |
| Cameo 4 and 4 Plus list the same versions | Confirmed | [Cameo 4][rn-c4], [Cameo 4 Plus][rn-plus] |
| Silhouette ships the lines in pairs | Confirmed | Studio 4.4.945 "Added Cameo 4 Firmware [1.18 and 5.03][rn-945]". The Portrait 3 is paired too: [`1.05/5.02`][rn-p3] |
| The Pro gets "Cameo 4" firmware | Confirmed | Studio 4.4.455 added "Firmware 1.13 for Cameo 4", which [fixed cut offsets on the Cameo 4 Pro][rn-455] |
| Same image for all three models, on both lines, with a stored model variant | Confirmed as a claim | [OpenCutter][oc-pro], from its analysis of firmware shipped with Studio; I did not check it |
| V1.20 is in use on plain Cameo 4s as well | Confirmed | [User log, December 2026][is412]: `CAMEO 4 V1.20` |
| The owner's V1.20 is up to date | Inferred | It matches the newest listed version on its line, and [Studio's release notes][rn-ss], read through 5.0.574 (15 December 2026), name nothing newer |
| Why there are two lines | Unknown | Silhouette does not say. A hardware revision is a plausible guess. OpenCutter reports the V1 and V5 lines [run the same command handlers][oc-v1] |

So compare versions **only within the same major number**. A naive comparison would tell every V1.20 owner to install
V5.05. Whether that would even be possible, or safe, is unknown.

The three entries are all dated 4 July 2024. That looks like the day the page was filled in, not a release date, since
Studio 4.4.945 carried 1.18 and 5.03 in [April 2022][rn-945].

## Where versions are published, and whether a program can check

| Place | What it gives | Fit for a program |
|---|---|---|
| [`/software/release-notes/id/29`][rn-pro] | Pro versions and change notes | Best available. Each release is `<div id="1.20/5.05" class="general-wrapper">` |
| [Studio release notes][rn-ss] | Which Studio release added which firmware, in free text | Poor: wording varies, and it never mentions 1.19 or 1.20 |
| [Support article][sa-fw] | Links to standalone updaters | Poor: no Cameo 4 version is stated |
| [Studio's Send panel][sa-fw] | Installed version, and "Update Now" when an update exists | Not usable from Linux |
| [Silhouette Japan downloads][jp] | A standalone Portrait 2 updater | No Cameo 4 firmware found |

**Confirmed on 2026-12-25:** the Pro page returned HTTP 200 without login, cookies or JavaScript, including to a plain
non-browser user agent. The response was about 190 KB.

Reasons not to trust it fully:

- **It goes stale (Confirmed).** The [Cameo 5 page][rn-c5] stops at 1.04, yet Studio 5.0.523 shipped
  [Cameo 5 Series firmware 1.07][rn-523] in August 2026. The Pro page could lag in the same way.
- **It is not a contract (Inferred).** The numeric ID and markup belong to a store site and can change without notice.
  The Internet Archive returned no copy, so I could not measure how stable the URL has been.
- **Terms were not reviewed.** `robots.txt` returned 403, so the site's crawling rules are unknown.

There is a small precedent: Homebrew finds new Studio versions by [matching a pattern on Silhouette's web page][brew],
rather than using a feed. How Studio itself learns of updates is not documented. A [Silhouette School post][ss-where]
says firmware and software updates are tied together, and Studio's notes speak of firmware being "added" to a release.
I infer the images ship inside Studio, which fits [OpenCutter][oc-src] and the [Portrait 3 observation][c-fw] below.

## How an upgrade works

**Studio (Confirmed).** Connect the machine, open the Send panel and click ["Update Now"][sa-fw]. Do not disconnect or
power off; Studio shows "Ready" when done. Studio's notes say an update [can take 20 minutes][rn-523]. The support
article says checks cannot be disabled, but Studio 5.0.556 has since [added a skip option][rn-556].

**Standalone updater (Confirmed).** The [support article][sa-fw] links a Windows ZIP and a macOS DMG for the "Cameo 4".
Close Studio, run "Silhouette Firmware Update" and follow the prompts.

- Windows: `https://d62nvtdcnsm38.cloudfront.net/Silhouettemachinesguidelines/Cameo%204%20Firmware.zip`
  (server date 24 January 2025)
- macOS: `https://medias3.silhouettedesignstore.com/CAMEO_4_FMUP_M_V105.dmg` (server date 23 July 2026)

Cautions:

- The version inside each file is **Unknown**. The macOS name suggests V1.05, older than V1.20 (Inferred). Another
  Silhouette article calls this download a [firmware **downgrade**][sa-c4]. Do not present it as "the latest".
- The article does not say whether it accepts a Pro.
- Silhouette School says standalone downloads [are no longer offered][ss-where]. The support links still respond, so
  they look like a repair tool rather than the normal route.

**Bluetooth: conflicting.** Studio's notes say Bluetooth firmware updates were [enabled "for machines"][rn-735] in
2023, without naming models. An older [third-party guide][secrets] says USB only. USB is the safer reading for a Pro.

## Recovery from a failed upgrade

Silhouette's [Firmware Troubleshooting article][sa-fw] (modified 23 July 2026) has a "Bricked Firmware" section:

| Model | Documented recovery |
|---|---|
| Cameo 2, Cameo 3 | Detailed: hold the power button while plugging in power until the screen turns light blue, then send two `.bin` files with a Windows tool, `send2cutter` |
| Cameo 4 | Run the standalone updater. No forced-update mode, no expected screen, no fallback |
| Cameo 4 Pro | **Not mentioned** |

- **Confirmed:** there is an official repair step for the Cameo 4, including for an update search that never ends.
- **Inferred:** it probably covers the Pro, if OpenCutter is right about the shared image.
- **Unknown:** whether it works on a machine that no longer appears on USB, and whether the family has a boot mode like
  the Cameo 3's. Do not try the Cameo 3 steps or files on a Pro.
- The Cameo 4 steps also disagree on whether to start with USB unplugged or connected.

## What is known about the upgrade protocol

| Source | Claim | Limits |
|---|---|---|
| [inkscape-silhouette notes][c-fw] | Portrait 3, V1.01 to V1.04: Studio streams `Portrait3_V104_R0001.S` as `S{address}{data}` lines, with no handshake | One [accidental Wireshark capture][is179]; a different model |
| [OpenCutter never-send list][oc-never] | `ESC 11` reports the version and arms the update path, `ESC 12` enters download mode, `ESC 13` ends the download and installs the image; S-record lines are image data | Listed as things never to send. The section applies one list to all models and does not say how each entry was established |

- **Confirmed:** both describe S-record text as the payload.
- **They conflict on the handshake.** Model, firmware version or an incomplete capture could explain it; none is tested.
- **Unknown for the Pro:** checksums, signing, model checks, flow control, whether an interrupted transfer leaves the
  old image intact, and what happens if a V5 image goes to a V1 machine.
- **Safety consequence (Inferred):** the capture suggests that some machines may treat S-record lines on the normal
  data channel as an upgrade. This supports the existing rule to send only allowlisted commands. Keep using `FG` for
  the version, never `ESC 11`.

## What this means for "Firmware checking and upgrading"

[Issue #25][i25] assumes groundhog checks and points to Silhouette's updater, and upgrades only if a recovery path is
documented. The evidence supports that assumption:

1. **Do not upgrade from groundhog.** The recovery path is too thin for a Pro, and needs Windows or macOS anyway.
2. **Checking is feasible.** The simplest reliable form is a built-in table (`V1.x` latest known 1.20, `V5.x` latest
   known 5.05) with the date it was checked, plus a link to the Pro page. This needs no network.
3. **If an online check is wanted,** make it opt-in, parse only the paired version IDs, compare within the installed
   major number, and report "could not check" on any surprise. Say "no newer version listed", not "up to date".
4. **Point users to Studio's Send panel** for upgrades, not to the standalone files.
5. For the owner's V1.20, there is **nothing to upgrade to** that Silhouette lists.

## Still unknown

- What separates the V1 and V5 lines, and whether a machine can move between them.
- What versions the standalone updaters contain, and whether they accept a Pro.
- Whether a Pro can be recovered when it no longer connects. Only Silhouette support can answer this safely.
- Whether Silhouette will keep the Pro page updated.

[i8]: https://github.com/asphaltbuffet/groundhog/issues/8
[i25]: https://github.com/asphaltbuffet/groundhog/issues/25
[rn-pro]: https://www.silhouetteamerica.com/software/release-notes/id/29
[rn-c4]: https://www.silhouetteamerica.com/software/release-notes/id/14
[rn-plus]: https://www.silhouetteamerica.com/software/release-notes/id/28
[rn-p3]: https://www.silhouetteamerica.com/software/release-notes/id/31
[rn-c5]: https://www.silhouetteamerica.com/software/release-notes/id/33
[rn-ss]: https://www.silhouetteamerica.com/software/release-notes/id/3
[rn-455]: https://www.silhouetteamerica.com/software/release-notes/id/3#4.4.455
[rn-945]: https://www.silhouetteamerica.com/software/release-notes/id/3#4.4.945
[rn-735]: https://www.silhouetteamerica.com/software/release-notes/id/3#4.5.735
[rn-523]: https://www.silhouetteamerica.com/software/release-notes/id/3#5.0.523
[rn-556]: https://www.silhouetteamerica.com/software/release-notes/id/3#5.0.556
[sa-fw]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000275949-firmware-troubleshooting
[sa-c4]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000278403-cameo-4-troubleshooting
[jp]: https://product.silhouettejapan.co.jp/various-download/
[ss-where]: https://www.silhouetteschoolblog.com/2026/09/where-to-find-silhouette-studio.html
[secrets]: https://silhouette-secrets.com/2022/02/09/silhouette-connection-troubleshooting-updated-2-9-22/
[brew]: https://github.com/Homebrew/homebrew-cask/blob/97aa9930c3a26b5c0afea28ad6885e49940e9acc/Casks/s/silhouette-studio.rb
[c-fw]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L499-L503
[is179]: https://github.com/fablabnbg/inkscape-silhouette/pull/179
[is412]: https://github.com/fablabnbg/inkscape-silhouette/issues/412#issuecomment-7406242324
[oc-src]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L20-L26
[oc-never]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L511-L560
[oc-v1]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L897-L900
[oc-pro]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L920-L949

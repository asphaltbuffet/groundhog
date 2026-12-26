# Cameo 4 Pro calibration, maintenance, test cut and self-test

Date: 2026-12-25. Reading only; nothing was sent to a cutter. Builds on
[the communication research](cameo-4-pro-communication.md).

Labels: **Confirmed** = read in the cited source. **Inferred** = my reasoning from cited facts.
**Unknown** = no adequate source found. Silhouette publishes no commands, so every command here comes from
open-source notes; "confirmed" for a command means the source says so, not that it was tried on a Pro.

## Short answer

- **I found two documented calibrations of the cutter itself, and Studio runs both:** Distance Adjustment (scale of each axis) and Print &
  Cut calibration (registration mark offset, out of scope here). The matching commands, `FB` and `TB72`, are reported to
  write permanent memory. groundhog can get the first one's effect by scaling coordinates itself.
- **There is no separate AutoBlade calibration that I could find.** The blade is set for each job with a known command
  (`TF`). Care, cleaning and a reset to zero are done by hand.
- **All maintenance is by hand**, mostly with the power off. No maintenance step needs a cutter command, except that
  Studio can toggle the media sensor, which is a stored setting.
- **Studio's test cut is a 10 mm square with a triangle inside**, triangle first. It is an ordinary cut job.
- **No built-in panel self-test is documented.** The Pro manual has none. groundhog's self-test must be its own: read-only
  queries, then an optional tool-up motion.

The [Pro manual][manual] covers loading, manual blade setting and replacing the crosscutter, but no calibration, cleaning
or self-test. It mentions the test cut once (page 29). The rest comes from Silhouette support articles, which are for all
models unless noted.

## Procedures

"Stored" means it changes something kept in the cutter after power-off.

| Procedure | Applies to | Done by | Commands known? | Stored? |
|---|---|---|---|---|
| **Calibration** | | | | |
| [Distance Adjustment][sa-further] | All models; Pro not named | Studio, then a ruler | `FB` writes, `FA` reads; test lines are ordinary `M`/`D` ([notes][c-cal]) | **Yes**, `FB` ([notes][c-store], [OpenCutter][oc-stored]) |
| [Print & Cut calibration][sa-pnc] (out of scope) | All models; AutoBlade in holder 1 | Studio, then a ruler | `TB70` cuts the cross, `TB72` writes, `TB71` reads ([notes][c-store]) | **Yes**, `TB72` |
| **Blades** | | | | |
| Automatic AutoBlade depth ([manual][manual], p. 20) | Pro, holder 1 | Cutter, told by software | Yes, `TF<0-10>,1` ([OpenCutter][oc-tf]) | No stored setting reported; the blade stays where set |
| Manual blade setting ([manual][manual], p. 20) | Pro | Hand, in the socket or handheld tool | None needed | No |
| [AutoBlade reset to zero and tip check][sa-blade-ts] | AutoBlade | Hand | None needed | No |
| [Clean blade and cap][sa-blade] | AutoBlade | Hand | None needed | No |
| [Replace a dull blade][sa-blade] | All blades | Hand | None needed | No |
| **Machine care** | | | | |
| [Carriage reset][sa-conn]: slide side to side | All models | Hand, power off | None needed | No |
| [Clear a roller bar obstruction][sa-load] | All models | Hand, power off | None needed | No |
| [Inspect or replace the cutting strip][sa-strip] | Roll-through models | Hand, unplugged | None needed | No |
| Replace the crosscutter cartridge ([manual][manual], p. 28) | Pro | Hand | None needed | No |
| [Clear the loading sensor; toggle the media sensor][sa-c4] | Cameo 4 | Hand, plus a Studio toggle | `TN`, by [OpenCutter][oc-stored]; values not given | **Yes**, `TN` |
| [Power cycle][sa-power] | All models | Hand | None needed | No |
| [Replace the mat][sa-mats] when it no longer holds | Mats | Hand | None needed | No |
| **Checks** | | | | |
| [Test cut][sa-test] | All models | Studio's Test button; position with arrows | Yes, an ordinary job | No |
| [Track test][sa-load]: feed the mat in and back | Pro named in the article | Cutter's arrows or Studio | Arrow keys, `1b 00 <n>` ([notes][c-keys]); see warning | No |
| [Power test][sa-pwr]: plug in while holding power | All models | Hand | None needed | No, but see warning |
| Firmware version ([Studio's Send panel][sa-fw]) | All models | Software | Yes, `FG` | No |
| Built-in panel test pattern | None found | | | |

## Evidence

### Distance Adjustment (scale)

- **Confirmed:** in Studio, right-click the machine, choose Distance Adjustment, print a page, cut test lines, measure
  A-B and 1-2, and move two sliders in percent. Setting them to 0.00% resets it. Silhouette calls the fault
  "incredibly rare" and advises against using this unless told to ([article][sa-further]).
- **Confirmed in notes:** `FB<carriage>,<roller>` uses hundredths of a percent, so `FB200,134` is +2% and +1.34%, and
  [is stored permanently][c-store]. `FA` [reads it back][c-fa]. OpenCutter separately calls `FB` the stored
  ["distance adjustment"][oc-stored], which ties it to this Studio feature.
- **Hazard, confirmed in the capture:** the recorded calibration cut [begins and ends with `FB0,0`][c-cal]. Replaying it
  would erase the stored correction (inferred), so groundhog must not copy it. The capture is from an unnamed machine.
- **Inferred:** the article says the marks should be "exactly 20.0 mm" apart, but the captured lines are 4000 units
  apart, which is 200 mm at 20 units per mm. That is probably a typo for 20.0 cm. A long baseline is better anyway:
  a 0.25 mm reading error is 1.25% over 20 mm but 0.125% over 200 mm.
- **Inferred:** if `FA` is not `0,0` on this cutter, a groundhog correction adds to the stored one. Record `FA` with each
  correction and warn if it changes.

### AutoBlade

- **Confirmed:** the blade adjusts itself when a job is sent ([manual][manual]). OpenCutter describes `TF` as driving the
  carriage to [a station on the left][oc-tf] and taking a few seconds. It moves the machine, so it is not a query.
- **Confirmed (Portrait 4, not Cameo 4):** the cutter [skips the adjustment][bp-tf] when it believes the depth is already
  set. **Inferred:** a blade turned by hand or swapped could then be at the wrong depth. Unknown on a Pro.
- **Confirmed:** `TF` can miss. A Portrait 2 [landed on the wrong number][is403] until `J1` was sent first. The indicator
  window is the check; no query for the actual depth is known.
- **Confirmed, reset by hand** ([article][sa-blade-ts]): push hard on the edge of the bottom to return to zero, keeping
  clear of the center hole, then step up until the tip can just be felt. Silhouette gives this as fault-finding.
- **Confirmed, cleaning** ([article][sa-blade]): remove the blade; unscrew the white cap with the adjustment tool; clear
  debris with a soft brush or canned air; refit finger-tight. No soaking. A swab with 91% isopropyl alcohol is allowed on
  the metal tip. Do it every few projects, or right after fibrous material.
- **Confirmed, replace** when cuts stay jagged or incomplete after cleaning and higher settings
  ([article][sa-blade]). No cut count or distance is given.
- **Confirmed, wrong depth or clicking:** check that the blade is fully seated, the cap is straight and tight, there is no
  debris, and the carriage does not need a reset ([article][sa-blade]).

### Carriage, rollers, strip

- **Confirmed, carriage reset:** power off, slide the carriage fully each way three times, leave it on the right, power
  on. It should return quickly to its start ([connection][sa-conn], [blade][sa-blade-ts]). A slow move toward the center
  suggests a home sensor fault. The [cutting article][sa-cut] instead ends with the carriage on the left, pressed down
  and back to seat it. It also says to unplug first.
- **Confirmed, stiff carriage:** a little graphite lubricant on a paper towel, wiped on the bar; never sprayed on the bar
  or carriage. The up-and-down check of the holder is [for holder 1 only][sa-cut].
- **Confirmed, rollers:** power off, set the lock lever to lock, turn the bar with your palms, remove any obstruction with
  tweezers ([article][sa-load]). On a Pro, line up the pinch roller with the material edge.
- **Unknown, cleaning rollers or the body:** I found no written Silhouette advice. The [maintenance article][sa-maint] is
  only a [video][yt], which I could not read. Third-party tips are not Silhouette's.
- **Confirmed, strip:** dents are normal; heavy fraying means force or depth is too high. Replace it only if it affects
  results ([article][sa-strip]). The [instructions][strip-pdf] start with both cables disconnected.

### Test cut

- **Confirmed:** Silhouette describes [a small square and triangle][sa-test], placed with the arrow buttons. Its aim is the
  lowest blade and force combination that works. It gives no size.
- **Confirmed (second-hand):** inkscape-silhouette states [Studio's path][is-testcut]: a 10 mm square with a centered
  triangle about 6.4 mm wide and 5.6 mm high, 1.5 mm in from the start point, cut triangle first, each closed path
  overlapping by 1 mm on both sides of its start. OpenCutter independently uses [10 mm, triangle first][oc-testcut], with
  slightly different triangle corners. BladePilot uses [12 mm][bp-testcut].
- **Inferred:** nothing is stored, because the job uses only per-job settings and `M`/`D`. Where the outside is cut last,
  the inner piece is cut while still held.

### Self-test

- **Confirmed:** the Pro manual has no panel self-test, test pattern or factory reset. One targeted web search found none
  either. Hidden key combinations are **unknown**.
- **Warning, power test:** holding the power button while plugging in is, on the Cameo 2 and 3, also Silhouette's step for
  [loading firmware][sa-fw]. Silhouette's test only checks that a light comes on. Treat it as a support step, not a
  self-test.
- **Warning, arrow commands:** `1b 00 <n>` keeps [moving until a second command stops it][oc-esc]. A lost link would leave
  it moving (inferred). Use the cutter's own arrows, or bounded `M` moves.
- **Warning, diagnostics:** OpenCutter reports that `FP` [unlocks stored settings][oc-diag] and can hang the parser. Never
  use it as a self-test.
- **Precedent:** OpenCutter has [`dry-run`][oc-tests] (motion, tool always up), `pen-test` (20 mm square) and `cut-test`
  (one-inch square), for the plain Cameo 4 only.

### How other open-source drivers correct output

| Project | Method | Written to the cutter? |
|---|---|---|
| [gerber2graphtec][g2g] | 2x2 matrix on coordinates, for scale and skew | No |
| [Inkcut][inkcut] | Per-device X and Y scale, [applied to the job][inkcut-use] | No |
| [BladePilot][bp-corr] | X/Y offset per machine in its own settings, read from a [printed-corner alignment test][bp-align]; no scale | No |
| inkscape-silhouette | X/Y offset options only; reads and logs [`TB71` and `FA`][is-fa] but does not apply them | No |
| OpenCutter | No correction found; [refuses `FB`, `TB70` and `TB72`][oc-stored] | No |

These entries are confirmed from source. None of the five was found to send `FB`. All that correct do so in the host.

## What this means for "Calibration, maintenance, self-test and test cut features"

These are recommendations, not findings.

1. **Calibration is feasible without `FB`.** Draw or cut two long perpendicular lines, ask for the measured lengths,
   store a scale per axis per cutter in config, and apply it to coordinates before clipping. Use a pen and a baseline near
   200 mm. Default to no correction, and suggest a remeasure before saving. Add an origin offset if wanted; skew can wait.
2. **Keep AutoBlade out of "calibration".** Offer a guided check: set a depth, then ask what the indicator window shows.
3. **Make maintenance a printed checklist**, with no commands. Cover blade, carriage, rollers, strip, mat and sensor, and
   link to Silhouette. Say "power off" first where Silhouette does.
4. **Test cut:** a 10 mm square with a triangle inside, triangle first, at a chosen position, with the job's own settings.
   Write original code from these dimensions. Generic closed-path overlap can replace Studio's exact path.
5. **Self-test in stages:** connection and status; `FG`, tools and `FA`; then, on confirmation, a tool-up `M` box with no
   tool fitted; then an optional pen square. Do not include `TF` in the query stage.
6. **Do not send:** `FB`, `TB70`, `TB72`, `TN`, `FP`, `1b 00 <n>`.

## Unknown

| Question | How to settle it |
|---|---|
| Is this cutter's `FA` already nonzero? | Read `FA` once |
| Does `FB` behave the same on a Pro? | Do not test; groundhog never sends it |
| Does a Pro skip `TF` when the depth is unchanged, even after a hand reset or blade swap? | Scrap material: send a depth, reset by hand, send it again, read the window |
| Does `TF` need `J1` just before it on a Pro? | Same session; compare the window reading |
| Is error linear and equal over 24 inches, and does it depend on mat or material? | Pen; measure 100, 200 and 500 mm on each axis |
| What does Silhouette's maintenance video say about rollers and dust? | Watch the [video][yt] |
| Does holder 2 have its own X/Y offset from holder 1? | Pen in 1 and a tool in 2; compare marks. No documented procedure found |

## Sources and access notes

Read 2026-12-25; code links are pinned to commits. Three standalone Silhouette articles (distance calibration, print and
cut calibration, cutting issue) return 404; their topics now live in the combined articles cited here. The manual is
hosted on a store file host. The full manual in Studio's Help menu was not available to me. inkscape-silhouette is used
for facts only; no code is copied.

[manual]: https://cdn.shopify.com/s/files/1/0229/1646/4718/files/cameo-4-pro-en.pdf
[sa-further]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000273896-further-troubleshooting
[sa-pnc]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000276219-print-and-cut-troubleshooting
[sa-blade]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000206321-blade-maintenance
[sa-blade-ts]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000276779-blade-troubleshooting
[sa-conn]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000275242
[sa-load]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000274700
[sa-cut]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000274699-cutting-troubleshooting
[sa-strip]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000206292-machine-cutting-strip
[strip-pdf]: http://www.silhcdn.com/m/d/replacing-cut-strip.pdf
[sa-c4]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000278403-cameo-4-troubleshooting
[sa-power]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000206351-power-cycling-the-machine
[sa-pwr]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000274500-power-troubleshooting
[sa-fw]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000275949-firmware-troubleshooting
[sa-test]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000206256-performing-a-test-cut-how-to-find-optimal-settings
[sa-mats]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000206379-silhouette-cutting-mats-overview
[sa-maint]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000206319-cutting-machine-maintenance
[yt]: https://www.youtube.com/watch?v=FrE41Z0XuBw
[c-fa]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L115-L118
[c-keys]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L347-L351
[c-cal]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L353-L388
[c-store]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/Commands.md?plain=1#L391-L407
[is-testcut]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/sendto_silhouette.py#L99-L116
[is-fa]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1033-L1044
[is403]: https://github.com/fablabnbg/inkscape-silhouette/issues/403
[oc-tf]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L459
[oc-esc]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L530
[oc-diag]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L534
[oc-stored]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L537-L543
[oc-testcut]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/src/opencutter/job/builder.py#L139-L146
[oc-tests]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/README.md?plain=1#L698-L700
[bp-tf]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/docs/PROTOCOL.md?plain=1#L93
[bp-testcut]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/README.md?plain=1#L81
[bp-align]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/crates/job/src/lib.rs#L247-L255
[bp-corr]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/README.md?plain=1#L68-L70
[g2g]: https://github.com/pmonta/gerber2graphtec/blob/ca2a3099f3e5746a6c9c511639892b7fe56a197a/README?plain=1#L10-L12
[inkcut]: https://github.com/inkcut/inkcut/blob/f61c9486819a32c59765c7812a5ad2093b03d4da/inkcut/device/plugin.py#L314-L315
[inkcut-use]: https://github.com/inkcut/inkcut/blob/f61c9486819a32c59765c7812a5ad2093b03d4da/inkcut/device/plugin.py#L591-L599

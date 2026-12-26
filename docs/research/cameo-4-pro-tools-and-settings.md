# Cameo 4 Pro tools, limits and starter settings

Date: 2026-12-25. Desk research for [issue #10][issue]. Nothing was sent to a machine.

Labels: **Confirmed** = read in the cited source. **Inferred** = my reasoning from cited facts.
**Unknown** = no adequate source found. As in the [communication notes](cameo-4-pro-communication.md), a confirmed
protocol fact usually means "this driver does it", not "Silhouette documents it".

## Short answer

| Tool | Holder | Expected code | Force `FX` | Speed `!` | Depth `TF` |
|---|---|---|---|---|---|
| AutoBlade | 1 (left) | 2 | 1 to 33 | 1 to 30 | 0 to 10, 0.1 mm steps |
| Rotary blade | 2 (right) | 5 | 1 to 33, far stronger per step | 1 to 30 | None; fixed blade, up to 1 mm |
| Pen, universal holder | 1 | 7 if it has a pen-type detection strip, probably 0 if it has none | 1 to 33; start near 7 to 10 | 1 to 30 | None |
| Engraver (passive tip) | 1 | No engraver code known: 7, another adapter's code, or 0 | 1 to 33; one blogger used 20 to 25 | 1 to 30 | None |

- **Holder 2 force is unknown in grams.** The number has the same 1 to 33 range, but presses much harder. Treat it as a
  separate, unitless scale and never copy a holder 1 force to holder 2.
- **Starter presets are possible, but should be groundhog's own.** Published values agree roughly on vinyl, less on
  sticker paper, and poorly on cardstock. Use them to choose where test cuts begin; ship what the tests confirm.
- **Do not ship Silhouette Studio's material table.** I found no license to redistribute it.
- **Rotary cutting needs more than a preset.** Studio adds extra "hooks and loops" to turn the blade.

## Holders and detection

- **Confirmed.** Silhouette's [Cameo 4 Pro manual][manual] (pages 20, 21 and 24) puts the AutoBlade, ratchet and deep-cut
  blades and sketch pen in Tool 1, and the kraft blade, rotary blade and punch in Tool 2. It says they are not
  interchangeable, and that a tool in an adapter works only in Tool 1.
- **Confirmed.** Detection reads a metal strip on the back of the tool **or its adapter** (manual, page 21).
- **Confirmed in code.** Tool codes: 0 empty, 1 ratchet, 2 AutoBlade, 3 deep cut, 4 kraft, 5 rotary, 7 pen, 255 error
  ([inkscape-silhouette][g-codes]). OpenCutter gives the same codes for either holder, plus 6 punch, and 8 foil in holder
  2 ([table][oc-tools]). It lists no engraver code. The owner's recorded reply ` 2, 5` fits.
- A code says what the strip claims, not that the holder is right: the same OpenCutter table accepts an AutoBlade code in
  holder 2, yet `TF` [does not act there][oc-pro]. groundhog must check tool and holder together (inferred).

### Pen and universal holder

- Silhouette's own [Type B pen holder][penholder] fits the Cameo 4 series and takes 8 to 11.3 mm pens (confirmed). One
  tutorial says a sensor on its back identifies it and Studio [selects "Sketch" and "Pen Holder"][ssb-pen]. So it most
  likely reports **7** (inferred; no raw reply found).
- For a non-Silhouette holder the strip decides. One used in Silhouette's blue sketch-pen adapter should report 7. One
  with no strip should report 0. Both are inferred. A copied strip could report anything.

### Engraver

- **Which engraver it is matters.** Silhouette's motorized Power Engraver lists [only the Curio 2][power] as compatible.
  I assume the owner's is a passive, dragged tip; please confirm.
- Third-party etching tips are reported to work in Tool 1, either in the [blue pen adapter][ssb-chomas] (expect 7,
  inferred) or [with no adapter][ssb-engrave] (expect 0 unless it has a strip, inferred). In a black or gray adapter,
  expect 1 or 3 instead (inferred).
- So the cutter probably cannot tell an engraver from a pen, and the user must say which is loaded (inferred).

## Limits

- **Force and speed.** The driver clamps Cameo 4 family force to 1 to 33 and speed to 1 to 30 ([code][g-clamp]) for either
  holder. OpenCutter lists the [same ranges for the Pro][oc-ranges], from firmware analysis and Studio's machine data.
  Speed is in cm/s. Neither source sets a tighter limit for any one tool. **Confirmed in code, not measured on a Pro.**
- **AutoBlade depth.** 0 to 10, holder 1 only ([code][g-depth]), 0.1 mm per step ([OpenCutter][oc-cmds]). Silhouette
  suggests 1 for vinyl, 2 to 3 for paper and cardstock, 4 to 6 for textured cardstock, 7 to 10 for canvas (manual,
  page 20).
- **Rotary blade.** [Up to 1 mm of blade, no adjustment][rotary] (confirmed). Pens and passive tips have no depth
  command (inferred); their reach is set by hand.
- **Blade offset** (`FC`). 18 for the AutoBlade, 0 for pens ([OpenCutter][oc-offset]). 0 for an engraver is inferred. The
  rotary value is **unknown**.

### What `FX` means as real force

| Holder | Rated maximum | What is known |
|---|---|---|
| 1 | [210 gf][spec] | py_silhouette assumes [7 g per step][pys] (33 = 231). A straight line to the rating gives about 6.4 gf per step (inferred) |
| 2 | [5 kgf][spec] | No published mapping. If 33 meant 5000 gf and the scale were linear, a step would be about 150 gf. **Neither assumption is confirmed** |

- OpenCutter lists the holder 1 to holder 2 comparison as [not established][oc-unknown].
- The only comparison found is one user's: force 15 in holder 2 [cut a laminated sheet at once][is280-cut], where holder 1 at
  33 took three passes. In the same thread another user planned to measure it with a [force sensor][is280-sensor], but
  no result was posted.
- Silhouette's rotary advice treats the number as a dial, not grams: [start at 10, change by 3][rotary], and lower it if
  the machine **grinds**.

### Rotary blade: geometry matters

Silhouette's [rotary guide][rotary-guide] (hosted on a Shopify CDN; its text directs readers to Silhouette's sites) says
Studio inserts hooks and loops, away from the design, where the blade presses down and swivels. It recommends:

- designs of at least 1.5 in, and curves of at least 0.25 in radius, or 0.5 in for dense material;
- at least 0.1 in between designs.

OpenCutter [refuses rotary jobs][oc-norotary] because it never checked the motion. The user above got
[rounded corners on squares][is280-cut] with the second tool through a driver without these moves. (He did not name the tool.)

## Published settings

Order is depth / speed / force / passes. All blade rows are for the AutoBlade, except the old driver table.

| Source and license | Vinyl | Cardstock | Sticker paper | Pen (speed / force) |
|---|---|---|---|---|
| [OpenCutter][oc-basic], GPL-3.0-or-later | 1/5/10/1, **cut on a Cameo 4** (Oracal 651) | none | none | 5 / 7, untested |
| [PlotStudio][ps], GPL-3.0; "gathered from vendor tables" | gloss 1/5/10/1, matte 2/5/10/1 | 220 gsm 4/4/20/1; 300 gsm 6/3/28/2 | 2/5/14/1 | 10 / 10 |
| [Swivel][sw], MIT | 2/5/9/1, **verified on a Portrait 2** | 65 lb 3/3/20/1, untested | 1/5/12/1, untested | none |
| [BladePilot][bp], MIT; own rough values for a Portrait | 1/5/8/1 | 5/3/25/2 | 2/5/14/1 | 5 / 10 paper, 4 / 14 card |
| [GM Crafts][gm], a retailer; all rights presumed reserved | gloss 1/5/8/1, Oracal 651 1/5/11/1 | own ranges 3/3/25/2; craft card 4/4/14/1 | printable self-adhesive 1/5/20/1 | none |
| [inkscape-silhouette][g-media], GPL-2.0-only in effect | 1/10/10 | 40 to 60 lb 1/10/30 | 1/10/20 | 10 / 18 |

- The last row is not a good AutoBlade source. Its comment says it came from robocut, whose
  [2010 table][robocut] (GPL-3.0-or-later) has the same vinyl, cardstock and sticker forces, for older machines, but pen force 10.
- Rotary values found: Silhouette's start of [force 10][rotary]; Studio's default for thin cotton, as reported by a
  blogger, [force 13, speed 1, 1 pass][ssb-rotary]; and a library's [force 17 to 21, speed 5 to 7][uf] on a **Cameo 5**.
- Engraver values found: one blogger's [force 20 to 25, 2 to 3 passes][ssb-engrave] on metal blanks; no speed given.
- I found **no Silhouette web page or manual with force and speed for vinyl, cardstock or sticker paper**. The manual points
  to Studio, and the [materials support page][materials] has none.
- OnlineLabels publishes a [Cameo 4 sticker paper chart][ol], but the page refused my request, so I did not use it.

### Suggested first test cuts

My choice from the ranges above (inferred), not validated settings. Start here and raise force slowly.

| Material | Tool | Depth | Speed | Force | Passes | Published force range |
|---|---|---|---|---|---|---|
| Vinyl, kiss cut | AutoBlade | 1 | 5 | 8 | 1 | 8 to 11 |
| Sticker paper, kiss cut | AutoBlade | 1 | 5 | 10 | 1 | 12 to 20 |
| Cardstock, about 65 lb | AutoBlade | 3 | 3 | 18 | 1 | 14 to 25 (28 for 300 gsm) |
| Paper, drawing | Pen | none | 5 | 7 | 1 | 7 to 14 (18 in the old table) |

## May groundhog ship them?

Not legal advice.

- **Individual numbers: low risk in the U.S. (inferred).** The Supreme Court held that [facts are not copyrightable][feist] and
  that only a compilation's selection and arrangement can be protected. The Copyright Office says the same of
  [methods and mere ingredient lists][circ33]. A cut setting looks similar, but no source addresses one directly.
- **Whole tables: avoid.** Selection may be protected, and the EU has a separate [database right][eudb] covering extraction of
  substantial parts.
- **Studio's table: do not extract or ship.** Silhouette's [site terms][sa-legal] grant no license. I did not find the current Studio
  license agreement, so its terms are unknown. OpenCutter [bans Studio-derived rows][oc-contrib] and requires values from
  the contributor's own cuts; that is a sound model.
- **Open-source tables.** GPL-3.0 and MIT material can be included in groundhog with the required notices. PlotStudio's came from
  vendor tables, so its license may not settle their origin. Do not copy inkscape-silhouette's table.
- **Cleanest route:** choose materials independently, make our own test cuts, and record tool, material, machine,
  firmware and date with each preset.

## Still unknown

- Holder 2 force in grams, its curve, and whether 33 reaches 5 kgf.
- What the owner's pen holder and engraver report. A read-only tool query with each one loaded would settle it.
- The rotary blade's offset, and how to generate its orienting moves.
- Whether Cameo 4 or Portrait settings transfer to the Pro. No source tested any preset on a Pro.
- Whether the firmware enforces tool and holder pairing. Assume it does not.

## What this means for "Material presets and starter values"

1. Key each preset by **material, tool and holder**, and store force as raw `FX` steps, not grams.
2. Ship a small set for vinyl, cardstock and sticker paper, plus a pen preset. Mark each **unverified** until it is cut
   on the owner's Pro. Scrap is available for this.
3. Refuse a job when the detected tool contradicts the preset. Decide separately whether code 0 may be overridden, since a
   universal holder or engraver may always report 0.
4. Let "engraver" be a user-declared tool with no depth and no guessed preset.
5. Ship no rotary preset until the rotary motion is designed. If one is tested, start at force 10 or lower on scrap.

[issue]: https://github.com/asphaltbuffet/groundhog/issues/10
[manual]: https://cdn.shopify.com/s/files/1/0229/1646/4718/files/cameo-4-pro-en.pdf
[spec]: https://cdn.shopify.com/s/files/1/0224/5205/files/Silhouettte_Cameo_4_Pro_24_Spec_Sheet.pdf
[penholder]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000209352-pen-holder-adapter
[power]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000232830
[rotary]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000206374
[rotary-guide]: https://cdn.shopify.com/s/files/1/0068/0244/0276/files/rotary-blade-guide.pdf
[materials]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000273075-materials-cutting-machines-
[sa-legal]: https://www.silhouetteamerica.com/legal
[ssb-pen]: https://www.silhouetteschoolblog.com/2019/10/how-to-use-cameo-4-sketch-pen-holder.html
[ssb-chomas]: https://www.silhouetteschoolblog.com/2019/09/cameo-4-foil-quill-cb09-chomas.html
[ssb-engrave]: https://www.silhouetteschoolblog.com/2020/11/how-to-engrave-with-silhouette-cameo-4.html
[ssb-rotary]: https://www.silhouetteschoolblog.com/2019/11/how-to-use-silhouette-cameo-4-rotary.html
[uf]: https://makerspace.uflib.ufl.edu/2026/04/22/rotary-blade-for-silhouette/
[gm]: https://www.gmcrafts.co.uk/silhouette-cameo-4-cut-settings
[ol]: https://www.onlinelabels.com/articles/silhouette-cameo-4-sticker-paper-cut-settings
[g-media]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L98-L132
[g-codes]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L212-L219
[g-clamp]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1189-L1228
[g-depth]: https://github.com/fablabnbg/inkscape-silhouette/blob/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd/silhouette/Graphtec.py#L1294-L1308
[is280-cut]: https://github.com/fablabnbg/inkscape-silhouette/issues/280#issuecomment-2211432449
[is280-sensor]: https://github.com/fablabnbg/inkscape-silhouette/issues/280#issuecomment-2170493223
[robocut]: https://github.com/alpharesearch/robocut/blob/ee4023743257024cc19ce3ae250e2c9f6a521909/CutDialog.cpp#L113-L131
[pys]: https://github.com/mossblaser/py_silhouette/blob/d0f27fa6a72b93a4665449a212c4085c71d9a97a/py_silhouette/device.py#L46-L48
[oc-tools]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L305-L317
[oc-norotary]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L319-L320
[oc-cmds]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L445-L462
[oc-offset]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L464-L465
[oc-unknown]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L742
[oc-ranges]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L869-L874
[oc-pro]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/docs/PROTOCOL.md?plain=1#L901-L903
[oc-basic]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/src/opencutter/presets/model.py#L251-L262
[oc-contrib]: https://github.com/MortyNiners/opencutter/blob/e83dc98a17960ce92e0a72e6151af19f634acf43/CONTRIBUTING.md?plain=1#L61-L75
[ps]: https://github.com/Vollstrecker1981/plotstudio/blob/36666faf9c4034bd39d9d077b0a3f69536c3d027/src/core/materials.ts#L18-L42
[sw]: https://github.com/Thulrus/swivel/blob/c6dd1060631c592534710b24f80a46d53e654801/src/core/materials.ts#L24-L30
[bp]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/apps/desktop/ui/src/lib/materials.ts#L1-L36
[feist]: https://www.law.cornell.edu/supremecourt/text/499/340
[circ33]: https://www.copyright.gov/circs/circ33.pdf
[eudb]: https://eur-lex.europa.eu/EN/legal-content/summary/legal-protection-databases.html

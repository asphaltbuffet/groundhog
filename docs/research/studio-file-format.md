# What `.studio` and `.studio3` files contain

Date: 2026-12-25. For [issue #9](https://github.com/asphaltbuffet/groundhog/issues/9). Desk research, plus my own
read-only checks of 91 public files: 90 `.studio3` and one `.studio`. Nothing was sent to a cutter.

Labels: **Confirmed** = I read it in the cited source or checked it in files. **Inferred** = my reasoning.
**Unknown** = no adequate source. Silhouette publishes no format description, so every description here is
reverse-engineered.

## Short answer

- **Import is feasible for both formats, in pure Go.** Outlines and page size are plain numbers in millimeters.
  Ordinary files are neither compressed nor encrypted.
- **There are two formats, told apart by the first 13 bytes:** `silhouette04;` (`.studio`) and `silhouette05;`
  (`.studio3`). Studio 3.4 through 5.0.556 all write `silhouette05;`. I found no newer variant.
- **Colors are readable:** line color, line width and plain fills. Line color is the best basis for passes.
- **Layers are only partly understood.** Each shape carries a layer name, but I found no public file with shapes on
  several layers to test it.
- **Cut settings are partly readable.** Cut on/off per line color is decoded. A custom material's force, speed, blade
  depth and passes can sit in the file as plain JSON. The link from shape to material to tool is not decoded.
- **Best base to port:** cutline (MIT), checked against studio3svg's description (MIT). Both licenses allow use in a
  GPL-3.0-or-later program if their notices are kept. No Go decoder turned up.

## What can be read

| Data | `.studio3` | `.studio` | Evidence |
|---|---|---|---|
| Outlines, including curves, holes and open lines | Yes | Yes | **Confirmed**, own check |
| Real-world size and position | Yes, mm | Yes, mm | **Confirmed**, own check |
| Page size | Yes, mm | Yes, mm | **Confirmed**, own check |
| Line color and width, plain fill | Yes | Line color checked in one file | **Confirmed** for `.studio3` ([offsets][cl-style]) |
| Text | As outlines; editable text not decoded | Not checked | **Confirmed** by [studio3svg][s3-shapes] |
| Pictures | Yes, original PNG or JPEG | One project reads them | [cutline][cl-img], [Shadowbox][ss-tests] |
| Registration marks | Yes: on/off, insets, length, thickness | Not checked | [cutline][cl-marks], Studio 5.0.556 |
| Layer name per shape | Field found; only the default layer seen | Same | [notes][tr-layers]; several layers **Unknown** |
| Layer visibility, lock, order | Not decoded | Not decoded | **Unknown** |
| Cut on/off per line color | Yes | Not checked | [cutline][cl-cut], from Studio 5.0.414 saves |
| Force, speed, depth, passes | Sometimes, see below | Not checked | **Confirmed** in two files, own check |
| Sketch, score, perforate, tool slot | Not decoded | Not decoded | **Unknown** ([cutline][cl-score]) |
| Effects such as punched holes | Settings only, not the result | Not checked | [studio3svg][s3-effects] |

### How outlines are stored

Each shape holds its outline twice: once in its own coordinates, and once already placed on the page in millimeters,
origin top left, y down. An importer needs only the second copy, so it can ignore rotation, scaling and grouping
([path layout][s3-path]). Curves are cubic Béziers whose handles are offsets from their point.

The hard part is finding the shapes. Raw bytes between records can look like record headers, so a simple walk
[loses shapes][s3-blocks]. Working readers try every offset and accept a record only if all its lengths and counts
agree exactly.

## Versions

| | `.studio` | `.studio3` |
|---|---|---|
| First bytes | `silhouette04;` | `silhouette05;` |
| Written by | Studio 1 and 2; [Studio 3 can still save it][fi-studio] | Studio 3 onward |
| Layout | The document alone, plus a short trailer | A 1,024-byte header with a section table, then the document, pictures, PNG preview and cached cut job |
| Saving version | None found | Number at byte `0x3e8` |

- **Confirmed (own check):** the document layout is nearly the same in both. One [free design][apple] is offered in
  both formats. All 45 outlines and all coordinates came out identical, using one parser.
- **Confirmed (own check):** the 90 `.studio3` files carry version numbers for Studio 3.4, 4.4 and 5.0. One parser
  read the page size and shape records in all of them.
- **Inferred:** the version number is `major × 10^8 + minor × 10^4 + build`. `400040552` is then 4.4.552, a
  [real release][sp-4552]. [studio3svg][s3-header] uses `10^6` for the minor version, which would give 4.0.40552.
- Silhouette reportedly said in 2017 that `.studio3` is ["here to stay"][ssb-v4] (one blog's account).
- **Unknown:** `silhouette03;` and older, if they exist. Also Studio 1 and 2 files saved by those versions; the one
  `.studio` file I checked does not say what saved it.
- **`.gsp`:** a 2016 blog lists it as a [third save choice][ssb-gsp]. I found no description and no decoder. **Unknown.**
- **`.gsd`** is a separate, older Graphtec format, which [cutline also reads][cl-gsd].

Detect by content, never by extension: match the 13 bytes and refuse any other number by name.

## Compression, encryption and protected designs

- **Confirmed:** the document section was plain in all 91 files.
- **Confirmed:** the cached cut job inside `.studio3` is only masked: each byte is XORed with `0xA9`
  ([cutline][cl-derived]). Undoing that gave cutter commands in all 90 files, or an empty job. It reflects
  whichever machine and settings Studio last used, so **groundhog should not replay it**.
- **Design Store content is restricted.** Silhouette says protected store content exports as
  [dotted line segments][sa-dotted]. How a `.studio3` file marks that content is **Unknown**.
- One project reports an [optional whole-file mask][ss-watermark] found by decompiling Studio. I saw no such file.
- **Recommendation:** refuse any file whose document section is not plain, and say it may be a protected design.
  [craft-libs][cr-protected] does this. Do not implement unmasking. That avoids legal questions about access
  controls, which I have not researched.

## Cut settings

Three separate places, all in `.studio3`:

1. **Cut on/off per line color.** Stored once the design has been through Send in "Cut by Line Color" mode, as entries
   such as `layer_@line:1A66B2` with [one byte for cut or don't cut][cl-cut]. I confirmed the entries in the project's
   Studio-saved samples.
2. **Material and tool references.** The same entries hold a material ID, a tool name such as `autoadjust`, and an
   action. Public samples show only `no_action` or `unknown`, so what a sketch or score action looks like is
   [unknown][cl-score].
3. **Custom materials.** Two real files hold base64 JSON with these values. [One][ny-file] has `force.pressure` 15, `speed` 5,
   `tool.type`, `blade_depth` 0.3, `nth_pass` 1 and overcut values, for a `cameo4` cutter. **Confirmed**, own check. None of the
   decoders I read reports these values. Files using only built-in materials held a material ID but no
   such JSON. **Inferred:** the numbers for built-in materials live in Studio, not in the file.

Settings for one Cameo model are not known to be safe on a Cameo 4 Pro. Treat them as information, not commands.

## Decoders

| Project | Reads | Tests | License | Use |
|---|---|---|---|---|
| [cutline][cl] (Python) | Both. Outlines, page, line color and width, fill, pictures, registration marks. Does not import layers | 74 sample files in the repo, many saved by Studio 5. Its `.studio` tests are converted from its own `.studio3` output, not real files | MIT | **Best port source and test data** |
| [studio3svg][s3] (JavaScript) | `.studio3` only. Outlines, page, effect settings. No colors or layers | Card sizes, plus Studio's own preview: [224 of 225][s3-tests] comparable files match | MIT | **Best description**; small enough to port |
| [craft-libs][cr] (Rust) | Both. Outlines, page, line color | [Made-up files only][cr-pr] | MIT or Apache-2.0 | Good safety limits; **color bug**, below |
| [BladePilot][bp] (Rust) | Same as craft-libs, [which it calls][bp-design] | One damaged-file test | MIT | Nothing extra to port |
| [Shadowbox Studio][ss] (Rust) | Both. The most: also gradients, patterns, pictures, layer names | Claims [178 real and 39 stock files][ss-status]; [not in the repo][ss-tests] | GPL-3.0-or-later | See caution below |
| [CutCraft][cc] (Rust) | `.studio3` outlines and pictures | Not assessed | [GPL-3.0-or-later][cc-lic] | Not needed |
| [ki-plotter][ki] (Rust) | `.studio3` outlines | Real files not included | GPL-3.0-only | Do not port: would drop "or later" |
| [Studio_to_SVG][sts] (Rust) | Claims both | Not assessed | **None stated** | Do not copy |
| [Inkscape extension][tr] (Python) | `.studio3`; port of studio3svg plus picture placement | Author's files | GPL-3.0 | Notes are useful |
| [Shadow Garage][sg] (TypeScript) | `.studio3` stickers; also edits them | In repo | MIT | Second opinion on pictures |
| [Sillinux][si] (Rust) | `.studio3`, by searching for patterns | Private samples | MIT or Apache-2.0 | Weaker method; skip |

- **Color bug (Confirmed by reading and own check):** craft-libs reads line color as [blue, green, red][cr-bgr]. In
  files saved by Studio, those same bytes are red, green, blue: a shape Studio itself lists as `1A66B2` stores
  0.1, 0.4, 0.7. So BladePilot and craft-libs swap red and blue. Its tests miss this because they use the same order.
- **Caution on Shadowbox Studio:** its format notes cite [decompiled Studio code][ss-decomp]. Its license fits
  groundhog, but copying it would import that provenance question. cutline and studio3svg mostly worked from saved files;
  cutline also [studied Studio's program code][cl-study] for other features.
- **Duties when porting (Confirmed from the license texts):** keep the MIT copyright and permission notice. Not legal
  advice.

## Own checks

I wrote a small throwaway parser and ran it over 74 cutline, 7 studio3svg, 2 Shadow Garage, 5
[grieger-triptychial][ny] and 3 Silhouette School files. No downloaded code was run.

- 90 of 90 `.studio3` files had section sizes adding up exactly to the file length. [Others report][ss-over] some
  Studio 3 and 4 files whose last section runs 4 bytes past the end, so a reader must tolerate that.
- `a4-standard-v5.studio3` gave eight shapes of exactly 63 × 88 mm, the intended card size.
- The largest file held 2,102 shapes.
- Many shapes have no line color. An importer must decide whether those are cut.
- Picture frames look like ordinary outlines, so they must be recognized and skipped.

These checks do not prove that a cut comes out right, and most samples come from one version, 5.0.414.

## Still unknown

1. Layers: shapes on several named layers, hidden layers, and Send's cut-by-layer mode.
2. How sketch, score and other actions are stored, and which tool slot is used.
3. What a file with Design Store content looks like.
4. `.gsp`, and anything older than `silhouette04;`.
5. Whether files saved for a Cameo 4 Pro, especially with a 24-inch mat, differ. A field for the mat name exists.

## Sample files to request

Any Studio version helps. For each file, note the version from Help > About, and the edition. Use simple shapes drawn
in Studio, not store designs, and give their sizes. Files 1 to 4 matter most.

| # | File | Settles |
|---|---|---|
| 1 | A 50 × 30 mm rectangle, a 40 mm circle and one open line, each at a noted position | Size, position, curves |
| 2 | The same shapes in red, blue and black lines, one with a green fill | Colors |
| 3 | Three shapes on three named layers; save again with one layer hidden | Layers |
| 4 | File 2 after Send, "Cut by Line Color": one cut, one sketch with a pen, one off. Set the machine to Cameo 4 Pro if offered. Do not send the job | Actions and tools |
| 5 | File 3 after Send, by layer | Settings by layer |
| 6 | File 1 with a new custom material: force 11, speed 7, passes 2 | Material values |
| 7 | File 1 saved as `.studio` (V2 or Legacy), if offered, and as `.gsp`, if offered | Older formats |
| 8 | File 1 on 12 × 24 and 24 × 24 mats | Large mats |
| 9 | Text, a grouped pair, a rotated shape and a shape with a hole | Containers |
| 10 | Any old `.studio` file already on disk | Real early files |

Where possible, also export the same design as SVG or DXF, or send a screenshot with sizes showing. Leave store
designs out of the repo; for item 3 above, a report of whether groundhog opens one is enough. Files may contain
picture names and font names, so check them before making them public.

## What this means for "`.studio` import"

- **Include it if wanted: the risk is moderate and the core is small.** studio3svg's reader is 177 lines. Both
  formats share one parser. SVG and DXF should still come first.
- **First version:** outlines, page size and line color; both headers. Turn line colors into passes the same way as
  for SVG.
- **Show, do not apply,** any cut on/off or material values found. Require groundhog's own settings.
- **Report what was skipped:** pictures, effects, shapes with no line color, shapes off the page, unknown records.
- **Refuse** unknown versions, damaged files and files whose document is not plain. Cap file size, shapes and points.
- **Check against the preview.** Each `.studio3` file holds a PNG drawn by Studio, which gives a free test of
  every sample.
- **Do not** depend on layers until files 3 and 5 exist.
- **Testing:** cutline's MIT samples can start this work without the owner's files.

## Not verified

- I ran none of the decoders. Their test results are their own claims.
- The Silhouette support page on dotted lines failed to load. I rely on a search result's summary of it.
- Decoder survey: GitHub and web search only. Closed-source converters were not assessed.

[apple]: https://www.silhouetteschoolblog.com/2015/04/11-free-apples-studio-files-silhouette.html
[bp]: https://github.com/TechnikWeber/BladePilot/tree/db528a6cfb79810befde2575473bc4a8b4eba82d
[bp-design]: https://github.com/TechnikWeber/BladePilot/blob/db528a6cfb79810befde2575473bc4a8b4eba82d/crates/design/src/lib.rs#L313-L326
[cc]: https://github.com/DnG-Crafts/CutCraft/blob/cec0fe07c33e02c6e06c303142c99e450ec7cff8/crates/cutcraft-core/src/studio3.rs#L1-L13
[cc-lic]: https://github.com/DnG-Crafts/CutCraft/blob/cec0fe07c33e02c6e06c303142c99e450ec7cff8/README.md?plain=1#L320-L322
[cl]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/cutline/studio3_paths.py
[cl-cut]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/docs/file-formats.md?plain=1#L352-L386
[cl-derived]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/docs/file-formats.md?plain=1#L402-L410
[cl-gsd]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/docs/file-formats.md?plain=1#L188-L259
[cl-img]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/docs/file-formats.md?plain=1#L478-L515
[cl-marks]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/docs/file-formats.md?plain=1#L453-L476
[cl-score]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/docs/file-formats.md?plain=1#L388-L394
[cl-study]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/docs/studying-studio.md
[cl-style]: https://github.com/zoro11031/cutline/blob/1d194ac9397a4ab9fd98207bd0648eec84e55e91/docs/file-formats.md?plain=1#L340-L350
[cr]: https://github.com/storytold/craft-libs/blob/a9949872bd91ecf6bcec4e86339e3f50ad007fb9/crates/silhouette-studio/src/lib.rs
[cr-bgr]: https://github.com/storytold/craft-libs/blob/a9949872bd91ecf6bcec4e86339e3f50ad007fb9/crates/silhouette-studio/src/lib.rs#L337-L365
[cr-pr]: https://github.com/storytold/craft-libs/pull/805
[cr-protected]: https://github.com/storytold/craft-libs/blob/a9949872bd91ecf6bcec4e86339e3f50ad007fb9/crates/silhouette-studio/src/lib.rs#L173-L177
[fi-studio]: https://fileinfo.com/extension/studio
[ki]: https://github.com/Redik123/ki-plotter/blob/8e6604d8d14b21cf2145e8ca223011d1cb27741e/crates/kp_import/src/studio3.rs
[ny]: https://github.com/nickyonge/grieger-triptychial/tree/76f44572b0df2c272100270f6e1f766cd33218f2/silhouette
[ny-file]: https://github.com/nickyonge/grieger-triptychial/blob/76f44572b0df2c272100270f6e1f766cd33218f2/silhouette/gt-print.studio3
[s3]: https://github.com/zaydmulani09/studio3svg/tree/e8c3a58c3f9ddce0291cc04c2087c658acc748f5
[s3-blocks]: https://github.com/zaydmulani09/studio3svg/blob/e8c3a58c3f9ddce0291cc04c2087c658acc748f5/SPEC.md#31-blocks-observed
[s3-effects]: https://github.com/zaydmulani09/studio3svg/blob/e8c3a58c3f9ddce0291cc04c2087c658acc748f5/SPEC.md#44-effects-observed
[s3-header]: https://github.com/zaydmulani09/studio3svg/blob/e8c3a58c3f9ddce0291cc04c2087c658acc748f5/SPEC.md#21-header-observed
[s3-path]: https://github.com/zaydmulani09/studio3svg/blob/e8c3a58c3f9ddce0291cc04c2087c658acc748f5/SPEC.md#5-paths-verified
[s3-shapes]: https://github.com/zaydmulani09/studio3svg/blob/e8c3a58c3f9ddce0291cc04c2087c658acc748f5/SPEC.md#6-coverage-matrix
[s3-tests]: https://github.com/zaydmulani09/studio3svg/blob/e8c3a58c3f9ddce0291cc04c2087c658acc748f5/TESTING.md
[sa-dotted]: https://silhouetteamerica.freshdesk.com/support/solutions/articles/35000208946-exported-file-missing-lines-or-includes-unintended-dashed-lines
[sg]: https://github.com/spuder/shadow-garage/blob/04ead04015fa1c2c66e3a8f5133a8278e9c353dc/src/lib/studio3.ts
[si]: https://github.com/racxusdev/Sillinux/blob/63b8d5d0fc28b1719a4a307b2b52d0e15200ec16/docs/FORMAT.md
[sp-4552]: https://mac.softpedia.com/progChangelog/Silhouette-Studio-Changelog-137081.html
[ss]: https://github.com/vineofthedead-sudo/silhouette-on-linux/blob/d4d49e49bf3b49b3a4b0402a8b4cc822e438b39d/crates/ss-formats/src/studio.rs
[ss-decomp]: https://github.com/vineofthedead-sudo/silhouette-on-linux/blob/d4d49e49bf3b49b3a4b0402a8b4cc822e438b39d/docs/PHASE1_INVESTIGATION.md?plain=1#L105-L109
[ss-over]: https://github.com/vineofthedead-sudo/silhouette-on-linux/blob/d4d49e49bf3b49b3a4b0402a8b4cc822e438b39d/docs/PHASE1_INVESTIGATION.md?plain=1#L86-L87
[ss-status]: https://github.com/vineofthedead-sudo/silhouette-on-linux/blob/d4d49e49bf3b49b3a4b0402a8b4cc822e438b39d/STATUS.md?plain=1#L53
[ss-tests]: https://github.com/vineofthedead-sudo/silhouette-on-linux/blob/d4d49e49bf3b49b3a4b0402a8b4cc822e438b39d/crates/ss-formats/tests/real_files.rs
[ss-watermark]: https://github.com/vineofthedead-sudo/silhouette-on-linux/blob/d4d49e49bf3b49b3a4b0402a8b4cc822e438b39d/docs/PHASE1_INVESTIGATION.md?plain=1#L117-L119
[ssb-gsp]: https://www.silhouetteschoolblog.com/2016/05/how-to-save-designs-in-new-silhouette.html
[ssb-v4]: https://www.silhouetteschoolblog.com/2017/10/silhouette-studio-v4-file-type-why-its.html
[sts]: https://github.com/vineofthedead-sudo/Studio_to_SVG/tree/f27f94d369382aa7ce074b07de89308cb63571f7
[tr]: https://github.com/trankata/inkscape-studio3-input/tree/699a3669bb7de1777aa4524d6acfde72101628ee
[tr-layers]: https://github.com/trankata/inkscape-studio3-input/blob/699a3669bb7de1777aa4524d6acfde72101628ee/studio3-format-notes.md?plain=1#L73-L89

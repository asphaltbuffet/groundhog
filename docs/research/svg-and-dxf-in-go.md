# Reading SVG and DXF in Go

Research for [issue #12](https://github.com/asphaltbuffet/groundhog/issues/12), 2026-12-25.
**Confirmed** means read in the linked source or seen in a test; tests are marked **(tested)**.
Everything else is read, not run. **Inferred** and **Unknown** mean what they say.

## Recommendation

1. **SVG: use [xo/okage][ok]'s `svg` package to resolve the file, behind a small groundhog interface.** It is a pure Go
   port of [resvg's `usvg`][ok-doc]. It was the only library tested that placed all 14 of our geometry fixtures correctly in
   millimeters. The risk is its age: created 2026-11-08, one main author, 37 releases already. Pin it.
2. **DXF: use [yofu/dxf][yo] to parse and to turn entities into curves, but expand blocks in groundhog.** Its own block
   expansion rejects some valid inserts.
3. **Flatten both with yofu's [`Path.Flatten`][yo-flat]** (or about 40 lines of our own). **Do not use canvas's `Flatten`** where
   accuracy matters: it exceeded the tolerance it was given.
4. **Refuse or warn, never guess**, for missing DXF units, text, clipping and pre-0.92 Inkscape files.

This changes the [earlier note][prev], which suggested walking the XML ourselves and using tdewolff/canvas for paths. That
remains the fallback if okage proves unsuitable.

## SVG comparison

Tested with 16 small hand-written files, built with `CGO_ENABLED=0`. "Wrong" means silently wrong unless noted.

| | [xo/okage][ok] v0.27.1 | [tdewolff/canvas][ca] `ParseSVG` | [srwiley/oksvg][os] | [vibrantgio/svg][vg] |
|---|---|---|---|---|
| Physical size | Yes, mm via 96 dpi | **3.78x too big** when `width` is in mm | Lost; only `viewBox` kept | Raw strings only |
| `viewBox` | Yes, with aspect ratio | Rejects commas; ignores aspect ratio | Read, not applied | Read, not applied |
| Transforms | Yes | Yes | Yes, but in an [unexported field][os-madder] | Yes |
| `use`, Inkscape clones | Yes | **Dropped** | Only from an earlier `defs` | Only from an earlier `defs`; otherwise error |
| `display:none` layers | Skipped | **Drawn** | **Drawn** | **Drawn** |
| CSS `<style>` | Yes, with specificity | Yes, wrong precedence | Single class only | No |
| Clipping | Reported, not applied | **Clip shape drawn as artwork** | **Same** | **Same** |
| Text | Outlines, if given the font | **Panicked** (font missing) | Skipped without a TTX font | Skipped |
| Stroke and fill color | Yes | Yes | Yes | Yes |
| Inkscape layer names | Group `id` only | No | No | No |
| License | [BSD-3][ok-lic], [MIT][ok-slic] (`svg`) | MIT | BSD-3 | BSD-3 |
| Modules linked, stripped size | 2, 8.2 MB | 26, 8.4 MB | 4, 2.9 MB | 4, 2.8 MB |

An XML-only baseline program is 1.6 MB. okage plus yofu/dxf together: 3 modules, 8.3 MB **(tested)**.

Read only, not tested:

- [rustyoz/svg][ru]: handles only `g`, `rect`, `circle`, `path` and nested `svg`, and skips the rest.
- [JoshVarga/svgparser][jv]: an XML tree plus a path tokenizer. No geometry; last commit 2020.
- [lafriks/go-svg][la]: calls itself an experimental refactoring of oksvg.
- [jphsd/xml][jp]: a "simplistic" renderer. Handles `use` and `clipPath`.
- [abzicht/svgocode][ab] (GPL-3.0): an application that turns SVG into G-code, not a library.
- [jilieryuyi/go-svg][ji]: renders to bitmaps only, and describes itself as not yet stable.

## DXF comparison

Tested yofu/dxf and go-cad with 20 hand-written files, plus a load test of yofu/dxf on files from [ezdxf][ez].

| | [yofu/dxf][yo] | [unitedrhino/go-cad][gc] |
|---|---|---|
| Geometry output | Lines and cubic Béziers, any tolerance | GeoJSON text only; entity types are internal |
| `$INSUNITS` | Read, [not applied][yo-units] | Not kept for DXF input (tested) |
| Layers, off flag, colors, true color | Yes; frozen flag has [no getter][yo-layer] | Layer name only, in GeoJSON |
| Bulged polylines, ellipses, R12 polylines | Yes | Yes |
| Cubic splines | Exact | Yes |
| Rational or non-cubic splines | [32 samples per span][yo-spl], whatever the tolerance | Up to degree 3 |
| Fit-point-only splines | **Straight lines between points** | Skipped, reported |
| Block inserts, nested, arrays | Yes | [Arrays skipped, reported][gc-lim] |
| Uneven scale on a bulged polyline | Error | Yes |
| Mirrored insert (extrusion -Z) | Error | Skipped, reported |
| Text | No path; error | Skipped, reported |
| License | MIT | Apache-2.0 |
| Modules linked, stripped size | 2, 4.2 MB | 3, 4.0 MB |

[ixmilia/dxf-go][ix] (MIT, last commit 2021) and [rpaloschi/dxf-go][rp] (Apache-2.0, last commit 2017) read entities but
look unmaintained. I did not test them.

## Evidence

### okage

- **Confirmed (tested):** a 100 mm file gave 100.000 mm, and shapes landed within 0.001 mm. Units, aspect ratio, nested
  `svg`, forward `use` and CSS specificity were all right.
- **Confirmed (tested):** 11 real files from [inkscape-silhouette][is] loaded. One with Inkscape clones gave 4 shapes; canvas and
  oksvg gave 1.
- **Confirmed:** the tree [keeps every `g` with its `id`][ok-group]. It has no Inkscape label, so a short pass over the XML must map layer
  `id` to `inkscape:label`. **(tested)** in a prototype.
- **Confirmed (tested):** clipped shapes come back whole, inside a group that carries a clip path. Groundhog must notice this.
- **Confirmed (tested):** text vanishes silently if the font is not found. `LoadOSFonts` found nothing usable on this NixOS
  machine, because it looks in [fixed directories][ok-fonts]. Loading the font file directly produced outlines.
- **Confirmed (tested):** arcs become cubics with a [fixed tolerance of 0.1 user units][ok-arc]. When 1 unit is 1 mm, the error is about
  0.027% of the radius: 0.014 mm at 50 mm, 0.027 at 100, 0.041 at 150 and 0.082 at 300. Large circles can therefore
  miss the 0.05 mm grid by a step or two. yofu/dxf uses [the same style of arc approximation][yo-arc] (inferred: same error).
- **Confirmed:** it requires Go 1.27.3; groundhog's `go.mod` says 1.27.0.

### canvas

- **Confirmed (tested):** `ParseSVG` [converts `width` to pixels][ca-vb], then passes it to a constructor that [expects millimeters][ca-new].
- **Confirmed:** [`drawShape`][ca-draw] has no `use` case. `defs` are handled separately, and [style rules apply in file order][ca-css].
- **Confirmed (tested):** `Flatten(0.02)` on 2,000 random cubics in a 100-unit square had a median error of 0.031, a
  99th percentile of 0.124 and a maximum of 1.51. Its circle flattening did stay within tolerance. yofu's `Flatten(0.02)`
  never exceeded 0.015 on 3,000 random cubics.

### yofu/dxf

- **Confirmed (tested):** [block expansion][yo-ins] fails for mirrored inserts, and for bulged polylines under uneven scale. Applying the
  insert's transform to the finished curves instead, with [`Transform2`][yo-t2], handled both. That prototype was about 15 dense lines.
- **Confirmed (tested):** if a file has no layer table, entities named `CUT` come back on layer `0`. The parser
  [looks the name up][yo-lay] and [ignores a failure][yo-lay2].
- **Confirmed (tested):** of the ezdxf files, two failed to load normally: one deliberately damaged, one with an odd hatch.
  [`Recover`][yo-rec] exists for damaged files; not tested. I checked loading only, not the geometry of these files.
- **Confirmed (tested):** paper-space entities appear alongside model space, but are flagged. Hidden layers are returned too.

### Units

- **Confirmed:** CSS defines [1 px as 1/96 inch][css]. Inkscape [changed from 90 to 96 dpi in 0.92][ink]. **(tested)** An A4 page from
  Inkscape 0.48 came out 196.88 mm wide instead of 210. okage has a [`WithDPI`][ok-dpi] option, and Inkscape records its version in the file.
- **Confirmed (ezdxf documentation, not Autodesk's):** DXF values are [unitless without `$INSUNITS`][ez-units], and block units are not converted automatically.

## What groundhog must write

Sizes are estimates (inferred) from my prototypes and from library file sizes, without tests.

| Piece | Lines |
|---|---|
| SVG adapter: walk okage's tree, convert to mm, read layer names | 150-250 |
| SVG checks: text, clipping, masks, images, old dpi, missing size | 100-150 |
| DXF adapter: units, layers, visibility, color resolution, model space only | 150-200 |
| DXF block walk, with a depth limit | 80-120 |
| DXF gaps: fit-point splines, finer rational splines, missing layer table | 100-200 |
| **Total** | **about 600-900** |
| Fallback instead of okage: XML walk, units, CSS, `use`, transforms, path grammar, arcs | 1,000-1,500 more |

For scale, canvas's [SVG reader][ca-svg] is 1,540 lines and still has the gaps above.

## Licenses and weight

- MIT and BSD-3 code can be used in a GPL-3.0-or-later program if notices are kept (inferred; the GNU license list did not
  respond). okage carries several notices, one per ported project, so releases need a third-party notices file.
- Every option builds without cgo **(tested)**. The recommended pair adds roughly 6.7 MB to a binary.
- canvas's `go.mod` also names Fyne, Gio and database drivers. They are not linked, but they enlarge `go.sum` (89 lines against 4).

## Unknown

- Whether okage will stay maintained and keep its API. Most of its history is six weeks old.
- How either library handles files from the current Inkscape, Illustrator or Silhouette Studio. No Inkscape was available here;
  the newest real file tested came from Inkscape 1.4.2.
- Which units, layers and curve types Inkscape's own DXF export writes.
- Behavior on hostile or very large files. Nothing was fuzzed.

## What this means for "How SVG and DXF artwork becomes passes"

- **Both formats can feed one model:** layer name, stroke color, fill, closed or open, and points in mm. Passes can be chosen by
  layer or color for either format.
- **SVG layer names are optional and may repeat**, so match on label but report the `id` too.
- **DXF colors need resolving:** entity, then block, then layer.
- **Hidden layers:** skip in both formats, and say so. okage drops them before groundhog sees them.
- **Shapes with no visible paint:** okage marks them invisible. Decide whether they cut.
- **Filled shapes without a stroke** are common in real files, so passes cannot rely on stroke color alone.
- **Clipping:** decide between an error and cutting the unclipped outline. Real clipping is a separate feature.
- **Text:** ask for "Object to Path" first. Outlining it ourselves depends on finding the user's fonts.
- **DXF without units:** require a flag such as `--units mm`, rather than assuming.
- **Tolerance:** flatten at about 0.01-0.02 mm, leaving room for the arc error above and rounding to 0.05 mm.

## Method

Test programs were throwaway and are not in this repository. Versions are the commits linked below; okage is tag v0.27.1.

[prev]: cameo-4-pro-communication.md#artwork
[ok]: https://github.com/xo/okage/tree/a7bbb7ce40e029afd3e9825595a34d2e8b50b7cb
[ok-doc]: https://github.com/xo/okage/blob/a7bbb7ce40e029afd3e9825595a34d2e8b50b7cb/svg/doc.go
[ok-lic]: https://github.com/xo/okage/blob/a7bbb7ce40e029afd3e9825595a34d2e8b50b7cb/LICENSE
[ok-slic]: https://github.com/xo/okage/blob/a7bbb7ce40e029afd3e9825595a34d2e8b50b7cb/svg/LICENSE
[ok-group]: https://github.com/xo/okage/blob/a7bbb7ce40e029afd3e9825595a34d2e8b50b7cb/svg/usvg_parser_converter.go#L889-L970
[ok-fonts]: https://github.com/xo/okage/blob/a7bbb7ce40e029afd3e9825595a34d2e8b50b7cb/svg/usvg_text_fontdb.go#L485-L535
[ok-arc]: https://github.com/xo/okage/blob/a7bbb7ce40e029afd3e9825595a34d2e8b50b7cb/svg/usvg_parser_shapes.go#L377
[ok-dpi]: https://github.com/xo/okage/blob/a7bbb7ce40e029afd3e9825595a34d2e8b50b7cb/svg/usvg_parser_options.go#L294
[ca]: https://github.com/tdewolff/canvas/tree/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a
[ca-svg]: https://github.com/tdewolff/canvas/blob/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a/svg.go
[ca-vb]: https://github.com/tdewolff/canvas/blob/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a/svg.go#L72-L115
[ca-new]: https://github.com/tdewolff/canvas/blob/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a/canvas.go#L725-L726
[ca-draw]: https://github.com/tdewolff/canvas/blob/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a/svg.go#L1051-L1115
[ca-css]: https://github.com/tdewolff/canvas/blob/4a6c3b3d28c05f5d4a87de73bc50de4e789e488a/svg.go#L863-L884
[os]: https://github.com/srwiley/oksvg/tree/de4b483dcb4878303d42ac37a14b462ef48a3352
[os-madder]: https://github.com/srwiley/oksvg/blob/de4b483dcb4878303d42ac37a14b462ef48a3352/path_style.go#L23
[vg]: https://github.com/vibrantgio/svg/tree/b62a6a377553ce9fb3b6ebfb656e36ba4a86bd53
[ru]: https://github.com/rustyoz/svg/blob/1aeec84fa7e29d23f13cb6401050981ff18ccfaf/svg.go
[jv]: https://github.com/JoshVarga/svgparser/tree/5eaba627a7d11a384dde3802ac251442e14d87ef
[la]: https://github.com/lafriks/go-svg/tree/2a0e6e8f2eee7fb4cb068b2415808dd6435b15fc
[jp]: https://github.com/jphsd/xml/tree/5866aca7c00645b6335609c1c35cffe88728b7f3
[ab]: https://github.com/abzicht/svgocode/tree/7a7b39e1385486520003fadf52ed7b3cbea81bb3
[ji]: https://github.com/jilieryuyi/go-svg/tree/d4c2d5e36419e864823d54c9491172f139ba2b01
[yo]: https://github.com/yofu/dxf/tree/b17aa67668c3d3b320722e825e4c4fbccf28e457
[yo-flat]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/path/path.go#L67-L95
[yo-units]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/parse_header.go#L76-L80
[yo-layer]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/table/layer.go#L181-L211
[yo-spl]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/path/path.go#L446-L472
[yo-arc]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/geometry/geometry.go#L215-L234
[yo-ins]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/edit.go#L201-L258
[yo-t2]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/path/path.go#L636-L646
[yo-lay]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/drawing/drawing.go#L202-L210
[yo-lay2]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/parse_polyline.go#L18-L23
[yo-rec]: https://github.com/yofu/dxf/blob/b17aa67668c3d3b320722e825e4c4fbccf28e457/dxf.go#L373
[gc]: https://github.com/unitedrhino/go-cad/tree/37ad04765dc304d4db9f28ff5137c4ecd1133e13
[gc-lim]: https://github.com/unitedrhino/go-cad/blob/37ad04765dc304d4db9f28ff5137c4ecd1133e13/README_en.md
[ix]: https://github.com/ixmilia/dxf-go/tree/3e7d185bbc5e1b7151dbf0f960a26064c4b5a241
[rp]: https://github.com/rpaloschi/dxf-go/tree/946d856c548ad7cfc2a1af2e10e5ec98f9327743
[ez]: https://github.com/mozman/ezdxf/tree/fa59c13160972f0c0277e032d280c45734f5ab1d
[ez-units]: https://ezdxf.readthedocs.io/en/stable/concepts/units.html
[is]: https://github.com/fablabnbg/inkscape-silhouette/tree/aa6ce7cd990c1f2f277d26808f67b5a958ccc1dd
[css]: https://www.w3.org/TR/css-values-3/#absolute-lengths
[ink]: https://wiki.inkscape.org/wiki/index.php/Release_notes/0.92

# API: reading, writing, plans

How the package's functions behave in every format. The format pages
([heif](heif.md), [jpeg](jpeg.md), [png-webp](png-webp.md),
[raw](raw.md)) say where each value is read from and written to;
[exif](exif.md) and [xmp](xmp.md) cover the metadata itself.

## Reading

Every function takes an `io.ReaderAt` and the file's size, and reads only
what it needs: marker segments, boxes, chunks or IFDs up to the metadata,
never the image data.

| Function | Returns |
|---|---|
| `ReadOrientation` | how the image is shown, 1 to 8 |
| `ReadImageSize` | the size as stored, and with `Shown()` as shown |
| `ReadExif` | orientation, date taken (with fraction and offset), GPS position and time |
| `ReadXMP` | the XMP packet's bytes, nil without one |
| `ParseXMP` | title, description, keywords and rating of a packet |
| `ReadComment` | a GIF's comment extensions |

The format is recognised from the file's first bytes. HEIF is tried
first, so reading a HEIF file costs the same as it did before the other
formats existed.

## Everything at once: ReadAll

`ReadAll(r, size)` reads everything this package reads from a file in one
call. It tells the format once and parses JPEG, HEIF, PNG and GIF files
once for all their parts; the other formats read each part as its own
function does. The result equals the separate calls' (`ReadExif`,
`ReadXMP` with `ParseXMP`, `ReadIPTC` with `ParseIPTC`, `ReadImageSize`,
`ReadOrientation`, `TakenFrom`, `ReadVideo`). `TestReadAllEqualsSeparateCalls`
checks that on every corpus file, and those functions are checked against
ExifTool.

`Metadata` holds:

- **A summary.** `Taken` (with its source), `GPS`, `Camera`, `Size`,
  `Orientation`, `Title`, `Description`, `Keywords`, `Rating`,
  `Regions`, `PersonInImage` and `ContentIdentifier`. Each field comes
  from the first part that has it: XMP, then IPTC, then Exif
  (`XPTitle`; `ImageDescription`, `XPComment`, `XPSubject`;
  `XPKeywords` split at `;`). A GIF's comment is the description's last
  resort. A movie's summary is its `Video`'s, and `Taken.Source` is
  `SourceMovie`.
- **The parsed parts.** `Exif`, `XMP`, `IPTC`, and `Video` for a movie, for
  whatever the summary leaves out.
- **`Errors`.** Each part's own error. A broken XMP packet doesn't lose the
  Exif. `Errors.Err()` joins them. The call itself fails only for a file of
  no format this package reads (`ErrUnknownFormat`).

On the benchmark files (HEIC), `ReadAll` takes 2.5 to 5 times less time
than the separate calls an importer would make. It reads 2.5 to 5 times
fewer bytes (6 to 9 read calls instead of 40 to 46) and makes 3 to 5 times
fewer allocations (`BenchmarkReadAll`).

## Image size: ReadImageSize

`ReadImageSize` returns the image's width and height as stored, and the
orientation `ReadOrientation` gives. `Shown()` is the size as the image is
displayed: swapped for orientations 5 to 8, which turn it a quarter. Each
format's size comes from the image itself, not from metadata about it:

| Format | Size from |
|---|---|
| JPEG | the frame header (SOF), not Exif's PixelXDimension |
| PNG | IHDR |
| WebP | VP8X's canvas, else the VP8 or VP8L frame |
| HEIF | the primary item's `ispe` (a grid's output size), before `clap` |
| JPEG XL | the codestream's SizeHeader |
| Camera RAW | the full-size image; see [raw](raw.md) |
| QuickTime, MP4 | the first video track's size, its matrix as the orientation |
| Matroska, WebM | the first video track's PixelWidth and PixelHeight; see [matroska](matroska.md) |
| GIF | the logical screen |
| BMP | the info header (a top-down image's negative height as its absolute value) |

The tests check every corpus file and the RAW samples against ExifTool's
composite `ImageSize`. An orientation write leaves the stored size as it
was, which the dispatch fuzz target checks.

## Image data hash: HashImageData

`HashImageData(r, size, w)` writes the file's image data, without its
metadata, to `w`. With `w` a hash, the sum is what ExifTool gives as
ImageDataHash with the same `-api ImageHashType` (MD5, SHA256, SHA512):

```go
h := sha256.New()
_, err := mediameta.HashImageData(f, size, h)
// ExifTool: -ImageDataHash -api ImageHashType=SHA256
```

A metadata write leaves the sum as it was, so comparing it before and
after a write shows the image is unchanged. Two files with the same sum
hold the same image whatever their metadata.

| Format | Image data |
|---|---|
| JPEG | the scans, from the first SOS marker to EOI, leaving out the segments between scans. A scan's data after its last RST marker or stuffed 0xFF is left out when a segment, not the next scan, follows it. ExifTool does the same. |
| PNG | the IDAT chunks' data (and a JNG's JDAT, JDAA) |
| WebP | the VP8, VP8L, ALPH, ANIM and ANMF chunks' data, with padding |
| HEIF | every coded image item (av01, avc1, hvc1, lhv1, hvt1), tiles, thumbnails and auxiliary images included, by item id |
| JPEG XL | the jxlc and jxlp payloads (jxlp's with its part index); a bare codestream is the whole file |
| TIFF-based RAW | the strips and tiles of each IFD and SubIFD, a SubIFD's before its parent's. Previews are left out: a CR2's IFD0, a DNG's reduced JPEG, the thumbnail in IFD1, an ARW's preview in IFD0. A Panasonic RW2's raw data, to the end of the file. |
| RAF | the raw data blocks the header points to |
| QuickTime, MP4, CR3 | each video and sound track's chunks, in chunk-offset order |
| AVI | each `LIST movi` chunk's data after its type, with its pad byte, as stored (chunk headers, `ix##` indexes and `JUNK` included), in file order, OpenDML's `RIFF AVIX` extensions too |

ExifTool gives no ImageDataHash for an Olympus ORF, whose header isn't
TIFF's. This package hashes the ORF's strips. The tests compare the sum
with ExifTool's on every corpus file, the RAW samples, every JPEG XL
layout, and progressive and restart-marker JPEGs, WebP files and movies
made with jpegtran, cwebp and ffmpeg. The fuzz targets check that every
metadata, orientation and rotation write leaves it as it was.

In the formats whose image data is found by offsets (TIFF and RAW strips
and tiles, HEIF item extents, a movie's chunks), a malformed file can
declare image data over its own metadata, or past the end of the file.
A write that would change any of it is refused with `ErrUnsupported`.
That covers an edit of bytes the image data claims, and a write that
grows or shrinks a file whose image data runs past its end, where
appended bytes would fall into it. The ranges are checked as declared,
before they're cut at the end of the file.

## Writing

One naming scheme covers every write:

- **`Plan…` functions** (`PlanRotation`, `PlanOrientation`, `PlanExif`,
  `PlanXMP`, `PlanIPTC`, `PlanMetadata`, `PlanVideoMetadata`) compute an
  edit of a file without writing it, as a `Plan`.
- **`Set…` functions** with the same names (`SetRotation`, …,
  `SetVideoMetadata`) stream that edit to an `io.Writer`: the same bytes
  as the plan's `WriteTo`.
- **`Edit…` functions** (`EditExif`, `EditXMP`, `EditIPTC`) change
  metadata held in memory (TIFF data, an XMP packet, IPTC-IIM data), not
  a file.

Edits of a file's Exif, XMP and IPTC fields go through `PlanMetadata` and
`SetMetadata`, with only the parts needed: in HEIF, JPEG, PNG, WebP, TIFF
and DNG (IPTC in JPEG and PNG; a movie's fields through `PlanVideoMetadata`).
The orientation and rotation
functions take every format the package writes (HEIF, JPEG, PNG, WebP,
camera RAW, QuickTime and MP4) and look at the file to tell which.

Neither ever writes to the source. On an error the writer may hold part
of a file, so write to a temporary file and rename it over the original
only once the call has succeeded.

### Plan

```go
type Plan struct {
	InPlace bool    // the edit keeps the file's size
	Patches []Patch // every byte that changes, when InPlace
	Size, NewSize int64
}
func (p *Plan) WriteTo(dst io.Writer) (int64, error)
func (p *Plan) Apply(w io.WriterAt) error
```

- `WriteTo` streams the edited file: `NewSize` bytes, the same output as
  the matching `Set…` function. The source must not change between
  planning and writing.
- When `InPlace` is true, `Patches` hold every byte that changes. They
  are sorted, don't overlap, and lie within the file. `Apply` writes them
  to a copy of the source (a clone, say), and the result is byte for byte
  what `WriteTo` writes. A clone edited in place keeps its unchanged
  blocks shared, and the write takes time in proportion to the patches,
  not the file.
- When `InPlace` is false, `Apply` returns `ErrNotInPlace` and writes
  nothing.

An edit that changes nothing gives an in-place plan with no patches.

### Several standards at once: PlanMetadata

```go
type MetadataEdit struct {
	Exif *ExifEdit
	XMP  *XMPEdit
	IPTC *IPTCEdit // JPEG and PNG
}
func PlanMetadata(src io.ReaderAt, size int64, edit MetadataEdit) (*Plan, error)
func SetMetadata(src io.ReaderAt, size int64, dst io.Writer, edit MetadataEdit) error
```

`PlanMetadata` plans one edit of a file in every standard it names, so a
caller can validate all parts before writing. If planning fails,
`SetMetadata` writes nothing to the destination. If writing fails,
discard the partial output or partly patched copy and retry with a fresh
destination.

- **Parts run in order:** the Exif part (the file's Exif through
  `EditExif`), then the IPTC part (its IPTC-IIM data through `EditIPTC`),
  then the XMP part (its packet through `EditXMP`). Each part is planned on the file the parts before it
  make, and the result is byte for byte what writing them one after
  another gives.
- **Parts are optional:** a nil part, or one with every field left at its
  zero value, leaves its standard as it is. An edit with no part changes
  nothing: an in-place plan without patches.
- **In place:** the plan is in place when every part is. Its patches then
  hold every byte any part changes, as the last part leaves it.
- For an edit that cannot run in place, the planner buffers the resulting
  file only if another part follows. The last part writes directly to the
  destination. In-place parts are read through their patches.
- **IPTC outside JPEG and PNG:** refused with `ErrUnsupported`. A PNG's
  IPTC is a raw profile text chunk (see [png-webp](png-webp.md)).

### Scope of removal

Each edit applies to the selected standard. If both Exif and XMP hold
coordinates, removing only Exif GPS leaves the XMP position visible to
`ReadAll`. To remove the position from both, pass this to `SetMetadata`:

```go
mediameta.MetadataEdit{
    Exif: &mediameta.ExifEdit{RemoveGPS: true},
    XMP:  &mediameta.XMPEdit{RemoveGPS: true},
}
```

This does not scrub every possible location reference. Check other
fields, embedded media and sidecars separately before sharing a file.

The writer handles the bytes it replaces as follows:

- A new value that fits where the old one was is written over it, and
  the rest of that space is zeroed (Exif, PNG/WebP chunks, HEIF items)
  or filled with whitespace (XMP padding).
- A segment or chunk that is replaced is not copied to the output.
- HEIF item data that moves to the end of the file has its old bytes
  overwritten with zeros.
- Inside Exif, a removed GPS position and IFDs that move are zeroed (see
  [exif](exif.md)).

### A capture date everywhere: SetCaptureDate

A file can carry its capture date in several fields, and readers pick
different ones. `SetCaptureDate` (and `PlanCaptureDate`) writes one date
into all of those the file has, so none disagrees afterwards, and
returns each field it changed, before and after. `CaptureDates` lists the
fields a file has and their values, so a caller can see a disagreement
before writing.

| Format | Fields updated where present | Standard field when there's none |
|---|---|---|
| JPEG, HEIF, TIFF-based | Exif DateTimeOriginal (offset, sub-seconds), XMP `photoshop:DateCreated`, `xmp:CreateDate`, `exif:DateTimeOriginal`, IPTC Date Created (JPEG) | Exif DateTimeOriginal, with OffsetTimeOriginal when the offset is known |
| PNG, WebP | the same, where the file has them | XMP `photoshop:DateCreated` |
| QuickTime, MP4 | Keys `com.apple.quicktime.creationdate` and user data `©day` (each in its own offset form), the movie header's creation time (UTC), the XMP packet's dates | the movie header's creation time |

- A field the file doesn't have isn't added (beyond the standard one for
  a file with no capture date at all).
- Exif DateTimeDigitized means when the image was digitized (a scan's
  date): it's never added, and changed only where it equalled the old
  capture date.
- A date whose offset isn't known (a clock time) keeps the offset each
  field has, its new clock time in that zone: Exif's OffsetTimeOriginal
  stays, a movie's Keys date keeps its offset. A field without an offset
  gets the clock time alone.
  The offset is kept as it is, not the zone's rules: a date moved across a
  daylight-saving change keeps the old offset (+02:00 in winter, say), as
  a camera's clock, which doesn't follow DST, would have it.
- In a movie, the track and media headers' times and every duration stay
  as they are. The movie header (UTC) takes the Keys date's offset for a
  clock time, else the clock time as UTC.
- The write is the usual one: lossless, the image data untouched, read
  back before it's planned.
- To write the date together with other changes in one plan, take the
  edit from `CaptureDateEdit` (a `MetadataEdit`, for `PlanMetadata`) or
  `CaptureDateVideoEdit` (a `VideoEdit`, for `PlanVideoMetadata`), add
  the other changes to it, and leave its date fields as they are.

## Errors

| Error | Meaning |
|---|---|
| `ErrUnknownFormat` | the file is of no format the function takes: one this package doesn't read, or, for a function that takes one format (`ReadVideo`, `ReadPreviews`, `ReadEmbedded`), another |
| `ErrMalformed` | the file breaks its own structure: a length past its container, a truncated header, too many segments, XML that doesn't parse |
| `ErrUnsupported` | a structure this package can't change safely. The file is left as it is rather than risk a wrong result. |
| `ErrNotInPlace` | `Plan.Apply` when `InPlace` is false, even if the size stays the same |
| `ErrXMPRepaired` | from `ParseXMP` (and in `ReadAll`'s `Errors.XMP`), with the fields it read: a packet malformed only by characters XML doesn't allow, read leniently as ExifTool reads it (see [xmp](xmp.md)). Not a failure: the fields are good. |
| `ErrOrientationInExif` | a `MetadataEdit` whose Exif part sets a HEIF image's orientation; use `SetOrientation` (see [heif](heif.md)) |

Test for these errors with `errors.Is`. A destination error can pass
through unchanged, without a `mediameta:` prefix.

## Hostile input

Every parser treats its input as untrusted and is fuzzed in CI. Lengths
are checked against their container, counts against the bytes that are
left, and nesting and sizes are capped. A malformed file gives an error,
never a panic or a hang. A fuzz input that takes more than 5 s fails.

## Performance

CI benchmarks each pull request against its base on the same runner,
with the runs interleaved. Any increase in allocations or bytes read per
operation fails the check, as does a clear slowdown.

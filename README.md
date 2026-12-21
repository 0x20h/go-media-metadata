# go-media-metadata

go-media-metadata reads and writes metadata of image and video files in
pure Go, with no cgo and no external tools. Writes are lossless: only the
metadata asked for changes, and the encoded image data is copied byte for
byte.

The module is `github.com/0x20h/go-media-metadata`; its package is named
`mediameta`.

## Install

```sh
go get github.com/0x20h/go-media-metadata
```

## Use

```go
import mediameta "github.com/0x20h/go-media-metadata"

in, err := os.Open("photo.heic")
// ...
info, _ := in.Stat()

o, err := mediameta.ReadOrientation(in, info.Size())
fmt.Println(o) // e.g. "rotated 90° clockwise"

m, err := mediameta.ReadAll(in, info.Size()) // everything at once
fmt.Println(m.Taken.Time, m.Taken.Source, m.GPS, m.Title, m.Keywords)

s, err := mediameta.ReadImageSize(in, info.Size())
fmt.Println(s.Shown()) // e.g. 3024 4032

x, err := mediameta.ReadExif(in, info.Size())
fmt.Println(x.DateTimeOriginal, x.OffsetKnown, x.GPS)

// Rotate losslessly: write to a temporary file, then rename it over the
// original once SetRotation has succeeded.
tmp, err := os.CreateTemp(filepath.Dir("photo.heic"), "photo-*.heic")
// ...
err = mediameta.SetRotation(in, info.Size(), tmp, 180)

// Or plan the edit, and where it keeps the file's size, patch a copy of
// the file in place: a few bytes, whatever the file's size.
plan, err := mediameta.PlanRotation(in, info.Size(), 180)
// ...
if plan.InPlace {
	err = plan.Apply(clone) // an io.WriterAt holding the source's bytes
} else {
	_, err = plan.WriteTo(tmp)
}
```

## Status

Early, and growing format by format.

| Format | Orientation | Exif | XMP |
|---|---|---|---|
| HEIF / HEIC / AVIF | read, write (`irot`, `imir`) | read, write, edit | read, write, edit |
| JPEG | read, write (Exif tag) | read, write, edit | read, write, edit, extended XMP |
| PNG, WebP | read, write (Exif tag) | read, write, edit | read, write, edit |
| Camera RAW (DNG, CR2, CR3, NEF, ARW, ORF, RW2; RAF read only) | read, write in place | read | read |
| JPEG XL | read (codestream) | read, write, edit | read, write, edit |
| QuickTime (MOV), MP4 | read, write (track matrix) | | |
| MPEG-2 TS, MTS, M2TS (AVCHD) | read (always 1) | | |
| Matroska (MKV), WebM | read (projection roll) | | |
| AVI | read (always 1); date written in place | | |
| ASF (WMV, WMA), FLV, MPEG-PS | read (always 1) | | |
| GIF | | | read |
| BMP | | | |

`ReadPreviews` finds the JPEG previews a camera RAW embeds, with their
offsets and sizes.

`ReadEmbedded` finds the media a JPEG carries after its image (a Motion
Photo's video, an Ultra HDR gain map), and every JPEG write keeps it
intact.

`ReadVideo` reads a movie's recording date, duration, GPS position,
orientation and size, make and model, Live Photo content identifier, and
title, description, keywords and rating;
`SetRotation` and `SetOrientation` set its orientation in place;
`SetVideoMetadata` and `PlanVideoMetadata` set its recording date and
place, title, description, keywords and rating;
`RewriteMovie` puts its index first (fast start), optionally without its
metadata, and can give a video track with B-frames the edit list that
starts it at its first frame.
It also reads an AVCHD camcorder's MTS or M2TS: the recording date, GPS
position, make and model from the video stream's MDPM, and the duration
and size; and a Matroska or WebM file's duration, recording date, title,
size and rotation.
In an AVI file `SetVideoMetadata` sets the recording date alone, in place,
where the file has one (IDIT, INFO's ICRD, Nikon's DateTimeOriginal and
CreateDate): it refuses a file without one (`ErrNoDateField`) and a date
that doesn't fit without moving the media data (`ErrNoRoom`).

`ParseXMP` and `EditXMP` read and change an XMP packet's title,
description, keywords, rating, face regions (MWG) and the people shown,
whatever file holds the packet. `ParseXMP` also reads the packet's GPS
position, its creation dates and its orientation, and `MergeXMP` combines
a file's XMP with a sidecar's.
In a JPEG, `ReadIPTC`, `ParseIPTC`, `EditIPTC` and `SetIPTC` read and
change the IPTC-IIM title, keywords and description that mirror them.

## Documentation

- [API](docs/api.md): reading, `Set…` and `Plan…`, in-place writes,
  errors
- Formats, covering where each value lives and how it's written:
  [HEIF](docs/heif.md), [JPEG](docs/jpeg.md),
  [PNG and WebP](docs/png-webp.md), [JPEG XL](docs/jxl.md),
  [Camera RAW](docs/raw.md), [QuickTime and MP4](docs/quicktime.md),
  [MPEG-2 TS, MTS, M2TS](docs/m2ts.md), [Matroska and WebM](docs/matroska.md),
  [GIF and BMP](docs/gif-bmp.md)
- [Exif](docs/exif.md): the fields (camera, lens and exposure among
  them), writers' quirks compared with ExifTool, `EditExif`, and
  `ReadTaken`: the date taken from Exif, XMP or IPTC
- [XMP](docs/xmp.md): `ParseXMP` and `EditXMP`
- [IPTC](docs/iptc.md): `ParseIPTC`, `EditIPTC`, and a JPEG's IPTC-IIM
- [Benchmarks](docs/benchmarks.md): against ExifTool, and how to repeat them

## Guarantees

- **Lossless:** image data is never decoded or re-encoded. Tests check
  that it is byte-identical after every write. `HashImageData` gives the
  same hash as ExifTool's ImageDataHash, so you can check it yourself.
- **Safe on hostile input:** every parser is fuzzed. Lengths are checked,
  counts are bounded by the bytes available, and nesting is capped.
  Malformed input gives an error, never a panic or an endless loop.
- **Never the source:** a write goes to the `io.Writer` you pass, or, for
  `Plan.Apply`, to the copy you pass. On an error that writer may hold
  part of a file, so rename it over the original only on success.
- **Replaced data:** the writer zeros or omits the bytes it replaces.
  Other standards can still hold the same value. For example, removing
  Exif GPS leaves XMP GPS intact. See [GPS removal](docs/api.md#scope-of-removal).

## Specifications

- ISO/IEC 14496-12 (ISO base media file format), ISO/IEC 23008-12 (HEIF)
- ITU-T T.81 (JPEG), PNG (Third Edition), the WebP container
- TIFF 6.0, CIPA DC-008 (Exif 2.32, plus Exif 3.0's GPS altitude
  references)
- ISO 16684-1 and the Adobe XMP Specification, Parts 1 to 3
- Apple QuickTime File Format: movie and track headers, the Keys
  metadata (`keys`, `ilst`) and user data text entries; ISO 6709 for
  locations, ISO 8601 for dates

## Licence

MIT, see [LICENSE](LICENSE). Test data: see [NOTICE](NOTICE).

## AI-Assisted Development

This project is developed with extensive assistance from AI coding agents, primarily Claude Code by Anthropic.

AI agents contribute to implementation, testing, documentation, and maintenance. Their involvement is acknowledged in Git commit metadata.

The project maintainer directs development and is responsible for reviewing contributions, maintaining the project, and addressing reported issues.

AI-generated code is subject to the same licensing and contribution requirements as other code. The use of AI does not establish that generated code is free of third-party intellectual property rights.

The project is distributed under the MIT License. Third-party dependencies and included assets are subject to their respective licenses.

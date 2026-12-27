# Changelog

## v0.2.13 (2026-12-27)

No breaking changes in the API.

### Added

- `Exif.GPSTime`: the Exif GPS date and time stamps, in UTC (when the
  receiver took its position), in every format whose Exif is read
  (#259).

## v0.2.12 (2026-12-22)

No breaking changes in the API. `HashImageData` of QuickTime reference
movies changes once (see Changed).

### Changed

- `PlanMetadata` (and `SetMetadata`): a last part that isn't in place is
  no longer written to a buffer while planning; only a part with
  another after it is. Planning a title edit of a large JPEG no longer
  copies the file in memory (#248).
- **`HashImageData` of a QuickTime reference movie** (#246): chunks
  whose data reference names another file are no longer hashed, because
  they aren't this file's image data. Before, they were read from this
  file at their offsets, which point into the other file. The hash of
  such a movie changes once. Movies whose media is all in the file (nearly
  all) hash as before. The image data guard's walk skips them the same
  way.

### Fixed

- `ReadTaken` takes a PNG's IPTC Date Created (raw profile), as
  `ReadAll` already did. Before, a PNG with only an IPTC date read as
  `SourceNone` (#251).
- `SetVideoMetadata` replaces every value of a Keys keywords item that
  has several data boxes. Before, only the first was replaced and the
  old keywords stayed (#257).
- An XMP packet followed by bytes after its xpacket end instruction (a
  NUL terminator, as some phones write a HEIF XMP item) reads without a
  repair, and an edit no longer fails on it (#254). What follows the end
  instruction isn't part of the packet (XMP Part 1 7.3.2). Reads ignore
  it, and writes keep it as it was. A HEIF file's other XMP items, such
  as a gain map's, stay byte for byte.
- `PlanRewriteMovie` (and `RewriteMovie`) refuse, with `ErrUnsupported`,
  a movie whose image data the rewrite would change: a video or sound
  chunk outside every `mdat` that runs past the box holding it, into
  bytes the rewrite moves or leaves out. Before, such a malformed movie
  was rewritten with a different `HashImageData`. It's the image data
  guard metadata writes already apply. Found by `FuzzRewriteMovie`.
- `RewriteMovie` and `SetVideoMetadata` of a reference movie keep its
  `HashImageData` when they move this file's bytes (#246). A data
  reference entry that says another file but names none (no location) is
  refused, with `ErrUnsupported`: where its chunks are can't be told.
  Found by `FuzzRewriteMovie`.

## v0.2.11 (2026-12-13)

No breaking changes.

### Fixed

- `ReadAll` reads a QuickTime or MP4 movie's XMP (#240). `Metadata.XMP`
  and `Errors.XMP` are filled as for an image, and so are
  `PersonInImage`, `Regions` and `MicrosoftRegions`. Title, Description,
  Keywords and Rating fall back to the XMP's where the movie's own tags
  have none, as its date and GPS already did. Before, people and face
  regions written with `VideoEdit.XMP` didn't come back through
  `ReadAll`. `ReadVideo` is unchanged.

## v0.2.10 (2026-12-01)

No breaking changes.

### Fixed

- `SetCaptureDate`: a DateTimeDigitized with the capture date's clock time
  but no offset tag (cameras often write OffsetTimeOriginal alone) counts
  as equal to the old capture date and moves with it. Only one whose
  clock time differs (a scan's date) stays.

## v0.2.9 (2026-12-01)

No breaking changes.

### Added

- **Capture dates:** `SetCaptureDate` and `PlanCaptureDate` set a file's
  capture date in every field it already has, so none disagrees
  afterwards: Exif DateTimeOriginal (with its offset and sub-seconds), XMP
  `photoshop:DateCreated`, `xmp:CreateDate` and `exif:DateTimeOriginal`,
  IPTC Date Created; a movie's Keys creation date and `©day` (each in its
  own offset form), its movie header's creation time (UTC) and its XMP
  dates. A field the file doesn't have isn't added, except that a file
  without any capture date gets its format's standard one: Exif
  DateTimeOriginal for JPEG, HEIF and TIFF-based files, XMP
  `photoshop:DateCreated` for PNG and WebP, the movie header's creation
  time for a movie. Exif DateTimeDigitized is never added and is changed
  only where it equalled the old capture date. Each returns the fields
  changed, before and after. `CaptureDates` lists a file's capture date
  fields and their values, so a caller sees disagreements before writing
  (#232). `CaptureDateEdit` and `CaptureDateVideoEdit` give the edit
  itself, for a caller to add its other changes (keywords, a title, a
  place) and plan the whole at once (#236). A date whose offset isn't
  known (a clock time) keeps each field's own offset, where it has one,
  with the new clock time in that zone; a movie header then takes the
  Keys date's offset for its UTC time (#237).
- **Canon lens id:** `Camera.LensID`, `LensFocalMin`, `LensFocalMax` and `LensMaxAperture`:
  the lens a Canon camera identifies by number (its maker note's
  CameraSettings LensType, 0 without one or for 65535) with the lens's
  focal range and widest f-number from the same CameraSettings, in JPEG,
  CR2 and CR3. The id is exposed as written, with no name: several
  lenses share an id, and a name table isn't part of this library
  (#183).

### Fixed

- A Canon maker note's values stored outside their entry (its LensModel,
  0x0095) are read in CR2 and other TIFF-based RAW files too, and a
  CR3's maker note (CMT3) is read.

### Behaviour worth knowing

- `Camera` has four new fields (`LensID`, `LensFocalMin`, `LensFocalMax`,
  `LensMaxAperture`); code that compares whole structs sees them.
- `ReadAll` may give a Canon CR2's or CR3's maker-note lens model where it
  gave none before.

## v0.2.8 (2026-11-21)

No breaking changes.

### Added

- **Microsoft Photo people tags:** `ParseXMP` (and `ReadAll`) read Microsoft Photo's people regions,
  Windows Photo Gallery's people tags: `MP:RegionInfo`'s `MPRI:Regions`,
  each `MPReg:PersonDisplayName` and, where given, `MPReg:Rectangle`
  ("x, y, w, h" as fractions of the image), as `XMP.MicrosoftRegions`
  and `Metadata.MicrosoftRegions`. A name without a box is kept; a box
  that isn't four fractions within the image is ignored. They're read
  apart from the MWG regions. Read only (#226).
- **Reference movies:** `RewriteMovie` and `PlanRewriteMovie` take movies with media in other
  files (QuickTime reference movies), which they refused before: a
  chunk's offset is left as it is where its sample description's data
  reference names another file, and only the chunks in this file move,
  chunk by chunk in a track that mixes both. What can't be told apart
  for certain is still refused (#179).

### Fixed

- A video edit that grows a movie box before the media data no longer
  shifts the offsets of chunks in other files (#179).
- `ReadVideo` (and `ReadAll`'s `Camera.LensModel`) read the lens model
  from the video track's own Keys (`com.apple.quicktime.camera.lens_model`,
  ExifTool's VideoKeys), where iPhones write it, when the movie's Keys
  have none (#228).

### Behaviour worth knowing

- `XMP` and `Metadata` have a new field, `MicrosoftRegions`; code that
  compares whole structs sees it.
- `RewriteMovie` writes reference movies it refused before.
- `ReadVideo` gives a lens model for iPhone clips that gave none.

## v0.2.7 (2026-11-21)

No breaking changes.

### Added

- **AVI image data hash:** `HashImageData` takes AVI files: the data of
  each `LIST movi` chunk, as stored, OpenDML's `RIFF AVIX` extensions
  included, so the sum is ExifTool's ImageDataHash. The AVI date writes
  never touch `movi`, so the hash stays the same across them (#222).
- **Camera Exif in videos:** `ReadVideo` and `ReadAll` read the Exif
  block some cameras write into a movie or an AVI: QuickTime user data
  `QVMI` (Casio), `MVTG` (Fujifilm), `RMKN` (Ricoh) and `SIGM` (Sigma);
  an AVI stream's `strd` chunk starting `AVIF`, and Casio's `JUNK` chunk
  starting `QVMI`. Its date taken, Make, Model, LensModel and GPS
  position are taken where the file's own fields have none (#189).
- **Fragmented movies:** `RewriteMovie` and `PlanRewriteMovie` take
  fragmented MP4 and MOV files (moof and mdat pairs, mvex, sidx, mfra),
  which they refused before, so their metadata can be stripped and times
  zeroed. The fragments' absolute offsets (tfhd base-data-offset, tfra
  moof offsets) and a sidx's first offset follow the boxes as they move.
  Fragments or a sidx before moov are still refused (#178).

### Fixed

- `VideoEdit.Created` also sets the date in a Canon MP4's thumbnail Exif
  (DateTimeOriginal and DateTimeDigitized, in the `uuid` box's CNTH), so
  ExifTool and other tools no longer read the old date there (#180).
- HEIF writes (`SetRotation`, `SetOrientation` and their plans) refuse a
  file with an image item in idat whose extent runs past idat, with
  `ErrUnsupported`. `HashImageData` reads such an extent as ExifTool
  does, from idat's start on into the file, and an edit of meta would
  change those bytes and with them the hash. `HashImageData` itself is
  unchanged. Found by fuzzing; real files don't have such extents (none
  in the corpus) (#223).

### Behaviour worth knowing

- `HashImageData` gives a hash for AVI files, which gave
  `ErrUnknownFormat` before.
- `ReadVideo` and `ReadAll` may now give a date, camera or GPS position
  for Casio, Fujifilm, Ricoh and Sigma movies and some camera AVIs that
  gave none before.
- `RewriteMovie` writes fragmented movies it refused before.
- A date edit of a Canon MP4 also changes the thumbnail's Exif bytes.

## v0.2.6 (2026-11-20)

No breaking changes.

### Added

- **AVI dates:** `SetVideoMetadata` and `PlanVideoMetadata` write an
  AVI file's recording date (`VideoEdit.Created`, the only field
  written there): IDIT, INFO's ICRD and Nikon's DateTimeOriginal and
  CreateDate, where the file has them, each in the form it already
  has, in place. A value that grows takes its bytes from a JUNK chunk
  right after it; the media data never moves, so the indexes stay
  right (#181).
- `ErrNoDateField` and `ErrNoRoom` (both `ErrUnsupported`): an AVI
  file without a date field (none is added), and a date that doesn't
  fit without moving the media data.
- **Starting at the first frame:** `RewriteOptions.StartAtFirstFrame`
  gives a video track with composition offsets (B-frames) and no edit
  list the edit list FFmpeg's MP4 muxer writes, so players start it at
  its first frame instead of about two frames late. Other tracks stay
  as they are (#214).

### Fixed

- `RewriteOptions.ZeroTimes` zeroes the media headers' (`mdhd`)
  creation and modification times too, as documented; they were kept
  (#216).
- `EditXMP` no longer writes a property with the prefix `xml` or
  `xmlns` when a packet binds one of them to the property's namespace:
  parsers read those as XML's own, so the property was lost. It
  declares the usual prefix instead (#212).

### Behaviour worth knowing

- `SetVideoMetadata` and `PlanVideoMetadata` take an AVI file that
  gave `ErrUnsupported` before, when the edit sets only `Created`.
  Other AVI writes (rotation, orientation, other fields) still give
  `ErrUnsupported`.
- `RewriteMovie` with `ZeroTimes` now changes the `mdhd` bytes as well.

## v0.2.5 (2026-11-20)

No breaking changes.

### Added

- **ASF (WMV, WMA):** `ReadVideo` and `ReadAll` read the recording date
  (the File Properties Object's creation date, UTC, else
  WM/EncodingTime), the duration less the preroll (as ffprobe gives it;
  ExifTool's keeps the preroll), the video size, the title and the
  description. See [docs/quicktime.md](docs/quicktime.md) (#204).
- **FLV:** `ReadVideo` and `ReadAll` read the `onMetaData` script tag's
  duration, size and title, and the recording date (creationdate, else
  ffmpeg's creation_time, else metadatadate) (#205).
- Both are read only: writes give `ErrUnsupported`, as for AVI and
  MPEG-PS. `ReadAll` gives `Format` "ASF" or "FLV".
- `.github/benchgate`: `allow.txt` takes a percentage for B/op and ns/op
  rises, per benchmark, with a reason.

### Fixed

- A QuickTime or MP4 position whose degrees lack ISO 6709's leading
  zeros (`+51.1234+8.0630+100.000/`, as Android cameras write the item
  list's `©xyz`) reads, as ExifTool reads it. Before, the longitude had
  to have three integer digits and the position was dropped (#199).

### Safer writes

Every metadata write is now read back before it's planned: the edited
file, read as `ReadAll` reads it but never written out for the check,
must equal the original in everything but what the edit sets. Otherwise
the write is refused (`ErrUnsupported`). v0.2.4 did this for TIFF and
RAW orientation writes; it now covers:

- TIFF and DNG Exif and XMP edits. The fields each edit may change come
  from the edit: an Exif date, the GPS position, a title, and the
  summary fields that follow from them.
- HEIF Exif and XMP item writes: everything but the part written (and
  the summary fields that come from the parts) must read as before, the
  image size and orientation included.
- QuickTime and MP4 metadata edits (`PlanVideoMetadata`): everything but
  what the edit sets (and, for an XMP edit, what the movie reads from
  its XMP).

### Behaviour worth knowing

- A write that used to go through on a malformed file may now return
  `ErrUnsupported` instead.
- `PlanVideoMetadata` takes about twice as long as before, as it reads
  the movie's metadata twice to check the edit.
- `ReadVideo` and `ReadAll` read WMV, WMA and FLV files that gave
  `ErrUnknownFormat` before.

## v0.2.4 (2026-11-19)

No breaking changes.

### Added

- `ReadVideo` (and `ReadAll`) read the make, model and date taken of
  Canon MP4 files, from the Exif of the thumbnail in their `uuid` box,
  and of Nikon AVI files, from the `nctg` chunk of their `ncdt` list, as
  ExifTool reads them. A Canon MP4's date taken is that Exif date, the
  camera's local time, ahead of the movie header's UTC time. See
  [docs/quicktime.md](docs/quicktime.md).
- `ExifEdit.XPKeywords` writes IFD0's XPKeywords, Windows' keywords
  (joined by `;`, UTF-16 as `XPTitle`), or removes them. Reading them
  into `ReadAll`'s keywords was already in place. See
  [docs/exif.md](docs/exif.md).
- PNG: the `Creation Time` text chunk reads as `PNGText.Created`
  (ExifTool's PNG CreationTime), in RFC 1123, ISO 8601 or the Exif
  layout. `ReadAll` takes it as the date taken
  (`SourcePNGCreationTime`) where no Exif, XMP or IPTC capture or
  creation date is found (#185).

### Fixed

- `ReadAll` of a movie fills `Camera.LensModel` from `Video.LensModel`
  (the Keys entry `com.apple.quicktime.camera.lens_model`, as iPhones
  write it). Before, only the make and model were copied (#182).
- PNG text keywords match as ExifTool matches them: a word may start in
  lower case (`title` is Title). Before, only the exact case was read,
  and an XMP title edit left a lower-case `title` chunk as it was (#185).
- Setting the orientation of a TIFF or DNG whose IFD0 has an
  Orientation entry that doesn't read (its value past the end of the
  file) replaces that entry. Before, a second one was added, and the
  first, unreadable one still read as 1.

### Safer writes

A metadata write never changes the image data. In a malformed file
that could happen, and these writes now refuse it with
`ErrUnsupported`. Well-formed files are unaffected.

- **Image data guard:** every write to a format whose image data is
  found by offsets refuses an edit that would change that data. This
  covers QuickTime/MP4 metadata edits and rotations, HEIF Exif, XMP and
  orientation writes (`SetRotation` and `SetOrientation` too), and
  TIFF/RAW edits. Examples are a movie chunk declared inside its own
  `moov` box, or past the end of the file when the edit grows it, and a
  HEIF image extent of length 0 (to the end) when an item is appended.
  See [docs/api.md](docs/api.md).
- **TIFF and RAW orientation:** the edited file is read again, over the
  source with the edit laid on top (no copy of the file). The write is
  refused where its image data, or anything `ReadAll` reads other than
  the orientation, would differ from the original's. That catches IFD
  chains and IFDs that overlap IFD0, which read otherwise once IFD0 is
  copied to the end to take a new Orientation tag.
- The write fuzz targets now check `HashImageData` before and after, and
  CI fuzzes `ReadAll`, the XMP read modes and the orientation writes of
  every format. These fixes come from what that fuzzing found.

### Behaviour worth knowing

- A write that used to go through on a malformed file may now return
  `ErrUnsupported` instead.
- `ReadAll` of a PNG may now give a date taken where it gave none
  (`SourcePNGCreationTime`), and a title or description where the
  keyword's words start in lower case.
- Video rotation reads the movie box whole, once (up to 64 MB; a larger
  one is walked from the file as before).

## v0.2.3 (2026-11-17)

No breaking changes.

### Added

- `RewriteMovie`, `PlanRewriteMovie` and `IndexFirst`: a QuickTime or MP4
  movie rewritten with its index (`moov`) first, as `ffmpeg -c copy
  -movflags +faststart` does, without decoding a sample. Chunk offsets
  move with their data (an `stco` becomes a `co64` when it must);
  `RewriteOptions` leaves the metadata out and zeroes the times. See
  [docs/quicktime.md](docs/quicktime.md).

### Faster reads

The read calls and allocations of `ReadAll` and the single readers, the
same values read:

- **HEIC:** the meta box is read and parsed once for every value, about
  half the bytes read. Boxes already in memory are walked without a
  reader: `ReadAll` on an iPhone HEIC makes 227 allocations instead of
  414.
- **Movies:** the movie box is read in one call (up to 1 MB): `ReadAll`
  on a MOV makes 9 read calls instead of 61, on an MP4 10 instead of 49.
- **JPEG:** the first 16 KB are read in one call, and each marker's
  header in one more: `ReadAll` makes 3 read calls instead of 28.
- **XMP:** parsing a packet for reading drops the whitespace between
  elements: 215 allocations instead of 396 on a typical packet.

### Behaviour worth knowing

- `Plan.InPlace` is false for a movie rewrite that moves the media data,
  even when the file keeps its size.

## v0.2.2 (2026-11-17)

No breaking changes.

### Added

- A PNG's IPTC (the `Raw profile type iptc` text chunk ImageMagick and
  ExifTool write) is read by `ReadIPTC` and `ReadAll`, and written by
  `MetadataEdit.IPTC`, as ExifTool writes it. An edited PNG no longer
  keeps old IPTC next to new XMP. See [docs/png-webp.md](docs/png-webp.md).
- `ReadPNGText` and `Metadata.PNG`: a PNG's Title and Description text
  chunks (`tEXt`, `zTXt`, `iTXt`) and its `tIME` (the last modification),
  as ExifTool reads them. `ReadAll`'s title and description fall back to
  them. See [docs/png-webp.md](docs/png-webp.md).

- `ReadVideo` reads Nikon's NCTG tags in MOV files (in the user data's
  `NCDT`): make, model, and the recording's start as the date where Keys
  and user data have none, as ExifTool reads them.

- `Video.LensModel`: the Keys entry
  `com.apple.quicktime.camera.lens_model`, as iPhones write it.
- `Camera.LensModel` falls back to a Canon maker note's LensModel (tag
  0x0095) when the Exif IFD has none, as ExifTool reads it.

- `VideoEdit.XMP` edits a movie's XMP packet, so people and face regions
  can be written to MOV and MP4, as ExifTool does. It's edited in its MP4
  `uuid` box when it fits, else moved to the user data's `XMP_`, the box
  freed. `PlanMetadata`'s XMP part takes movies too. See
  [docs/quicktime.md](docs/quicktime.md).

- `IPTCEdit.DateCreated` writes 2:55 Date Created and 2:60 Time Created, to
  the date's precision, with its offset when known, or removes them. A
  date corrected in Exif and XMP can now be corrected in a JPEG's IPTC in
  the same edit. See [docs/iptc.md](docs/iptc.md).

- `PlanMetadata` and `SetMetadata` write Exif and XMP to TIFF and DNG files,
  which were refused with a misleading error. Values change where they
  fit and are appended where they don't; image data and every offset into
  it stay, so the image data hash doesn't change. Camera RAWs with a maker
  note (CR2, NEF, ARW) are refused. See [docs/raw.md](docs/raw.md).
- `XMPEdit` writes dates: `DateCreated`, `CreateDate`,
  `DateTimeOriginal` and `ModifyDate` (`photoshop:DateCreated`,
  `xmp:CreateDate`, `exif:DateTimeOriginal`, `xmp:ModifyDate`). Each is
  written to its precision, with its offset when known, or removed. A
  date corrected in Exif can now be corrected in XMP in the same edit. See
  [docs/xmp.md](docs/xmp.md).
- `XMPEdit` writes a position: `GPS` sets `exif:GPSLatitude`,
  `exif:GPSLongitude` and the altitude as ExifTool writes them;
  `RemoveGPS` removes them. A place corrected in Exif can now be
  corrected in XMP in the same edit. See [docs/xmp.md](docs/xmp.md).

### Fixed

- `VideoEdit.GPS` adds the user data's `©xyz` when the movie has none, as
  ExifTool does, so readers that don't read Keys (Android's) find the
  place. Before, only an existing `©xyz` was updated.

- A PNG's Exif in an ImageMagick raw profile text chunk (`Raw profile
  type exif`, hex) is read when there's no `eXIf`, as ExifTool reads it.
  An Exif edit moves it to an `eXIf` chunk and removes the raw profile.

- `Camera`'s exposure fields (ExposureTime, FNumber, ISO, focal lengths)
  are read from IFD0 when the Exif IFD hasn't got them, as some Samsung
  cameras write them and ExifTool reads them.

- `ReadVideo` reads the position in an MP4 item list's `©xyz`, where
  Android cameras and some iPhone MP4s keep it (ExifTool's ItemList
  GPSCoordinates). Such videos had no place. See
  [docs/quicktime.md](docs/quicktime.md).

- A movie header date written from 1970 instead of 1904 (some MP4s
  forwarded by messengers, some phones) is read from 1970, as ExifTool
  reads it, instead of 66 years early (1946–1951 for 2012–2017). See
  [docs/quicktime.md](docs/quicktime.md).

- An XMP title or description edit of a PNG also sets the PNG's own
  `Title` and `Description` text chunks (`tEXt`, `zTXt`, `iTXt`) where it
  has them, or removes them. ExifTool's `-Title` writes these, and viewers
  read them; before, they kept the old text. See
  [docs/png-webp.md](docs/png-webp.md).

- `VideoEdit` writes the title and description everywhere ExifTool and
  `ReadVideo` read them. Before, an item list's `©des` and the user data's
  3GPP `titl` and `dscp` kept their old values, and a removal left them.
  An item list the movie has gets `©nam` and `©des` when it lacks them,
  as ExifTool writes them, so players that read only the item list show
  the new values. See [docs/quicktime.md](docs/quicktime.md).

- `SetOrientation`, `SetRotation` and their plans set the orientation of
  a TIFF or DNG whose IFD0 has no Orientation tag, which was refused (ErrUnsupported).
  Most scanners' and converters' TIFFs have none. A copy of IFD0 with the
  tag goes to the end of the file and the header points to it, so no
  other byte moves and every offset stays valid. ExifTool validates the
  result as it did the source. See [docs/raw.md](docs/raw.md).

- `ReadVideo` reads a movie's description from an item list's `©des`
  and from the 3GPP `dscp` box in user data (and the title from `titl`),
  where ExifTool writes ItemList and UserData descriptions. Before, only
  `desc` and QuickTime `©des` were read. The item list comes before the
  user data, as in ExifTool. See [docs/quicktime.md](docs/quicktime.md).

## v0.2.1 (2026-11-16)

No breaking changes.

### Added

- `XMP.ModifyDate`: `xmp:ModifyDate`, read like `xmp:CreateDate` and
  merged by `MergeXMP`. It's for an importer that falls back to the
  modification date last, as ExifTool's date order does. `TakenFrom`
  doesn't use it.
- `ReadVideo`, `ReadAll` and the other readers read a movie cut short (an
  `mdat` past the end) or with junk after its last box, as ExifTool does,
  as long as its `moov` is whole. Writes still refuse such a file. See
  [docs/quicktime.md](docs/quicktime.md).
- AVI and MPEG program streams (`.mpg`, `.vob`), read only. `ReadVideo`
  reads an AVI's recording date (IDIT, else a whole ICRD date), duration
  and size (avih), title, comment and keywords (INFO). For an MPEG program
  stream it reads the size (the sequence header) and the duration (the
  video's first to last PTS, plus a frame). `ReadAll`, `ReadImageSize` and
  `ReadOrientation` take them too; writes are refused. See
  [docs/quicktime.md](docs/quicktime.md).
- `ParseXMP` reads a packet malformed only by characters XML doesn't
  allow, as ExifTool does: a control character, bytes that aren't UTF-8, a
  bare `&`. It returns the fields with the new `ErrXMPRepaired`, which
  `ReadAll` reports in `Errors.XMP`. Writes still refuse such a packet. See
  [docs/xmp.md](docs/xmp.md).

### Fixed

- A HEIF file with several XMP items is read instead of refused ("two XMP
  items"). The image's XMP is the item that describes the primary image,
  else the lowest id among the items that describe no other image, so not
  a gain map's. Writes change only that item and keep the others byte for
  byte. See [docs/heif.md](docs/heif.md).

## v0.2.0 (2026-11-15)

### Breaking changes

- `XMPDate` is now `Date`, since IPTC dates use it too. It was added
  after v0.1.0, so only code built on a commit after that tag is
  affected.

### Added

- `ReadAll`: everything an importer needs in one call, one parse per
  container for JPEG, HEIF, PNG and GIF, with each part's error kept
  apart (`Metadata.Errors`). It equals the separate calls on every corpus
  file and is 2.5 to 5 times faster than them. See [docs/api.md](docs/api.md).
- `ReadOrientation` reads GIF and BMP as 1 (they keep no orientation), as
  `ReadImageSize` reads their size.
- Matroska and WebM, read only: `ReadVideo` reads the duration, the
  recording date (`DateUTC`), the title (Info's, else the file's `TITLE`
  tag), the first video track's size and its rotation (a projection's
  roll). It reads only the SeekHead, Info, Tracks and Tags, never the
  Clusters. `ReadImageSize` and `ReadOrientation` take them too. See
  [docs/matroska.md](docs/matroska.md).
- Windows' XP tags: `Exif.XPComment`, `XPAuthor`, `XPKeywords` and
  `XPSubject` (UTF-16LE in IFD0), read as `XPTitle` is. Read only.
- `Exif.DateTime` (IFD0's DateTime, ExifTool's ModifyDate) with
  SubSecTime and OffsetTime. It is `ReadTaken`'s last source
  (`SourceExifDateTime`), after IPTC, for files stripped of the others.
- `Video.MovieCreated`: the movie header's creation time on its own
  (ExifTool's QuickTime:CreateDate), next to `Created`, which prefers
  Keys and `©day`.
- GIF and BMP, read only: `ReadImageSize` gives a GIF's logical screen
  size and a BMP's (a top-down image's too); `ReadXMP` reads a GIF's XMP
  application extension; the new `ReadComment` returns a GIF's comment
  extensions. See [docs/gif-bmp.md](docs/gif-bmp.md).
- Video reads: the place from 3GPP `loci`, and the date and place from
  the movie's XMP (an MP4's `uuid` box, a QuickTime movie's `XMP_`) when
  Keys and the user data have none. `Video.Shown()` gives the size as
  shown. `ReadXMP` takes movies. A video corpus (`testdata/video`) is
  checked against ExifTool. See [docs/quicktime.md](docs/quicktime.md).
- Video title, description, keywords and rating. `ReadVideo` reads them
  from Keys, the user data, or an MP4 item list. `VideoEdit` sets or
  removes them: in Keys (`com.apple.quicktime.title`, `.description`,
  `.keywords`, `.rating.user`), and in the user data's `©nam` and `©des`
  and an MP4 item list's `©nam`, `desc` and `keyw` where the movie has
  them. See [docs/quicktime.md](docs/quicktime.md).
- MPEG-2 transport streams (TS, and AVCHD's MTS and M2TS), read only.
  `ReadVideo` reads the recording date with its offset, the GPS position,
  make and model from the H.264 stream's MDPM, the size from its SPS, and
  the duration from the clock references. `ReadImageSize` and
  `ReadOrientation` take them too. See [docs/m2ts.md](docs/m2ts.md).
- Face regions at full fidelity. `Region` gains `Unit` (pixel areas were
  left out before), `D` (circles), `Rotation`, `Description`,
  `FocusUsage` and `BarCodeValue`. Fields it doesn't model
  (`mwg-rs:Extensions`, `SeeAlso`, others) are kept and written back
  with their region. See [docs/xmp.md](docs/xmp.md).
- `HashImageData`: a file's image data without its metadata, written to a
  hash, equal to ExifTool's ImageDataHash. A write that changes only
  metadata leaves it as it was. See [docs/api.md](docs/api.md).
- `ReadImageSize` and `ImageSize.Shown`: an image's width and height as
  stored (from the frame header, IHDR, VP8X/VP8/VP8L, ispe, the JPEG XL
  SizeHeader, a RAW's full-size image or a movie's video track) and as
  shown after its orientation. See [docs/api.md](docs/api.md).
- `Exif.Camera`: make, model, lens make and model, ISO, f-number, exposure
  time and focal length (also in 35 mm terms), read only, from every format
  `ReadExif` takes. See [docs/exif.md](docs/exif.md).
- `MergeXMP`: a file's XMP combined with its sidecar's (`IMG_1.xmp` next
  to a RAW), in the Metadata Working Group's order: each value the
  sidecar has wins. `XMP.Orientation` reads `tiff:Orientation`. See
  [docs/xmp.md](docs/xmp.md).
- `ReadTaken` and `TakenFrom`: the date a photo was taken, from the first
  of Exif DateTimeOriginal, Exif DateTimeDigitized, XMP
  exif:DateTimeOriginal, photoshop:DateCreated, xmp:CreateDate and IPTC
  Date/Time Created, with the source it came from. See
  [docs/exif.md](docs/exif.md).
- `Exif.DateTimeDigitized` and `Exif.DigitizedOffsetKnown` (ExifTool's
  CreateDate, with its sub-seconds and offset), `XMP.DateTimeOriginal`
  (exif:DateTimeOriginal) and `IPTC.DateCreated` (2:55 and 2:60).
- `Exif.ContentIdentifier`: the Apple maker note's ContentIdentifier, the
  still half of a Live Photo's pairing (`Video.ContentIdentifier` is the
  movie's), from HEIC and JPEG. See [docs/exif.md](docs/exif.md).
- `XMP.GPS`: the position in `exif:GPSLatitude`, `exif:GPSLongitude` and
  `exif:GPSAltitude`/`GPSAltitudeRef`, in the `DDD,MM,SSk` and `DDD,MM.mmk`
  forms and as decimal degrees.
- `XMP.DateCreated` (`photoshop:DateCreated`) and `XMP.CreateDate`
  (`xmp:CreateDate`), as the new `Date`: the time, whether a time zone
  was written, and how precise the date is (year through fractional
  seconds). See [docs/xmp.md](docs/xmp.md).

### Fixed and clarified

- A JPEG write is refused (`ErrUnsupported`) when the file's MPF index
  puts an image among the marker segments the write changes, rather than
  leave the index pointing at other bytes. Real Motion Photos and Ultra
  HDR files keep their images after the primary and are written as
  before. v0.1.0 moved such an image's offset off its bytes.
- HEIC orientation: when the Exif Orientation tag disagrees with `irot`
  and `imir`, the properties win, as Apple's ImageIO shows the image
  (checked by a test). `Exif.Orientation` gives the tag as written.
  ExifTool's `Orientation` is that tag; it reports `irot` as
  `QuickTime:Rotation`. See [docs/heif.md](docs/heif.md).
- Benchmarks against ExifTool, re-measured for this release: `ReadAll`
  is 24× faster than ExifTool reading the same tags (69× for HEIC), and
  writes 5× faster. See [docs/benchmarks.md](docs/benchmarks.md).
- CI now runs every test that compares this package with ExifTool,
  against a pinned ExifTool, and keeps a failing fuzz input as an
  artifact.

## v0.1.0 (2026-11-14)

The first tagged release. The API was reviewed before it (#54), and the
changes below break code written against earlier commits.

### Breaking changes

**One naming scheme.** `Plan…` computes an edit of a file, `Set…`
streams the same edit, `Edit…` changes metadata held in memory. Removed
or renamed to fit:

| Before | Now |
|---|---|
| `PlanExifEdit(src, size, edit)` | `PlanMetadata(src, size, MetadataEdit{Exif: &edit})` |
| `EditHEIFExif(src, size, dst, edit)` | `SetMetadata(src, size, dst, MetadataEdit{Exif: &edit})` |
| `PlanXMPEdit(src, size, edit)` | `PlanMetadata(src, size, MetadataEdit{XMP: &edit})` |
| `EditFileXMP(src, size, dst, edit)` | `SetMetadata(src, size, dst, MetadataEdit{XMP: &edit})` |
| `PlanVideoEdit` | `PlanVideoMetadata` |
| `EditVideo` | `SetVideoMetadata` |
| `PlanRAWOrientation`, `SetRAWOrientation` | `PlanOrientation`, `SetOrientation` |
| `PlanVideoOrientation`, `SetVideoOrientation` | `PlanOrientation`, `SetOrientation` |
| `PlanVideoRotation`, `SetVideoRotation` | `PlanRotation`, `SetRotation` |

**Rotation now applies to every supported format.** `ReadOrientation`,
`PlanOrientation`, `SetOrientation`, `PlanRotation` and `SetRotation` tell
the format from the file and take HEIF, JPEG, PNG, WebP, camera RAW
(TIFF-based and CR3), QuickTime and MP4. They used to take HEIF and JPEG
only, and returned `ErrNotHEIF` for anything else. Code that used that
error to mean "not mine, use another tool" must now decide by format
itself before calling. `ReadOrientation` also reads a movie's orientation
(its first video track's matrix) and a JPEG XL codestream's. JPEG XL and
RAF orientations aren't written: `ErrUnsupported`.

**Errors.**

- Added `ErrUnknownFormat`: a file of no format the function takes.
- Removed `ErrNotHEIF`, `ErrNotJPEG`, `ErrNotPNG`, `ErrNotWebP`,
  `ErrNotRAW`, `ErrNotQuickTime` (and, unreleased, `ErrNotJXL`). Each case
  is now an error that is `ErrUnknownFormat` (`errors.Is`), its text
  naming the format. A file of no supported format used to give an error
  that was both `ErrNotJPEG` and `ErrNotHEIF`.
- `ErrUnsupported` is no longer HEIF-specific: "mediameta: unsupported
  file structure", for any format.
- Every error's text starts "mediameta: ". `ErrMalformed`'s is
  "mediameta: malformed file".

### Formats in this release

- HEIF, HEIC, AVIF: orientation (`irot`, `imir`, with thumbnails and gain
  maps), Exif and XMP items, read and written.
- JPEG: orientation, Exif, XMP (with extended XMP) and IPTC-IIM, read and
  written; Motion Photo videos and MPF images (Ultra HDR gain maps)
  located and kept on every write.
- PNG and WebP: orientation, Exif and XMP, read and written.
- JPEG XL: Exif and XMP (plain and Brotli-compressed boxes), read and
  written; the codestream's orientation read.
- Camera RAW (DNG, CR2, CR3, NEF, ARW, ORF, RW2; RAF read only): Exif,
  XMP and orientation read, the orientation written in place; embedded
  JPEG previews located.
- XMP fields, in every format with XMP: title, description, keywords,
  hierarchical keywords (`lr:hierarchicalSubject`, as written: levels
  separated by `|`), rating, people shown and MWG face regions.
- QuickTime and MP4: date, place, orientation, size, make, model and the
  Live Photo content identifier read; orientation, date and place
  written.

### Behaviour worth knowing

- A JPEG's IPTC-IIM is read from its first IPTC resource, and a write
  keeps only that one. Apple ImageIO's XMP-only JPEGs carry an empty
  first resource and a second one mirroring the XMP: after an IPTC write
  the mirror is gone, the XMP keeps the values (see `docs/iptc.md`).

### Dependencies

Go 1.22, and `github.com/andybalholm/brotli` (pure Go, MIT) for reading
Brotli-compressed JPEG XL boxes, used in `jxl_brob.go` only.

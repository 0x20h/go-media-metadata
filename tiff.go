package mediameta

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Exif is what this package reads from an image's Exif metadata (CIPA
// DC-008): the fields a photo library sorts, places and shows images by.
// A field the file doesn't have, or has in a form this package doesn't
// accept, is left at its zero value.
type Exif struct {
	// Orientation is IFD0's Orientation tag, 0 without a valid one (1 to
	// 8). For a JPEG it's how the image is shown; a HEIF image is shown by
	// its irot and imir properties instead (see ReadOrientation).
	Orientation Orientation

	// DateTimeOriginal is when the photo was taken: the DateTimeOriginal
	// tag, with SubSecTimeOriginal's fraction of a second. It's the zero
	// time without one.
	//
	// With an OffsetTimeOriginal tag ("+HH:MM", "-HH:MM" or "Z"), or
	// without one an offset written after the time itself, OffsetKnown is
	// true and the time is in a fixed zone of that offset. Without either
	// the camera's clock time is all the file says: it's returned as that
	// clock time in time.UTC, with OffsetKnown false, and is not a UTC
	// time. Layouts writers use besides the standard's are read too (see
	// parseExifDate); a blank or impossible date is no date.
	DateTimeOriginal time.Time
	OffsetKnown      bool

	// DateTimeDigitized is when the image was stored digitally, the tag
	// ExifTool calls CreateDate: DateTimeDigitized with
	// SubSecTimeDigitized and OffsetTimeDigitized, read as
	// DateTimeOriginal is. For a camera's photo it is, as a rule, the same
	// time; for a scan, when it was scanned. See ReadTaken for the date a
	// photo was taken whichever tags it has.
	DateTimeDigitized    time.Time
	DigitizedOffsetKnown bool

	// DateTime is IFD0's DateTime, when the file was last changed
	// (ExifTool's ModifyDate), with SubSecTime and OffsetTime, read as
	// DateTimeOriginal is. A file stripped of its capture dates (as
	// messengers send photos) may keep only this one; ReadTaken takes it
	// last.
	DateTime            time.Time
	DateTimeOffsetKnown bool

	// GPS is where the photo was taken, nil without a valid position.
	GPS *GPS
	// GPSTime is when the receiver took its position: GPSDateStamp and
	// GPSTimeStamp, in UTC, the zero time without both. It can be there
	// without a position. A device without a fresh position may write its
	// last one with that one's time, so GPSTime can be earlier than the
	// photo, by hours or more.
	GPSTime time.Time

	// Camera is the camera, lens and exposure, read only.
	Camera Camera

	// ImageDescription is IFD0's ImageDescription tag, as its bytes are
	// (writers put UTF-8 there, ExifTool among them), up to its NUL.
	ImageDescription string
	// XPTitle is IFD0's XPTitle tag (Windows' title, UTF-16 little-endian
	// in BYTE data), up to its NUL.
	XPTitle string
	// XPComment, XPAuthor, XPKeywords and XPSubject are IFD0's other
	// Windows tags, read as XPTitle is: a caption, the author, keywords
	// separated by ";" as written, and a subject. Read only.
	XPComment, XPAuthor, XPKeywords, XPSubject string

	// ContentIdentifier is the Apple maker note's ContentIdentifier (tag
	// 0x0011), "" without one: the UUID an iPhone gives both halves of a
	// Live Photo, the still and the movie (Video.ContentIdentifier), so
	// the two can be paired.
	ContentIdentifier string
}

// GPS is a position from the Exif GPS IFD.
type GPS struct {
	// Latitude and Longitude are in decimal degrees: north and east are
	// positive.
	Latitude, Longitude float64
	// Altitude is in metres above sea level (negative below), when
	// HasAltitude.
	Altitude    float64
	HasAltitude bool
}

// Exif and TIFF tags read here.
const (
	tagImageDescription = 0x010E
	tagXPTitle          = 0x9C9B
	tagXPComment        = 0x9C9C
	tagXPAuthor         = 0x9C9D
	tagXPKeywords       = 0x9C9E
	tagXPSubject        = 0x9C9F

	tagExifIFD            = 0x8769
	tagGPSIFD             = 0x8825
	tagDateTimeOriginal   = 0x9003
	tagDateTime           = 0x0132 // IFD0's, ExifTool's ModifyDate
	tagSubSecTime         = 0x9290
	tagOffsetTime         = 0x9010
	tagOffsetTimeOriginal = 0x9011
	tagSubSecTimeOriginal = 0x9291

	tagDateTimeDigitized   = 0x9004
	tagOffsetTimeDigitized = 0x9012
	tagSubSecTimeDigitized = 0x9292

	tagGPSLatitudeRef  = 1
	tagGPSLatitude     = 2
	tagGPSLongitudeRef = 3
	tagGPSLongitude    = 4
	tagGPSAltitudeRef  = 5
	tagGPSAltitude     = 6
	tagGPSTimeStamp    = 7
	tagGPSDateStamp    = 0x1D
)

// TIFF field types read here, and the size of one value of each.
const (
	typeByte      = 1
	typeASCII     = 2
	typeShort     = 3
	typeLong      = 4
	typeRational  = 5
	typeUndef     = 7
	typeSRational = 10
	// typeIFD is a LONG that points to an IFD (TIFF Technical Note 1),
	// which some writers use for the Exif and GPS IFD pointers.
	typeIFD = 13
)

func typeSize(t uint16) int {
	switch t {
	case typeByte, typeASCII, typeUndef:
		return 1
	case typeShort:
		return 2
	case typeLong, typeIFD:
		return 4
	case typeRational, typeSRational:
		return 8
	}
	return 0
}

// maxIFDEntries caps the entries read from one IFD; real ones have a few
// dozen.
const maxIFDEntries = 1000

// tiffReader reads IFDs from TIFF data (the TIFF header first): every
// offset is checked against the data, so hostile data reads as fields
// that aren't there, never out of bounds.
type tiffReader struct {
	data  []byte
	order binary.ByteOrder
	// headerless: data without a TIFF header, whose IFD may start at 0
	// (Exif blocks some camera videos carry).
	headerless bool
	// src, when set, is the whole TIFF data, read where data doesn't hold
	// it (a RAW file, whose IFDs are read from the file as needed): the
	// values a maker note points to.
	src     io.ReaderAt
	srcSize int64
}

// newTIFF reads the TIFF header; ok is false for data that doesn't start
// with one.
func newTIFF(data []byte) (tiffReader, uint32, bool) {
	if len(data) < 8 {
		return tiffReader{}, 0, false
	}
	var order binary.ByteOrder
	switch string(data[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return tiffReader{}, 0, false
	}
	return tiffReader{data: data, order: order}, order.Uint32(data[4:]), true
}

// field is one IFD entry whose value lies within the data.
type field struct {
	typ   uint16
	count int
	value []byte
}

// ifd reads the IFD at off into a map by tag; nil for an offset outside
// the data. Entries whose value doesn't fit are left out; the first of a
// repeated tag wins.
func (t tiffReader) ifd(off uint32) map[uint16]field {
	if off < 8 && !t.headerless || uint64(off)+2 > uint64(len(t.data)) {
		return nil
	}
	n := int(t.order.Uint16(t.data[off:]))
	n = min(n, maxIFDEntries, (len(t.data)-int(off)-2)/12)
	out := make(map[uint16]field, n)
	for i := range n {
		e := t.data[int(off)+2+12*i:]
		tag, typ, count := t.order.Uint16(e), t.order.Uint16(e[2:]), t.order.Uint32(e[4:])
		if _, dup := out[tag]; dup {
			continue
		}
		size := uint64(typeSize(typ)) * uint64(count)
		if size == 0 {
			continue
		}
		var v []byte
		if size <= 4 {
			v = e[8 : 8+size]
		} else {
			at := uint64(t.order.Uint32(e[8:]))
			if at+size > uint64(len(t.data)) {
				continue
			}
			v = t.data[at : at+size]
		}
		out[tag] = field{typ: typ, count: int(count), value: v}
	}
	return out
}

// uint is an unsigned integer field's first value, whichever of BYTE,
// SHORT, LONG or IFD the writer chose: ExifTool reads them all alike, and
// writers differ (an Orientation as LONG, an IFD pointer as IFD).
func (t tiffReader) uint(f field) (uint32, bool) {
	switch f.typ {
	case typeByte:
		return uint32(f.value[0]), true
	case typeShort:
		return uint32(t.order.Uint16(f.value)), true
	case typeLong, typeIFD:
		return t.order.Uint32(f.value), true
	}
	return 0, false
}

// ascii is an ASCII field's text, up to its first NUL, trimmed of spaces.
func ascii(f field) (string, bool) {
	if f.typ != typeASCII && f.typ != typeUndef {
		return "", false
	}
	s := string(f.value)
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s), true
}

// nulTerminated is b up to its first NUL.
func nulTerminated(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// utf16LE decodes UTF-16 little-endian text up to a 0x0000 unit; an odd
// last byte is dropped.
func utf16LE(b []byte) string {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u := binary.LittleEndian.Uint16(b[i:])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units))
}

// rationals are the first max values of a RATIONAL or SRATIONAL field;
// ok is false for a zero denominator among them.
func (t tiffReader) rationals(f field, max int) ([]float64, bool) {
	if f.typ != typeRational && f.typ != typeSRational {
		return nil, false
	}
	out := make([]float64, min(f.count, max))
	for i := range out {
		num, den := t.order.Uint32(f.value[8*i:]), t.order.Uint32(f.value[8*i+4:])
		if den == 0 {
			return nil, false
		}
		if f.typ == typeSRational {
			out[i] = float64(int32(num)) / float64(int32(den))
		} else {
			out[i] = float64(num) / float64(den)
		}
	}
	return out, true
}

// parseExif reads the fields of Exif from TIFF data. Data that isn't
// TIFF gives an empty Exif.
func parseExif(data []byte) Exif {
	var x Exif
	t, first, ok := newTIFF(data)
	if !ok {
		return x
	}
	return t.exif(t.ifd, first)
}

// exif reads the fields of Exif from IFD0 at first and the IFDs it points
// to, each read by ifd: from data in memory, or from a file as needed.
func (t tiffReader) exif(ifd func(uint32) map[uint16]field, first uint32) Exif {
	var x Exif
	ifd0 := ifd(first)
	if f, ok := ifd0[tagOrientation]; ok {
		if v, ok := t.uint(f); ok && v <= 8 && Orientation(v).Valid() {
			x.Orientation = Orientation(v)
		}
	}
	if f, ok := ifd0[tagImageDescription]; ok && f.typ == typeASCII {
		x.ImageDescription = nulTerminated(f.value)
	}
	readXPTags(ifd0, &x)
	var exif map[uint16]field
	if f, ok := ifd0[tagExifIFD]; ok {
		if off, ok := t.uint(f); ok && off != first {
			exif = ifd(off)
			x.DateTimeOriginal, x.OffsetKnown = t.exifDate(exif, tagDateTimeOriginal, tagSubSecTimeOriginal, tagOffsetTimeOriginal)
			x.DateTimeDigitized, x.DigitizedOffsetKnown = t.exifDate(exif, tagDateTimeDigitized, tagSubSecTimeDigitized, tagOffsetTimeDigitized)
			if f, ok := exif[tagMakerNote]; ok && f.typ == typeUndef {
				x.ContentIdentifier = appleContentIdentifier(f.value)
			}
		}
	}
	x.DateTime, x.DateTimeOffsetKnown = t.exifDateIn(ifd0, exif, tagDateTime, tagSubSecTime, tagOffsetTime)
	x.Camera = t.camera(ifd0, exif)
	if f, ok := ifd0[tagGPSIFD]; ok {
		if off, ok := t.uint(f); ok && off != first {
			g := ifd(off)
			x.GPS, x.GPSTime = t.gps(g), t.gpsTime(g)
		}
	}
	return x
}

// exifDateLayout is the layout of Exif date and time tags.
const exifDateLayout = "2006:01:02 15:04:05"

// exifDate reads a date tag of the Exif IFD with its sub-second and
// offset tags: DateTimeOriginal, SubSecTimeOriginal and
// OffsetTimeOriginal, or DateTimeDigitized and its two.
func (t tiffReader) exifDate(exif map[uint16]field, dateTag, subTag, offTag uint16) (time.Time, bool) {
	return t.exifDateIn(exif, exif, dateTag, subTag, offTag)
}

// exifDateIn reads a date tag from one IFD, its sub-second and offset tags
// from another: IFD0's DateTime has them (SubSecTime, OffsetTime) in the
// Exif IFD.
func (t tiffReader) exifDateIn(dates, exif map[uint16]field, dateTag, subTag, offTag uint16) (time.Time, bool) {
	s, ok := ascii(dates[dateTag])
	if !ok {
		return time.Time{}, false
	}
	at, inline, ok := parseExifDate(s)
	if !ok {
		return time.Time{}, false
	}
	if sub, ok := ascii(exif[subTag]); ok && sub != "" && len(sub) <= 9 {
		if n, err := strconv.ParseUint(sub, 10, 32); err == nil {
			at = at.Add(time.Duration(n) * time.Duration(math.Pow10(9-len(sub))))
		}
	}
	// OffsetTimeOriginal, else an offset some writers put after the time.
	off, ok := ascii(exif[offTag])
	if !ok || off == "" {
		off = inline
	}
	secs, ok := parseOffset(off)
	if !ok {
		return at, false
	}
	return time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), at.Second(), at.Nanosecond(),
		time.FixedZone(off, secs)), true
}

// parseExifDate reads an Exif date and time, "YYYY:MM:DD HH:MM:SS", as a
// clock time in UTC. Writers stray from that layout, and these are taken
// too: "-" between the date's parts, "T" before the time, a time without
// seconds. inline is what follows the time, where some put an offset. A
// blank date ("    :  :     :  :  ", the standard's "unknown") or an
// impossible one (24:00, 30 February) gives ok false.
func parseExifDate(s string) (at time.Time, inline string, ok bool) {
	num := func(s string) (int, bool) {
		n := 0
		for _, c := range []byte(s) {
			if c < '0' || c > '9' {
				return 0, false
			}
			n = n*10 + int(c-'0')
		}
		return n, s != ""
	}
	if len(s) < len("YYYY:MM:DD HH:MM") {
		return time.Time{}, "", false
	}
	sep := s[4]
	if (sep != ':' && sep != '-') || s[7] != sep || (s[10] != ' ' && s[10] != 'T') || s[13] != ':' {
		return time.Time{}, "", false
	}
	y, ok1 := num(s[0:4])
	mo, ok2 := num(s[5:7])
	d, ok3 := num(s[8:10])
	h, ok4 := num(s[11:13])
	mi, ok5 := num(s[14:16])
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return time.Time{}, "", false
	}
	sec, rest := 0, s[16:]
	if len(rest) >= 3 && rest[0] == ':' {
		n, ok := num(rest[1:3])
		if !ok {
			return time.Time{}, "", false
		}
		sec, rest = n, rest[3:]
	}
	at = time.Date(y, time.Month(mo), d, h, mi, sec, 0, time.UTC)
	// time.Date carries 24:00 or 30 February into another day: those
	// aren't times the camera meant.
	if y == 0 || at.Year() != y || int(at.Month()) != mo || at.Day() != d ||
		at.Hour() != h || at.Minute() != mi || at.Second() != sec {
		return time.Time{}, "", false
	}
	return at, strings.TrimSpace(rest), true
}

// parseOffset reads an Exif time offset, "+HH:MM" or "-HH:MM", as seconds
// east of UTC; "Z" is UTC.
func parseOffset(s string) (int, bool) {
	if s == "Z" {
		return 0, true
	}
	if len(s) != 6 || (s[0] != '+' && s[0] != '-') || s[3] != ':' {
		return 0, false
	}
	h, err1 := strconv.Atoi(s[1:3])
	m, err2 := strconv.Atoi(s[4:6])
	if err1 != nil || err2 != nil || h > 14 || m > 59 || s[1] == '+' || s[1] == '-' || s[4] == '+' || s[4] == '-' {
		return 0, false
	}
	secs := h*3600 + m*60
	if s[0] == '-' {
		secs = -secs
	}
	return secs, true
}

// gps reads a position from the GPS IFD: latitude and longitude as
// degrees, minutes and seconds (or fewer: degrees alone, or degrees and
// minutes, as some writers give them) with their references, and the
// altitude with its reference.
//
// As ExifTool reads them, a coordinate needs its reference, and one that
// starts with S (latitude) or W (longitude), in either case, makes it
// negative; any other leaves it positive. Unlike ExifTool, a latitude past
// 90° or a longitude past 180° is no position.
func (t tiffReader) gps(g map[uint16]field) *GPS {
	coord := func(refTag, valTag uint16, neg byte, limit float64) (float64, bool) {
		ref, ok := ascii(g[refTag])
		if !ok {
			return 0, false
		}
		v, ok := t.rationals(g[valTag], 3)
		if !ok || len(v) == 0 {
			return 0, false
		}
		d := v[0]
		if len(v) > 1 {
			d += v[1] / 60
		}
		if len(v) > 2 {
			d += v[2] / 3600
		}
		if math.IsNaN(d) || math.Abs(d) > limit {
			return 0, false
		}
		if ref != "" && (ref[0] == neg || ref[0] == neg+'a'-'A') {
			d = -d
		}
		return d, true
	}
	lat, ok := coord(tagGPSLatitudeRef, tagGPSLatitude, 'S', 90)
	if !ok {
		return nil
	}
	lon, ok := coord(tagGPSLongitudeRef, tagGPSLongitude, 'W', 180)
	if !ok {
		return nil
	}
	p := &GPS{Latitude: lat, Longitude: lon}
	// GPSAltitudeRef: 0 above, 1 below the ellipsoid; Exif 3.0 adds 2
	// above and 3 below sea level. Without one it's 0, the standard's
	// default. (ExifTool leaves the altitude out without a reference, and
	// reads 2 as below.)
	if v, ok := t.rationals(g[tagGPSAltitude], 1); ok && len(v) == 1 && !math.IsNaN(v[0]) && !math.IsInf(v[0], 0) {
		p.Altitude, p.HasAltitude = math.Abs(v[0]), true
		if ref, ok := t.uint(g[tagGPSAltitudeRef]); ok && (ref == 1 || ref == 3) {
			p.Altitude = -p.Altitude
		}
	}
	return p
}

// gpsTime reads GPSDateStamp ("YYYY:MM:DD", with "-" from some writers)
// and GPSTimeStamp (hours, minutes and seconds as rationals), in UTC. An
// impossible date or time (24:00, zeros for the date) is none.
func (t tiffReader) gpsTime(g map[uint16]field) time.Time {
	day, ok := ascii(g[tagGPSDateStamp])
	if !ok || len(day) != len("YYYY:MM:DD") {
		return time.Time{}
	}
	at, _, ok := parseExifDate(day + " 00:00:00")
	if !ok {
		return time.Time{}
	}
	v, ok := t.rationals(g[tagGPSTimeStamp], 3)
	if !ok || len(v) != 3 {
		return time.Time{}
	}
	h, m, s := v[0], v[1], v[2]
	// The comparisons are false for NaN.
	if !(h >= 0 && h < 24 && m >= 0 && m < 60 && s >= 0 && s < 60) || h != math.Trunc(h) || m != math.Trunc(m) {
		return time.Time{}
	}
	// To the microsecond: past that is the float's rounding, not the file's.
	return at.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute +
		time.Duration(math.Round(s*1e6))*time.Microsecond)
}

// readXPTags reads IFD0's Windows tags: UTF-16 little-endian text in BYTE
// (or UNDEFINED) arrays.
func readXPTags(ifd0 map[uint16]field, x *Exif) {
	for _, t := range [...]struct {
		tag uint16
		dst *string
	}{
		{tagXPTitle, &x.XPTitle}, {tagXPComment, &x.XPComment}, {tagXPAuthor, &x.XPAuthor},
		{tagXPKeywords, &x.XPKeywords}, {tagXPSubject, &x.XPSubject},
	} {
		if f, ok := ifd0[t.tag]; ok && (f.typ == typeByte || f.typ == typeUndef) {
			*t.dst = utf16LE(f.value)
		}
	}
}

// appleMakerNote is how an Apple maker note starts: "Apple iOS", a NUL, a
// version (1), and the byte order of the IFD that follows it at offset 14.
// Its offsets count from the start of the maker note.
const appleMakerNote = "Apple iOS\x00"

// tagAppleContentIdentifier is the Apple maker note's ContentIdentifier.
const tagAppleContentIdentifier = 0x0011

// appleContentIdentifier is the ContentIdentifier of an Apple maker note,
// "" for another maker's note or one that's damaged: the IFD is read with
// every offset checked against the note, and only that one IFD, so a
// truncated or looping note reads as no identifier.
func appleContentIdentifier(note []byte) string {
	if len(note) < 16 || string(note[:len(appleMakerNote)]) != appleMakerNote {
		return ""
	}
	var t tiffReader
	switch string(note[12:14]) {
	case "MM":
		t = tiffReader{data: note, order: binary.BigEndian}
	case "II":
		t = tiffReader{data: note, order: binary.LittleEndian}
	default:
		return ""
	}
	id, _ := ascii(t.ifd(14)[tagAppleContentIdentifier])
	return id
}

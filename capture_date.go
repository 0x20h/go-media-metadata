package mediameta

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/0x20h/go-media-metadata/internal/bmff"
)

// A file's capture date can be in several fields at once: Exif's
// DateTimeOriginal, XMP's photoshop:DateCreated, xmp:CreateDate and
// exif:DateTimeOriginal, IPTC-IIM's Date and Time Created, a movie's
// creation dates. SetCaptureDate writes one date into all of those the
// file has, so none disagrees afterwards, and adds a field only where the
// file has none: the format's standard one.

// Capture date fields, as CaptureDates and CaptureDateChange name them.
const (
	FieldExifDateTimeOriginal  = "Exif DateTimeOriginal"
	FieldExifDateTimeDigitized = "Exif DateTimeDigitized"
	FieldXMPDateCreated        = "XMP photoshop:DateCreated"
	FieldXMPCreateDate         = "XMP xmp:CreateDate"
	FieldXMPDateTimeOriginal   = "XMP exif:DateTimeOriginal"
	FieldIPTCDateCreated       = "IPTC Date Created"
	// A movie's: the Keys entry com.apple.quicktime.creationdate, the
	// user data's ©day, and the movie header's creation time (UTC).
	FieldQuickTimeKeysCreationDate = "QuickTime Keys creationdate"
	FieldQuickTimeUserDataDay      = "QuickTime user data ©day"
	FieldQuickTimeMovieHeader      = "QuickTime mvhd creation time"
)

// CaptureDate is a capture date field a file has, and its value.
type CaptureDate struct {
	Field string
	Date  Date
}

// CaptureDateChange is a field SetCaptureDate changes: Before is the zero
// Date where it adds the field.
type CaptureDateChange struct {
	Field         string
	Before, After Date
}

// CaptureDates lists every capture date field the file in r (size bytes)
// has, with its value, in the order above: a caller sees where they
// disagree before writing. Exif's DateTimeDigitized (ExifTool's
// CreateDate) is listed too, though it isn't a capture date: when a scan
// was made, say.
func CaptureDates(r io.ReaderAt, size int64) ([]CaptureDate, error) {
	if detectFormat(r, size) == formatMovie {
		return movieCaptureDates(r, size)
	}
	m, err := ReadAll(r, size)
	if err != nil {
		return nil, err
	}
	return imageCaptureDates(m), nil
}

func imageCaptureDates(m Metadata) []CaptureDate {
	var out []CaptureDate
	add := func(field string, d *Date) {
		if d != nil && !d.Time.IsZero() {
			out = append(out, CaptureDate{Field: field, Date: *d})
		}
	}
	exifDate := func(t time.Time, known bool) *Date {
		if t.IsZero() {
			return nil
		}
		return &Date{Time: t, OffsetKnown: known, Precision: PrecisionSecond}
	}
	add(FieldExifDateTimeOriginal, exifDate(m.Exif.DateTimeOriginal, m.Exif.OffsetKnown))
	add(FieldExifDateTimeDigitized, exifDate(m.Exif.DateTimeDigitized, m.Exif.DigitizedOffsetKnown))
	add(FieldXMPDateCreated, m.XMP.DateCreated)
	add(FieldXMPCreateDate, m.XMP.CreateDate)
	add(FieldXMPDateTimeOriginal, m.XMP.DateTimeOriginal)
	add(FieldIPTCDateCreated, m.IPTC.DateCreated)
	return out
}

// PlanCaptureDate plans setting the file's capture date to d:
//   - every capture date field the file has gets d, so none disagrees
//     afterwards; one it doesn't have isn't added;
//   - a file with none gets its format's standard field: Exif
//     DateTimeOriginal (with OffsetTimeOriginal where d's offset is known)
//     for JPEG, HEIF and TIFF-based files, XMP photoshop:DateCreated for
//     PNG and WebP;
//   - Exif DateTimeDigitized is never added, and is changed only where it
//     equals the old capture date (it means when the image was digitized,
//     a scan's date, say).
//
// It returns the plan and every field it changes, before and after. A
// movie's is planned as CaptureDateVideoEdit describes; to combine the
// date with other changes in one plan, take the edit from CaptureDateEdit
// or CaptureDateVideoEdit and add them to it.
func PlanCaptureDate(src io.ReaderAt, size int64, d Date) (*Plan, []CaptureDateChange, error) {
	if detectFormat(src, size) == formatMovie {
		edit, changes, err := CaptureDateVideoEdit(src, size, d)
		if err != nil {
			return nil, nil, err
		}
		p, err := PlanVideoMetadata(src, size, edit)
		if err != nil {
			return nil, nil, err
		}
		return p, changes, nil
	}
	edit, changes, err := CaptureDateEdit(src, size, d)
	if err != nil {
		return nil, nil, err
	}
	p, err := PlanMetadata(src, size, edit)
	if err != nil {
		return nil, nil, err
	}
	return p, changes, nil
}

// CaptureDateEdit is the edit PlanCaptureDate plans for an image (see
// there), and the fields it changes, before and after: a MetadataEdit with
// only the date fields set. A caller adds its other changes (keywords, a
// title, a place) to the same edit's Exif, XMP and IPTC parts, creating
// them where nil, and plans the whole with PlanMetadata. Its date fields
// are to be left as they are. A movie gives an error: see
// CaptureDateVideoEdit.
func CaptureDateEdit(src io.ReaderAt, size int64, d Date) (MetadataEdit, []CaptureDateChange, error) {
	var edit MetadataEdit
	if d.Time.IsZero() {
		return edit, nil, fmt.Errorf("mediameta: a capture date without a time")
	}
	if d.Precision == 0 {
		d.Precision = PrecisionSecond
	}
	if detectFormat(src, size) == formatMovie {
		return edit, nil, fmt.Errorf("%w: a movie's capture date is CaptureDateVideoEdit's", ErrUnsupported)
	}
	m, err := ReadAll(src, size)
	if err != nil {
		return edit, nil, err
	}
	have := imageCaptureDates(m)
	var changes []CaptureDateChange
	exifTime := d.Time
	setExif := func() *ExifEdit {
		if edit.Exif == nil {
			edit.Exif = &ExifEdit{}
		}
		return edit.Exif
	}
	setXMP := func() *XMPEdit {
		if edit.XMP == nil {
			edit.XMP = &XMPEdit{}
		}
		return edit.XMP
	}
	// The capture date before: the first capture field (not Digitized).
	var old *Date
	for _, h := range have {
		if h.Field != FieldExifDateTimeDigitized {
			o := h.Date
			old = &o
			break
		}
	}
	nd := d
	// Exif's two dates share one offset choice: DateTimeOriginal's.
	exifD := d
	for _, h := range have {
		if h.Field == FieldExifDateTimeOriginal {
			exifD = keepOffset(d, h.Date)
		}
	}
	exifTime = exifD.Time
	for _, h := range have {
		// A clock time keeps the field's own offset where it has one.
		fd := keepOffset(d, h.Date)
		switch h.Field {
		case FieldExifDateTimeOriginal:
			e := setExif()
			e.DateTimeOriginal, e.OffsetKnown = &exifTime, exifD.OffsetKnown
			fd = exifD
		case FieldExifDateTimeDigitized:
			if old == nil || !sameCaptureMoment(h.Date, *old) {
				continue
			}
			e := setExif()
			e.DateTimeDigitized, e.OffsetKnown = &exifTime, exifD.OffsetKnown
			fd = exifD
		case FieldXMPDateCreated:
			setXMP().DateCreated = &fd
		case FieldXMPCreateDate:
			setXMP().CreateDate = &fd
		case FieldXMPDateTimeOriginal:
			setXMP().DateTimeOriginal = &fd
		case FieldIPTCDateCreated:
			edit.IPTC = &IPTCEdit{DateCreated: &fd}
		}
		if !sameCaptureDate(h.Date, fd) {
			changes = append(changes, CaptureDateChange{Field: h.Field, Before: h.Date, After: fd})
		}
	}
	if old == nil {
		// No capture date: the format's standard field.
		switch detectFormat(src, size) {
		case formatPNG, formatWebP:
			setXMP().DateCreated = &nd
			changes = append(changes, CaptureDateChange{Field: FieldXMPDateCreated, After: d})
		default:
			e := setExif()
			e.DateTimeOriginal, e.OffsetKnown = &exifTime, d.OffsetKnown
			changes = append(changes, CaptureDateChange{Field: FieldExifDateTimeOriginal, After: d})
		}
	}
	return edit, changes, nil
}

// SetCaptureDate writes to dst the file in src with its capture date set
// to d, as PlanCaptureDate plans it, and returns the fields it changed.
func SetCaptureDate(src io.ReaderAt, size int64, dst io.Writer, d Date) ([]CaptureDateChange, error) {
	p, changes, err := PlanCaptureDate(src, size, d)
	if err != nil {
		return nil, err
	}
	if _, err := p.WriteTo(dst); err != nil {
		return nil, err
	}
	return changes, nil
}

// sameCaptureDate is whether two dates are the same instant (or clock time,
// without an offset) and both know their offset or neither does.
func sameCaptureDate(a, b Date) bool {
	return a.OffsetKnown == b.OffsetKnown && a.Time.Equal(b.Time)
}

// sameCaptureMoment is whether two dates are the same moment as far as
// both tell: the same instant where both know their offset, else the same
// clock time (to the second). Cameras write DateTimeOriginal and
// DateTimeDigitized with one clock time but often an offset for the first
// alone.
func sameCaptureMoment(a, b Date) bool {
	if a.OffsetKnown && b.OffsetKnown {
		return a.Time.Equal(b.Time)
	}
	x, y := a.Time, b.Time
	return x.Year() == y.Year() && x.YearDay() == y.YearDay() && x.Hour() == y.Hour() &&
		x.Minute() == y.Minute() && x.Second() == y.Second()
}

// movieCaptureDates lists a movie's capture date fields: the Keys
// creation date, the user data's ©day, the movie header's creation time
// (where it isn't 0, "unknown"), and its XMP packet's dates.
func movieCaptureDates(r io.ReaderAt, size int64) ([]CaptureDate, error) {
	top, err := bmff.ReadBoxes(r, 0, size)
	if err != nil {
		return nil, err
	}
	moovBox, ok := bmff.Find(top, bmff.T("moov"))
	if !ok {
		return nil, fmt.Errorf("%w: no movie box", ErrMalformed)
	}
	if moovBox.Size > maxMoov {
		return nil, fmt.Errorf("%w: a movie box of %d bytes", ErrUnsupported, moovBox.Size)
	}
	b := make([]byte, moovBox.Size)
	if _, err := r.ReadAt(b, moovBox.Offset); err != nil {
		return nil, fmt.Errorf("%w: reading the movie box: %v", ErrMalformed, err)
	}
	moov, err := parseQTNode(b, 0)
	if err != nil {
		return nil, err
	}
	var out []CaptureDate
	if keys, err := keysMeta(moov, false); err == nil && keys != nil {
		if s, ok := keys.text(keyCreated); ok {
			if d, ok := parseQTDate(s); ok {
				out = append(out, CaptureDate{Field: FieldQuickTimeKeysCreationDate, Date: d})
			}
		}
	}
	if udta := moov.child(bmff.T("udta")); udta != nil && udta.parsed() {
		if s, ok := udtaText(udta, "\xa9day"); ok {
			if d, ok := parseQTDate(s); ok {
				out = append(out, CaptureDate{Field: FieldQuickTimeUserDataDay, Date: d})
			}
		}
	}
	if mvhd := moov.child(bmff.T("mvhd")); mvhd != nil {
		if t, _ := parseMvhd(mvhd.payload()); !t.IsZero() {
			out = append(out, CaptureDate{Field: FieldQuickTimeMovieHeader, Date: Date{Time: t, OffsetKnown: true, Precision: PrecisionSecond}})
		}
	}
	// The movie's XMP packet (a top-level uuid box, or the user data's XMP_).
	kids, _ := bmff.ReadBoxes(r, moovBox.Body(), moovBox.End())
	var udtaTags qtTags
	if u, ok := bmff.Find(kids, bmff.T("udta")); ok {
		udtaTags, _ = readUdta(r, u)
	}
	if packet, err := movieXMP(r, size, top, udtaTags); err == nil && packet != nil {
		if x, err := ParseXMP(packet); err == nil {
			for _, f := range []struct {
				field string
				d     *Date
			}{{FieldXMPDateCreated, x.DateCreated}, {FieldXMPCreateDate, x.CreateDate}, {FieldXMPDateTimeOriginal, x.DateTimeOriginal}} {
				if f.d != nil && !f.d.Time.IsZero() {
					out = append(out, CaptureDate{Field: f.field, Date: *f.d})
				}
			}
		}
	}
	return out, nil
}

// parseQTDate reads a movie's date text: ISO 8601 with an offset, else a
// clock time without one ("2006-01-02T15:04:05"), else a date alone.
func parseQTDate(s string) (Date, bool) {
	if t, ok := parseISO8601(s); ok {
		return Date{Time: t, OffsetKnown: true, Precision: PrecisionSecond}, true
	}
	s = strings.TrimSpace(s)
	for _, l := range []struct {
		layout string
		p      DatePrecision
	}{{"2006-01-02T15:04:05", PrecisionSecond}, {"2006-01-02 15:04:05", PrecisionSecond}, {"2006-01-02", PrecisionDay}} {
		if t, err := time.ParseInLocation(l.layout, s, time.UTC); err == nil {
			return Date{Time: t, Precision: l.p}, true
		}
	}
	return Date{}, false
}

// CaptureDateVideoEdit is the edit PlanCaptureDate plans for a movie, and
// the fields it changes, before and after: the Keys creation
// date and ©day where the movie has them (each in its own offset form),
// the movie header's creation time where it isn't 0, the XMP packet's
// dates it has; a movie without any gets the movie header's creation
// time, its format's standard field. The track headers' times and every
// duration are left as they are. A date without a known offset is written
// to the movie header as if it were UTC.
//
// A caller may add other changes (a place, a title) to the edit and plan
// the whole with PlanVideoMetadata; its Created is to be left as it is,
// since the edit carries how the date is written.
func CaptureDateVideoEdit(src io.ReaderAt, size int64, d Date) (VideoEdit, []CaptureDateChange, error) {
	if d.Time.IsZero() {
		return VideoEdit{}, nil, fmt.Errorf("mediameta: a capture date without a time")
	}
	if d.Precision == 0 {
		d.Precision = PrecisionSecond
	}
	have, err := movieCaptureDates(src, size)
	if err != nil {
		return VideoEdit{}, nil, err
	}
	t := d.Time
	nd := d
	edit := VideoEdit{Created: &t, capture: &nd}
	var changes []CaptureDateChange
	var x XMPEdit
	// The movie header takes the Keys date's offset for a clock time
	// (applyVideoEdit does the same).
	mvhdD := d
	for _, h := range have {
		if h.Field == FieldQuickTimeKeysCreationDate {
			mvhdD = keepOffset(d, h.Date)
		}
	}
	for _, h := range have {
		fd := keepOffset(d, h.Date)
		switch h.Field {
		case FieldQuickTimeMovieHeader:
			edit.captureMvhd = true
			fd = Date{Time: mvhdD.Time.UTC(), OffsetKnown: true, Precision: PrecisionSecond}
		case FieldXMPDateCreated:
			x.DateCreated = &fd
		case FieldXMPCreateDate:
			x.CreateDate = &fd
		case FieldXMPDateTimeOriginal:
			x.DateTimeOriginal = &fd
		}
		if !sameCaptureDate(h.Date, fd) {
			changes = append(changes, CaptureDateChange{Field: h.Field, Before: h.Date, After: fd})
		}
	}
	if x != (XMPEdit{}) {
		edit.XMP = &x
	}
	if len(have) == 0 {
		edit.captureMvhd = true
		changes = append(changes, CaptureDateChange{Field: FieldQuickTimeMovieHeader, After: d})
	}
	return edit, changes, nil
}

// keepOffset is d for a field whose value is old: a date whose offset
// isn't known (a clock time) keeps old's offset where it had one, its
// clock time in that zone, so a write doesn't drop a zone the file has;
// any other is d.
func keepOffset(d, old Date) Date {
	if d.OffsetKnown || !old.OffsetKnown {
		return d
	}
	// The offset itself, not a zone with rules: a date parsed in the
	// machine's own zone would take that zone's offset for the new day.
	_, off := old.Time.Zone()
	t := d.Time
	d.Time = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.FixedZone("", off))
	d.OffsetKnown = true
	return d
}

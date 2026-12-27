package mediameta

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

// gpsTimeJPEG is a JPEG with a position (when pos) and the GPS IFD entries
// extra.
func gpsTimeJPEG(t *testing.T, order byteOrder, pos bool, extra func(b *tiffBuilder) []tiffEntry) []byte {
	t.Helper()
	b := &tiffBuilder{order: order}
	b.ifd0 = []tiffEntry{{tagOrientation, typeShort, 1, b.short(1)}}
	n, date := asciiValue("2026:12:24 16:31:37")
	b.exif = []tiffEntry{{tagDateTimeOriginal, typeASCII, n, date}}
	if pos {
		b.gp = []tiffEntry{
			{tagGPSLatitudeRef, typeASCII, 2, []byte("N\x00")},
			{tagGPSLatitude, typeRational, 3, b.rationals([2]uint32{51, 1}, [2]uint32{30, 1}, [2]uint32{0, 1})},
			{tagGPSLongitudeRef, typeASCII, 2, []byte("E\x00")},
			{tagGPSLongitude, typeRational, 3, b.rationals([2]uint32{7, 1}, [2]uint32{7, 1}, [2]uint32{0, 1})},
		}
	}
	b.gp = append(b.gp, extra(b)...)
	return withSegments(plainJPEG(t), exifSegment(b.build()))
}

func stamps(day string, h, m, s [2]uint32) func(b *tiffBuilder) []tiffEntry {
	return func(b *tiffBuilder) []tiffEntry {
		n, d := asciiValue(day)
		return []tiffEntry{
			{tagGPSTimeStamp, typeRational, 3, b.rationals(h, m, s)},
			{tagGPSDateStamp, typeASCII, n, d},
		}
	}
}

func TestGPSTime(t *testing.T) {
	one := func(v uint32) [2]uint32 { return [2]uint32{v, 1} }
	day := "2026:12:24"
	want := time.Date(2026, 12, 24, 14, 33, 58, 160e6, time.UTC)
	for _, c := range []struct {
		name  string
		pos   bool
		extra func(b *tiffBuilder) []tiffEntry
		want  time.Time
	}{
		{"with a fraction", true, stamps(day, one(14), one(33), [2]uint32{5816, 100}), want},
		{"dashes", true, stamps("2026-12-24", one(14), one(33), [2]uint32{5816, 100}), want},
		{"no position", false, stamps(day, one(14), one(33), [2]uint32{5816, 100}), want},
		{"midnight", true, stamps(day, one(0), one(0), one(0)), time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)},
		{"hour 24", true, stamps(day, one(24), one(0), one(0)), time.Time{}},
		{"second 60", true, stamps(day, one(14), one(33), one(60)), time.Time{}},
		{"zero denominator", true, stamps(day, one(14), one(33), [2]uint32{58, 0}), time.Time{}},
		{"blank date", true, stamps("          ", one(14), one(33), one(58)), time.Time{}},
		{"zero date", true, stamps("0000:00:00", one(14), one(33), one(58)), time.Time{}},
		{"impossible date", true, stamps("2026:02:30", one(14), one(33), one(58)), time.Time{}},
		{"date alone", true, func(b *tiffBuilder) []tiffEntry { return stamps(day, one(1), one(1), one(1))(b)[1:] }, time.Time{}},
		{"time alone", true, func(b *tiffBuilder) []tiffEntry { return stamps(day, one(1), one(1), one(1))(b)[:1] }, time.Time{}},
		{"two values", true, func(b *tiffBuilder) []tiffEntry {
			e := stamps(day, one(1), one(1), one(1))(b)
			e[0] = tiffEntry{tagGPSTimeStamp, typeRational, 2, b.rationals(one(1), one(1))}
			return e
		}, time.Time{}},
	} {
		for _, order := range []byteOrder{binary.BigEndian, binary.LittleEndian} {
			file := gpsTimeJPEG(t, order, c.pos, c.extra)
			x, err := ReadExif(bytes.NewReader(file), int64(len(file)))
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if !x.GPSTime.Equal(c.want) || x.GPSTime.IsZero() != c.want.IsZero() {
				t.Errorf("%s, %v: %v, want %v", c.name, order, x.GPSTime, c.want)
			}
			if (x.GPS != nil) != c.pos || x.DateTimeOriginal.IsZero() {
				t.Errorf("%s: position %v, taken %v", c.name, x.GPS, x.DateTimeOriginal)
			}
		}
	}
}

// Setting or removing a position keeps the stamps, as the GPS IFD's other
// tags.
func TestGPSTimeAfterAnEdit(t *testing.T) {
	file := gpsTimeJPEG(t, binary.LittleEndian, true, stamps("2026:12:24", [2]uint32{14, 1}, [2]uint32{33, 1}, [2]uint32{58, 1}))
	want := time.Date(2026, 12, 24, 14, 33, 58, 0, time.UTC)
	for _, c := range []struct {
		name string
		edit ExifEdit
		want time.Time
	}{
		{"set", ExifEdit{GPS: &GPS{Latitude: 1, Longitude: 2}}, want},
		{"removed", ExifEdit{RemoveGPS: true}, want},
	} {
		var out bytes.Buffer
		if err := SetMetadata(bytes.NewReader(file), int64(len(file)), &out, MetadataEdit{Exif: &c.edit}); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		x, err := ReadExif(bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil || !x.GPSTime.Equal(c.want) {
			t.Errorf("%s: %v (%v), want %v", c.name, x.GPSTime, err, c.want)
		}
	}
}

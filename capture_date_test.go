package mediameta

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

var captureTestDate = Date{Time: time.Date(2020, 1, 2, 3, 4, 5, 0, time.FixedZone("", 3600)), OffsetKnown: true, Precision: PrecisionSecond}

// setCapture sets captureTestDate on file and returns the result, the
// fields changed (sorted) and the fields the result has.
func setCapture(t *testing.T, file []byte) ([]byte, []string, []CaptureDate) {
	t.Helper()
	var out bytes.Buffer
	changes, err := SetCaptureDate(bytes.NewReader(file), int64(len(file)), &out, captureTestDate)
	if err != nil {
		t.Fatal(err)
	}
	var changed []string
	for _, c := range changes {
		if !c.After.Time.Equal(captureTestDate.Time) {
			t.Errorf("change %s: after %v", c.Field, c.After)
		}
		changed = append(changed, c.Field)
	}
	sort.Strings(changed)
	after, err := CaptureDates(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), changed, after
}

func fieldsOf(ds []CaptureDate) map[string]Date {
	m := map[string]Date{}
	for _, d := range ds {
		m[d.Field] = d.Date
	}
	return m
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A file without a capture date gets exactly its format's standard field.
func TestCaptureDateStandardField(t *testing.T) {
	for _, c := range []struct {
		name  string
		file  []byte
		field string
	}{
		{"jpeg", plainJPEG(t), FieldExifDateTimeOriginal},
		{"png", testPNG(t), FieldXMPDateCreated},
		{"webp", readFile(t, "testdata/webp/lossy.webp"), FieldXMPDateCreated},
		{"movie without a date", readFile(t, "testdata/video/rotate90.mp4"), FieldQuickTimeMovieHeader},
	} {
		before, err := CaptureDates(bytes.NewReader(c.file), int64(len(c.file)))
		if err != nil || len(before) != 0 {
			t.Fatalf("%s: the source has %v (%v)", c.name, before, err)
		}
		_, changed, after := setCapture(t, c.file)
		if !equalStrings(changed, []string{c.field}) {
			t.Errorf("%s: changed %v, want only %s", c.name, changed, c.field)
		}
		got := fieldsOf(after)
		if len(got) != 1 || !got[c.field].Time.Equal(captureTestDate.Time) {
			t.Errorf("%s: after %v", c.name, after)
		}
	}
}

// Every field a file has gets the date; none is added; DateTimeDigitized
// follows only where it equalled the old capture date.
func TestCaptureDateUpdatesEveryField(t *testing.T) {
	old := time.Date(2015, 6, 7, 8, 9, 10, 0, time.FixedZone("", 7200))
	oldDate := Date{Time: old, OffsetKnown: true, Precision: PrecisionSecond}
	scan := time.Date(2019, 1, 1, 12, 0, 0, 0, time.FixedZone("", 0))
	for _, c := range []struct {
		name      string
		digitized time.Time
		want      []string
	}{
		{"digitized equal", old, []string{FieldExifDateTimeDigitized, FieldExifDateTimeOriginal, FieldXMPCreateDate, FieldXMPDateCreated}},
		{"digitized a scan's date", scan, []string{FieldExifDateTimeOriginal, FieldXMPCreateDate, FieldXMPDateCreated}},
	} {
		var src bytes.Buffer
		dig := c.digitized
		edit := MetadataEdit{
			Exif: &ExifEdit{DateTimeOriginal: &old, DateTimeDigitized: &dig, OffsetKnown: true},
			XMP:  &XMPEdit{DateCreated: &oldDate, CreateDate: &oldDate},
		}
		j := plainJPEG(t)
		if err := SetMetadata(bytes.NewReader(j), int64(len(j)), &src, edit); err != nil {
			t.Fatal(err)
		}
		_, changed, after := setCapture(t, src.Bytes())
		sort.Strings(c.want)
		if !equalStrings(changed, c.want) {
			t.Errorf("%s: changed %v, want %v", c.name, changed, c.want)
		}
		got := fieldsOf(after)
		for _, f := range []string{FieldExifDateTimeOriginal, FieldXMPDateCreated, FieldXMPCreateDate} {
			if !got[f].Time.Equal(captureTestDate.Time) {
				t.Errorf("%s: %s %v", c.name, f, got[f])
			}
		}
		if _, ok := got[FieldXMPDateTimeOriginal]; ok {
			t.Errorf("%s: XMP exif:DateTimeOriginal added", c.name)
		}
		wantDig := captureTestDate.Time
		if c.digitized.Equal(scan) {
			wantDig = time.Date(2019, 1, 1, 12, 0, 0, 0, time.UTC) // its clock time, as written
		}
		if !got[FieldExifDateTimeDigitized].Time.Equal(wantDig) {
			t.Errorf("%s: DateTimeDigitized %v, want %v", c.name, got[FieldExifDateTimeDigitized].Time, wantDig)
		}
	}
	// DateTimeDigitized is never added.
	_, _, after := setCapture(t, plainJPEG(t))
	if _, ok := fieldsOf(after)[FieldExifDateTimeDigitized]; ok {
		t.Error("DateTimeDigitized added to a JPEG without one")
	}
}

// Movies: the Keys creation date and ©day only where the movie has them,
// the movie header where it has a time, the XMP packet's dates.
func TestCaptureDateMovies(t *testing.T) {
	for _, c := range []struct {
		file string
		want []string
	}{
		{"testdata/video/keys.mov", []string{FieldQuickTimeKeysCreationDate}},
		{"testdata/video/udta.mov", []string{FieldQuickTimeUserDataDay}},
		{"testdata/video/keys-mvhd.mov", []string{FieldQuickTimeKeysCreationDate, FieldQuickTimeMovieHeader}},
		{"testdata/video/xmp.mp4", []string{FieldXMPDateCreated}},
	} {
		_, changed, after := setCapture(t, readFile(t, c.file))
		sort.Strings(c.want)
		if !equalStrings(changed, c.want) {
			t.Errorf("%s: changed %v, want %v", c.file, changed, c.want)
		}
		got := fieldsOf(after)
		if len(got) != len(c.want) {
			t.Errorf("%s: fields after %v, want only %v", c.file, after, c.want)
		}
		for _, f := range c.want {
			if !got[f].Time.Equal(captureTestDate.Time) {
				t.Errorf("%s: %s %v", c.file, f, got[f])
			}
		}
	}
}

// ExifTool reads the date set, in every field the result has.
func TestCaptureDateAgreesWithExifTool(t *testing.T) {
	tool, err := exec.LookPath("exiftool")
	if err != nil {
		t.Skip("exiftool not installed")
	}
	dir := t.TempDir()
	files := map[string][]byte{
		"plain.jpg": plainJPEG(t), "plain.png": testPNG(t), "lossy.webp": readFile(t, "testdata/webp/lossy.webp"),
		"keys.mov": readFile(t, "testdata/video/keys.mov"), "udta.mov": readFile(t, "testdata/video/udta.mov"),
		"keys-mvhd.mov": readFile(t, "testdata/video/keys-mvhd.mov"), "xmp.mp4": readFile(t, "testdata/video/xmp.mp4"),
		"rotate90.mp4": readFile(t, "testdata/video/rotate90.mp4"),
	}
	tags := map[string]string{
		FieldExifDateTimeOriginal:      "ExifIFD:DateTimeOriginal",
		FieldXMPDateCreated:            "XMP-photoshop:DateCreated",
		FieldXMPCreateDate:             "XMP-xmp:CreateDate",
		FieldQuickTimeKeysCreationDate: "Keys:CreationDate",
		FieldQuickTimeUserDataDay:      "UserData:ContentCreateDate",
		FieldQuickTimeMovieHeader:      "QuickTime:CreateDate",
	}
	for name, file := range files {
		out, _, after := setCapture(t, file)
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, out, 0o644); err != nil {
			t.Fatal(err)
		}
		b, err := exec.Command(tool, "-j", "-G1", "-time:all", "-api", "QuickTimeUTC", "-d", "%Y-%m-%dT%H:%M:%S%z", p).Output()
		if err != nil {
			t.Fatal(err)
		}
		var got []map[string]any
		if err := json.Unmarshal(b, &got); err != nil || len(got) != 1 {
			t.Fatalf("%s: %v", name, err)
		}
		for _, f := range after {
			tag, ok := tags[f.Field]
			if !ok {
				continue
			}
			s, _ := got[0][tag].(string)
			at, err := time.Parse("2006-01-02T15:04:05-0700", s)
			if err != nil {
				at, err = time.Parse("2006-01-02T15:04:05", s)
			}
			// Exif without an offset tag reads as its clock time.
			clock := f.Field == FieldExifDateTimeOriginal && at.Equal(time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC))
			if err != nil || !at.Equal(captureTestDate.Time) && !clock {
				t.Errorf("%s: ExifTool's %s %q, want %v", name, tag, s, captureTestDate.Time)
			}
		}
	}
}

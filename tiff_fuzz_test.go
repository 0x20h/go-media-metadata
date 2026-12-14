package mediameta

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// FuzzParseExif fuzzes the TIFF data of an Exif block on its own, the IFDs
// and the camera makers' notes in it (Canon's lens and settings, Apple's
// content identifier), without a container around it: seeded with the
// Exif blocks of the test JPEGs, those with maker notes among them.
func FuzzParseExif(f *testing.F) {
	for _, dir := range []string{"testdata/exiftool", "testdata/imageio-corpus", "testdata/avi", "testdata/video"} {
		paths, _ := filepath.Glob(filepath.Join(dir, "*"))
		for _, p := range paths {
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			if i := bytes.Index(b, []byte("Exif\x00\x00")); i >= 0 {
				f.Add(b[i+6:])
			}
		}
	}
	f.Add([]byte("II*\x00\x08\x00\x00\x00"))
	f.Add([]byte("MM\x00*\x00\x00\x00\x08"))
	f.Fuzz(func(t *testing.T, data []byte) {
		withinDeadline(t, func() {
			x := parseExif(data)
			if x.Orientation != 0 && !x.Orientation.Valid() {
				t.Errorf("orientation %d", x.Orientation)
			}
			if g := x.GPS; g != nil && (math.Abs(g.Latitude) > 90 || math.Abs(g.Longitude) > 180 || math.IsNaN(g.Altitude)) {
				t.Errorf("position %+v", *g)
			}
			c := x.Camera
			for _, v := range []float64{c.FNumber, c.ExposureTime, c.FocalLength} {
				if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
					t.Errorf("camera %+v", c)
				}
			}
			if c.ISO < 0 || c.FocalLengthIn35mm < 0 {
				t.Errorf("camera %+v", c)
			}
			_ = appleContentIdentifier(data)
		})
	})
}

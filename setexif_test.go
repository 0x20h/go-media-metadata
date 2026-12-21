package mediameta

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestSetExif(t *testing.T) {
	files := chunkedFiles(t)
	files["plain.jpg"] = plainJPEG(t)
	for _, f := range planFiles(t) {
		files[f.name] = f.data
	}
	for name, file := range files {
		t.Run(name, func(t *testing.T) {
			r, n := bytes.NewReader(file), int64(len(file))
			tiff := photoTIFF(binary.BigEndian)
			var dst bytes.Buffer
			if err := SetExif(r, n, &dst, tiff); err != nil {
				t.Fatal(err)
			}
			got, err := ReadExif(bytes.NewReader(dst.Bytes()), int64(dst.Len()))
			if err != nil || got.DateTimeOriginal.Format("2006-01-02T15:04:05.99Z07:00") != "2025-05-04T13:14:15.25+02:00" ||
				got.GPS == nil || got.GPS.Latitude != 51.5 {
				t.Fatalf("ReadExif: %+v, %v", got, err)
			}
			sameImage(t, file, dst.Bytes())
		})
	}
}

func TestSetExifErrors(t *testing.T) {
	file := testPNG(t)
	r, n := bytes.NewReader(file), int64(len(file))
	var dst bytes.Buffer
	if err := SetExif(r, n, &dst, nil); err == nil || dst.Len() != 0 {
		t.Fatalf("missing TIFF: %v, wrote %d bytes", err, dst.Len())
	}
	reader, writer := io.Pipe()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if err := SetExif(r, n, writer, photoTIFF(binary.LittleEndian)); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error: %v", err)
	}
}

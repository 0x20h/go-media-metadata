package mediameta

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// stopWriter accepts a prefix, then fails even if the limit falls mid-write.
type stopWriter struct {
	buf   bytes.Buffer
	limit int
}

func (w *stopWriter) Write(b []byte) (int, error) {
	n, err := w.buf.Write(b[:min(len(b), w.limit-w.buf.Len())])
	if n < len(b) {
		return n, io.ErrClosedPipe
	}
	return n, err
}

func TestPlanWriteToInterrupted(t *testing.T) {
	for name, file := range xmpEditFiles(t) {
		t.Run(name, func(t *testing.T) {
			edit := combinedEdits(false)["exif and xmp"]
			p, err := PlanMetadata(bytes.NewReader(file), int64(len(file)), edit)
			if err != nil {
				t.Fatal(err)
			}
			want := written(t, p)
			for _, limit := range []int{0, len(want) / 2, len(want) - 1} {
				dst := &stopWriter{limit: limit}
				n, err := p.WriteTo(dst)
				if !errors.Is(err, io.ErrClosedPipe) || n != int64(limit) || !bytes.Equal(dst.buf.Bytes(), want[:limit]) {
					t.Fatalf("limit %d: WriteTo returned (%d, %v), destination has %d bytes", limit, n, err, dst.buf.Len())
				}
			}
			if !bytes.Equal(written(t, p), want) {
				t.Fatal("retry to a fresh destination changed the output")
			}
		})
	}
}

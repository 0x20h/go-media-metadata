package mediameta

import (
	"bytes"
	"testing"

	"github.com/0x20h/go-media-metadata/internal/bmff/testbuild"
)

// wrappedXMP is a title packet in an xpacket wrapper with padding.
func wrappedXMP(title string) []byte {
	p := append([]byte("<?xpacket begin=\"\uFEFF\" id=\"W5M0MpCehiHzreSzNTczkc9d\"?>\n"), xmpTitled(title)...)
	p = append(p, padding(300)...)
	return append(p, "<?xpacket end=\"w\"?>"...)
}

// A HEIF XMP item whose packet is followed by a NUL after its xpacket end
// instruction, as some phones write it, reads without a repair and takes
// an edit; the NUL stays after the packet, and the gain map's own XMP
// item stays byte for byte. Likewise a packet followed by more than a NUL
// (an item whose extent runs on into the next item's XMP).
func TestHEIFXMPTrailer(t *testing.T) {
	for _, c := range []struct {
		name    string
		trailer []byte
	}{
		{"a NUL", []byte{0}},
		{"a NUL and the gain map's packet", append([]byte{0}, gainMapXMP...)},
	} {
		packet := append(wrappedXMP("Lake"), c.trailer...)
		o := testbuild.Default()
		o.GainMap = true
		o.XMP = []testbuild.XMPItem{{ID: 40, Packet: packet, Of: testbuild.Primary}, {ID: 41, Packet: gainMapXMP, Of: testbuild.GainMap}}
		file, data := testbuild.Build(o)
		got, err := ReadXMP(bytes.NewReader(file), int64(len(file)))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if x, err := ParseXMP(got); err != nil || x.Title != "Lake" {
			t.Errorf("%s: read %q, %v", c.name, x.Title, err)
		}
		if m, err := ReadAll(bytes.NewReader(file), int64(len(file))); err != nil || m.Errors.XMP != nil || m.Title != "Lake" {
			t.Errorf("%s: ReadAll %q, %v, %v", c.name, m.Title, err, m.Errors.XMP)
		}
		renamed := "Renamed"
		p, err := PlanMetadata(bytes.NewReader(file), int64(len(file)), MetadataEdit{XMP: &XMPEdit{Title: &renamed}})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		checkPlan(t, file, p)
		out := written(t, p)
		items := itemData(t, out)
		if !bytes.Equal(items[41], data[41]) {
			t.Errorf("%s: the gain map's XMP changed:\n%q", c.name, items[41])
		}
		edited := items[40]
		if !bytes.HasSuffix(edited, c.trailer) || len(edited) != len(packet) {
			t.Errorf("%s: the edited item, %d bytes (was %d), ends %q", c.name, len(edited), len(packet), edited[max(0, len(edited)-40):])
		}
		if x, err := ParseXMP(edited); err != nil || x.Title != "Renamed" {
			t.Errorf("%s: after the write %q, %v", c.name, x.Title, err)
		}
	}
}

// EditXMP keeps a trailer after the xpacket end as it was, and the
// packet's length where the edit fits its padding; an edit that changes
// nothing gives the packet back byte for byte.
func TestEditXMPTrailer(t *testing.T) {
	packet := append(wrappedXMP("Lake"), 0)
	same := "Lake"
	if out, err := EditXMP(packet, XMPEdit{Title: &same}); err != nil || !bytes.Equal(out, packet) {
		t.Errorf("unchanged: %q, %v", out, err)
	}
	renamed := "A longer title"
	out, err := EditXMP(packet, XMPEdit{Title: &renamed})
	if err != nil || len(out) != len(packet) || out[len(out)-1] != 0 || !bytes.HasSuffix(out[:len(out)-1], []byte(`<?xpacket end="w"?>`)) {
		t.Fatalf("edited: %d bytes (was %d), %v\n%q", len(out), len(packet), err, out)
	}
	// White space after the end is XML's own: no trailer, as before.
	spaced := append(wrappedXMP("Lake"), "\n  "...)
	if _, trailer := splitXMPTrailer(spaced); trailer != nil {
		t.Errorf("white space split off: %q", trailer)
	}
}

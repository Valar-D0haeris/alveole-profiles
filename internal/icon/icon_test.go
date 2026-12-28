package icon

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestInitials(t *testing.T) {
	for name, want := range map[string]string{"été & co": "ÉC", "Work": "W", "a b c": "AB", "": "", "✨": ""} {
		if got := Initials(name); got != want {
			t.Errorf("%q: %q", name, got)
		}
	}
}

func TestIconsAreReadable(t *testing.T) {
	app, err := App()
	if err != nil {
		t.Fatal(err)
	}
	one, err := Profile("Été Client", "#FFEE00")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{app, one} {
		if n := int(binary.LittleEndian.Uint16(b[4:])); n != len(sizes) {
			t.Fatal(n)
		}
		for i, size := range sizes {
			entry := b[6+16*i:]
			length, start := binary.LittleEndian.Uint32(entry[8:]), binary.LittleEndian.Uint32(entry[12:])
			img, err := png.Decode(bytes.NewReader(b[start : start+length]))
			if err != nil || img.Bounds().Dx() != size {
				t.Fatal(size, err)
			}
		}
	}
	if _, err := Picture(app); err != ErrPicture {
		t.Error(err)
	}
	start := binary.LittleEndian.Uint32(app[6+16*7+12:])
	if _, err := Picture(app[start:]); err != nil {
		t.Error(err)
	}
	if _, err := Profile("a", "red"); err == nil {
		t.Error("bad color accepted")
	}
}

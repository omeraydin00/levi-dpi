package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"testing"
)

// readResources, .rsrc bölümündeki ağacı Windows'un yaptığı gibi gezer.
func readResources(t *testing.T, obj []byte) map[[2]uint32][]byte {
	t.Helper()
	f, err := pe.NewFile(bytes.NewReader(obj))
	if err != nil {
		t.Fatal(err)
	}
	sec, err := f.Section(".rsrc").Data()
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	const subdir = 1 << 31
	entries := func(at uint32) (out [][2]uint32) {
		n := uint32(le.Uint16(sec[at+14:]))
		for i := range n {
			e := sec[at+16+8*i:]
			out = append(out, [2]uint32{le.Uint32(e), le.Uint32(e[4:]) &^ subdir})
		}
		return out
	}
	got := map[[2]uint32][]byte{}
	for _, typ := range entries(0) {
		for _, id := range entries(typ[1]) {
			for _, lang := range entries(id[1]) {
				off, size := le.Uint32(sec[lang[1]:]), le.Uint32(sec[lang[1]+4:])
				got[[2]uint32{typ[0], id[0]}] = sec[off : off+size]
			}
		}
	}
	return got
}

func TestSysoResources(t *testing.T) {
	info, err := versionInfo(winPrograms[0], "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	res := append(iconResources([][]byte{[]byte("küçük"), []byte("büyük ikon")}, []int{16, 256}),
		resource{rtVersion, 1, info}, resource{rtManifest, 1, []byte(manifest)})
	got := readResources(t, syso(res))
	if len(got) != len(res) {
		t.Fatalf("%d kaynak okundu, %d bekleniyordu", len(got), len(res))
	}
	for _, r := range res {
		if !bytes.Equal(got[[2]uint32{r.typ, r.id}], r.data) {
			t.Errorf("tip %d, numara %d bozuk", r.typ, r.id)
		}
	}
}

func TestVersionInfo(t *testing.T) {
	b, err := versionInfo(winPrograms[1], "1.2.30")
	if err != nil {
		t.Fatal(err)
	}
	if n := binary.LittleEndian.Uint16(b); int(n) != len(b) {
		t.Errorf("uzunluk %d, %d bayt var", n, len(b))
	}
	for _, s := range []string{"1.2.30", "levi-dpi.exe", author} {
		if !bytes.Contains(b, utf16z(s)) {
			t.Errorf("%q yok", s)
		}
	}
	for _, v := range []string{"dev", "1.2", "1.2.x", "1.2.70000", "v1.2.3"} {
		if _, err := versionInfo(winPrograms[1], v); err == nil {
			t.Errorf("%q kabul edildi", v)
		}
	}
}

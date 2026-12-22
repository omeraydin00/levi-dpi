package main

import (
	"bytes"
	"encoding/binary"
)

// Windows kaynak tipleri.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24
)

type resource struct {
	typ, id uint32
	data    []byte
}

// iconResources, ikon görüntülerini ve onları bir araya getiren grup kaydını
// kaynağa çevirir.
func iconResources(images [][]byte, sizes []int) []resource {
	le := binary.LittleEndian
	// Grup kaydı, ICO başlığının aynısıdır; yalnızca dosya konumu yerine
	// ikonun kaynak numarası yazılır.
	group := new(bytes.Buffer)
	binary.Write(group, le, []uint16{0, 1, uint16(len(images))})
	var res []resource
	for i, data := range images {
		dim := byte(sizes[i]) // 256, 0 olarak yazılır
		group.Write([]byte{dim, dim, 0, 0})
		binary.Write(group, le, []uint16{1, 32})
		binary.Write(group, le, uint32(len(data)))
		binary.Write(group, le, uint16(i+1))
		res = append(res, resource{rtIcon, uint32(i + 1), data})
	}
	return append(res, resource{rtGroupIcon, 1, group.Bytes()})
}

// syso, kaynakları Windows exe'sine gömen nesneyi (COFF, amd64) üretir. Go,
// derlenen paketin klasöründeki *_windows_amd64.syso dosyasını exe'ye
// kendiliğinden bağlar. Kaynaklar tip ve numara sırasıyla verilmelidir.
func syso(res []resource) []byte {
	le := binary.LittleEndian

	// Aynı tipteki kaynaklar tek dizinde toplanır.
	var types [][]resource
	for i, r := range res {
		if i == 0 || r.typ != res[i-1].typ {
			types = append(types, nil)
		}
		types[len(types)-1] = append(types[len(types)-1], r)
	}

	// Üç katlı dizin: tip, numara, dil. Ardından veri kayıtları ve veriler.
	const dirHeader, dirEntry, dataEntry, subdir = 16, 8, 16, 1 << 31
	n := len(res)
	idsAt := dirHeader + len(types)*dirEntry
	langsAt := idsAt + len(types)*dirHeader + n*dirEntry
	entriesAt := langsAt + n*(dirHeader+dirEntry)
	dataAt := entriesAt + n*dataEntry

	sec := new(bytes.Buffer)
	dir := func(count int) {
		binary.Write(sec, le, []uint32{0, 0, 0})
		binary.Write(sec, le, []uint16{0, uint16(count)})
	}
	entry := func(id uint32, off int) { binary.Write(sec, le, []uint32{id, uint32(off)}) }

	dir(len(types))
	at := idsAt
	for _, t := range types {
		entry(t[0].typ, at|subdir)
		at += dirHeader + len(t)*dirEntry
	}
	at = langsAt
	for _, t := range types {
		dir(len(t))
		for _, r := range t {
			entry(r.id, at|subdir)
			at += dirHeader + dirEntry
		}
	}
	for i := range res {
		dir(1)
		entry(0, entriesAt+i*dataEntry)
	}
	var relocs []uint32
	off := dataAt
	for _, r := range res {
		relocs = append(relocs, uint32(sec.Len()))
		binary.Write(sec, le, []uint32{uint32(off), uint32(len(r.data)), 0, 0})
		off += (len(r.data) + 7) &^ 7
	}
	for _, r := range res {
		sec.Write(r.data)
		sec.Write(make([]byte, (8-len(r.data)%8)%8))
	}

	// COFF: dosya başlığı, tek bölüm (.rsrc), konum düzeltmeleri, sembol.
	const fileHeader, sectionHeader, relocSize = 20, 40, 10
	rawAt := fileHeader + sectionHeader
	relocAt := rawAt + sec.Len()
	symAt := relocAt + len(relocs)*relocSize
	name := [8]byte{'.', 'r', 's', 'r', 'c'}

	out := new(bytes.Buffer)
	binary.Write(out, le, []uint16{0x8664, 1})
	binary.Write(out, le, []uint32{0, uint32(symAt), 1})
	binary.Write(out, le, []uint16{0, 0})

	out.Write(name[:])
	binary.Write(out, le, []uint32{0, 0, uint32(sec.Len()), uint32(rawAt), uint32(relocAt), 0})
	binary.Write(out, le, []uint16{uint16(len(relocs)), 0})
	binary.Write(out, le, uint32(0x40000040)) // okunur, hazır veri

	out.Write(sec.Bytes())
	for _, at := range relocs {
		binary.Write(out, le, []uint32{at, 0})
		binary.Write(out, le, uint16(3)) // IMAGE_REL_AMD64_ADDR32NB
	}
	out.Write(name[:])
	binary.Write(out, le, uint32(0))
	binary.Write(out, le, []uint16{1, 0}) // bölüm 1, tipsiz
	out.Write([]byte{3, 0})               // statik sembol, ek kayıt yok
	binary.Write(out, le, uint32(4))      // boş dizgi tablosu
	return out.Bytes()
}

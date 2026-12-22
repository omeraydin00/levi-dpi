package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

// winProgram, bir Windows exe'sinin Özellikler penceresinde, Görev
// Yöneticisi'nde ve yönetici izni sorusunda görünen bilgileridir.
type winProgram struct {
	dir, file, description string
}

var winPrograms = []winProgram{
	{"levi-dpi", "levi-dpi-cli.exe", "levi-dpi komut satırı"},
	{"levi-dpi-tray", "levi-dpi.exe", "levi-dpi"},
}

const (
	author    = "Ömer Aydın"
	copyright = "© 2026 Ömer Aydın, MIT lisansı"
	homepage  = "https://github.com/omeraydin00/levi-dpi"
)

// manifest, programın normal yetkiyle başladığını ve Windows 10/11 için
// yazıldığını bildirir. Yönetici iznini tepsi uygulaması kendisi ister;
// izin verilmezse yalnızca tarayıcılar için çalışmaya devam eder.
const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
</assembly>
`

// versionInfo, VS_VERSIONINFO kaynağını üretir.
func versionInfo(p winProgram, version string) ([]byte, error) {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("sürüm 1.2.3 biçiminde olmalı: %q", version)
	}
	var v [3]uint32
	for i, s := range parts {
		n, err := strconv.ParseUint(s, 10, 16)
		if err != nil {
			return nil, fmt.Errorf("sürüm 1.2.3 biçiminde olmalı: %q", version)
		}
		v[i] = uint32(n)
	}
	high, low := v[0]<<16|v[1], v[2]<<16

	// VS_FIXEDFILEINFO
	fixed := new(bytes.Buffer)
	binary.Write(fixed, binary.LittleEndian, []uint32{
		0xFEEF04BD, 0x00010000,
		high, low, // dosya sürümü
		high, low, // ürün sürümü
		0x3F, 0, // bayraklar: normal yayın
		0x00040004, 1, 0, // Windows NT, uygulama
		0, 0,
	})

	var table [][]byte
	for _, kv := range [][2]string{
		{"Comments", homepage},
		{"CompanyName", author},
		{"FileDescription", p.description},
		{"FileVersion", version},
		{"InternalName", strings.TrimSuffix(p.file, ".exe")},
		{"LegalCopyright", copyright},
		{"OriginalFilename", p.file},
		{"ProductName", "levi-dpi"},
		{"ProductVersion", version},
	} {
		text := utf16z(kv[1])
		table = append(table, versionNode(kv[0], true, len(text)/2, text))
	}
	// 041F Türkçe, 04B0 (1200) Unicode.
	strs := versionNode("StringFileInfo", true, 0, nil,
		versionNode("041F04B0", true, 0, nil, table...))
	vars := versionNode("VarFileInfo", true, 0, nil,
		versionNode("Translation", false, 4, []byte{0x1F, 0x04, 0xB0, 0x04}))
	return versionNode("VS_VERSION_INFO", false, fixed.Len(), fixed.Bytes(), strs, vars), nil
}

// versionNode, sürüm bilgisi ağacının bir düğümüdür: uzunluklar, tip, ad,
// değer ve alt düğümler. Değer ve alt düğümler 4 bayta hizalanır; valueLen
// metinlerde harf, diğerlerinde bayt sayısıdır.
func versionNode(key string, text bool, valueLen int, value []byte, children ...[]byte) []byte {
	b := make([]byte, 6)
	align := func() {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
	}
	b = append(b, utf16z(key)...)
	align()
	b = append(b, value...)
	for _, c := range children {
		align()
		b = append(b, c...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], uint16(valueLen))
	if text {
		binary.LittleEndian.PutUint16(b[4:], 1)
	}
	return b
}

// utf16z, metni sonu sıfırlı UTF-16 yapar.
func utf16z(s string) []byte {
	var b []byte
	for _, c := range append(utf16.Encode([]rune(s)), 0) {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

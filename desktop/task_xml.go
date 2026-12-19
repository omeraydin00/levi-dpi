package desktop

import (
	"bytes"
	"encoding/xml"
	"path/filepath"
	"unicode/utf16"
)

// Windows'ta açılışta başlatma görevinin tanımı. Burada, platformdan
// bağımsız durur ki her sistemde test edilebilsin.

func taskXML(exe, userID string) []byte {
	esc := func(s string) string {
		var b bytes.Buffer
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return []byte(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>levi-dpi'yi oturum açılınca başlatır.</Description></RegistrationInfo>
  <Triggers>
    <LogonTrigger><Enabled>true</Enabled><UserId>` + esc(userID) + `</UserId></LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author"><UserId>` + esc(userID) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
  </Settings>
  <Actions Context="Author">
    <Exec><Command>` + esc(exe) + `</Command><WorkingDirectory>` + esc(winDir(exe)) + `</WorkingDirectory></Exec>
  </Actions>
</Task>
`)
}

// utf16File, schtasks'ın beklediği UTF-16 (BOM'lu) dosya içeriğini üretir.
func utf16File(b []byte) []byte {
	u := utf16.Encode([]rune(string(b)))
	out := make([]byte, 2, 2+2*len(u))
	out[0], out[1] = 0xFF, 0xFE
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

// winDir, Windows yolunun klasörünü verir; Mac'te test edilirken de ters
// bölü işaretini ayırıcı sayar.
func winDir(exe string) string {
	for i := len(exe) - 1; i >= 0; i-- {
		if exe[i] == '\\' || exe[i] == '/' {
			return exe[:i]
		}
	}
	return filepath.Dir(exe)
}

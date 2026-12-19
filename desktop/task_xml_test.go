package desktop

import (
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestTaskXML(t *testing.T) {
	exe := `C:\Users\Ali & Ayşe\İndirilenler\levi-dpi.exe`
	b := taskXML(exe, `MASAUSTU\Ali`)
	var task struct {
		Settings struct {
			Batteries     bool   `xml:"DisallowStartIfOnBatteries"`
			StopBatteries bool   `xml:"StopIfGoingOnBatteries"`
			Limit         string `xml:"ExecutionTimeLimit"`
		}
		Principals struct {
			Principal struct {
				RunLevel string
			}
		}
		Actions struct {
			Exec struct {
				Command, WorkingDirectory string
			}
		}
	}
	// Bildirimdeki UTF-16, dosya UTF-16'ya çevrildiği içindir; burada UTF-8
	// olarak okunur.
	body := strings.Replace(string(b), `encoding="UTF-16"`, `encoding="UTF-8"`, 1)
	if err := xml.Unmarshal([]byte(body), &task); err != nil {
		t.Fatalf("görev XML'i okunamadı: %v", err)
	}
	if task.Settings.Batteries || task.Settings.StopBatteries {
		t.Error("görev pilde başlamayacak ya da duracak")
	}
	if task.Settings.Limit != "PT0S" {
		t.Errorf("süre sınırı %q", task.Settings.Limit)
	}
	if task.Principals.Principal.RunLevel != "HighestAvailable" {
		t.Errorf("yetki %q", task.Principals.Principal.RunLevel)
	}
	if task.Actions.Exec.Command != exe {
		t.Errorf("komut %q", task.Actions.Exec.Command)
	}
	if task.Actions.Exec.WorkingDirectory != `C:\Users\Ali & Ayşe\İndirilenler` {
		t.Errorf("çalışma klasörü %q", task.Actions.Exec.WorkingDirectory)
	}
}

func TestUTF16File(t *testing.T) {
	b := utf16File([]byte("İş"))
	if b[0] != 0xFF || b[1] != 0xFE {
		t.Fatal("BOM yok")
	}
	u := make([]uint16, 0, (len(b)-2)/2)
	for i := 2; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	if got := string(utf16.Decode(u)); got != "İş" {
		t.Fatalf("çözülen %q", got)
	}
}

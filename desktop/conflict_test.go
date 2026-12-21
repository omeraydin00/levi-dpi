package desktop

import (
	"strings"
	"testing"
)

func TestRunningTools(t *testing.T) {
	got := runningTools([]string{"explorer.exe", "GoodbyeDPI.exe", "winws.exe", "chrome"})
	if strings.Join(got, ",") != "GoodbyeDPI,zapret" {
		t.Fatalf("beklenmeyen: %v", got)
	}
	if got := runningTools([]string{"Finder", "levi-dpi"}); len(got) != 0 {
		t.Fatalf("boş olmalıydı: %v", got)
	}
}

func TestLeftoverTools(t *testing.T) {
	texts := []string{"com.apple.foo.plist", "zapret.plist", "rdr-anchor \"spoofdpi\""}
	got := leftoverTools(texts, []string{"zapret"})
	if strings.Join(got, ",") != "SpoofDPI" {
		t.Fatalf("beklenmeyen: %v", got)
	}
}

func TestDescribe(t *testing.T) {
	if describe(nil, nil) != "" {
		t.Fatal("boş olmalıydı")
	}
	if s := describe([]string{"GoodbyeDPI"}, []string{"gecit"}); !strings.HasPrefix(s, "GoodbyeDPI de açık") {
		t.Fatalf("beklenmeyen: %q", s)
	}
	if s := describe(nil, []string{"zapret"}); !strings.Contains(s, "(zapret)") {
		t.Fatalf("beklenmeyen: %q", s)
	}
}

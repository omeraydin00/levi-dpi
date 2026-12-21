package desktop

import (
	"fmt"
	"strings"
)

// tool, levi-dpi ile çakışabilecek başka bir DPI aracıdır.
type tool struct {
	name  string
	procs []string // çalışan programın adı (.exe olmadan, küçük harf)
	marks []string // kalıntı dosya adlarında geçen sözcükler
}

var tools = []tool{
	{"GoodbyeDPI", []string{"goodbyedpi"}, []string{"goodbyedpi"}},
	{"zapret", []string{"winws", "tpws", "nfqws"}, []string{"zapret", "tpws"}},
	{"SpoofDPI", []string{"spoofdpi"}, []string{"spoofdpi"}},
	{"ByeDPI", []string{"ciadpi", "byedpi"}, []string{"byedpi", "ciadpi"}},
	{"gecit", []string{"gecit"}, []string{"gecit"}},
}

// runningTools, süreç adları arasında bilinen araçları bulur.
func runningTools(procs []string) []string {
	have := map[string]bool{}
	for _, p := range procs {
		p = strings.ToLower(strings.TrimSpace(p))
		have[strings.TrimSuffix(p, ".exe")] = true
	}
	var found []string
	for _, t := range tools {
		for _, p := range t.procs {
			if have[p] {
				found = append(found, t.name)
				break
			}
		}
	}
	return found
}

// leftoverTools, dosya adları ve içerikleri arasında bilinen araçların
// izlerini bulur. Çalışan araçlar ayrıca söylendiği için atlanır.
func leftoverTools(texts []string, running []string) []string {
	skip := map[string]bool{}
	for _, r := range running {
		skip[r] = true
	}
	var found []string
	for _, t := range tools {
		if skip[t.name] {
			continue
		}
	search:
		for _, text := range texts {
			text = strings.ToLower(text)
			for _, m := range t.marks {
				if strings.Contains(text, m) {
					found = append(found, t.name)
					break search
				}
			}
		}
	}
	return found
}

// describe, bulunanları kullanıcıya tek cümleyle anlatır.
func describe(running, leftover []string) string {
	switch {
	case len(running) > 0:
		them := "onu"
		if len(running) > 1 {
			them = "onları"
		}
		return fmt.Sprintf("%s de açık. levi-dpi ile birlikte çalışınca siteler açılmayabilir; %s kapat.", strings.Join(running, " ve "), them)
	case len(leftover) > 0:
		return fmt.Sprintf("Eski bir DPI programından (%s) kalan ayar var. Siteler açılmazsa o programı kaldır.", strings.Join(leftover, ", "))
	}
	return ""
}

// Conflict, bilgisayarda levi-dpi ile çakışabilecek başka bir DPI aracı
// varsa bunu anlatan kısa metni, yoksa boş dizgi döner.
func Conflict() string {
	running := runningTools(processNames())
	return describe(running, leftoverTools(leftoverTexts(), running))
}

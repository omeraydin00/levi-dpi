// icon, uygulamanın bütün ikonlarını tek bir tanımdan üretir:
//
//	go run ./packaging/icon
//	go run ./packaging/icon -windows 0.2.8
//
// İkincisi yalnızca Windows exe'lerine gömülen ikon, sürüm bilgisi ve
// manifesti yazar; make windows her derlemede çalıştırır.
//
// İşaret, sağ üstünde açıklık olan bir halka ve o açıklıktan çıkan bir oktur.
// Şekiller işaretli uzaklık fonksiyonlarıyla çizildiği için her boyutta
// keskin çıkar ve dışarıdan bir çizim aracı gerekmez. Android'in vektör
// ikonları aynı ölçülerle elle yazılmıştır (android/app/src/main/res).
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
)

// Bütün ölçüler 1024 birimlik bir tuval üzerindendir.
const canvas = 1024.0

type vec struct{ x, y float64 }

func (a vec) sub(b vec) vec           { return vec{a.x - b.x, a.y - b.y} }
func (a vec) add(b vec) vec           { return vec{a.x + b.x, a.y + b.y} }
func (a vec) mul(k float64) vec       { return vec{a.x * k, a.y * k} }
func (a vec) dot(b vec) float64       { return a.x*b.x + a.y*b.y }
func (a vec) len() float64            { return math.Hypot(a.x, a.y) }
func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

var center = vec{512, 512}

// ---- işaret ----------------------------------------------------------------

const (
	ringRadius = 230.0
	gapFrom    = 5.0   // açıklığın bittiği açı (derece, saat yönünde, doğudan)
	ringSweep  = 260.0 // halkanın kapladığı yay
	tipDist    = 350.0 // ok ucunun merkeze uzaklığı
	tailDist   = -110.0
	headLen    = 140.0
)

// distSegment, p'nin a-b doğru parçasına uzaklığıdır.
func distSegment(p, a, b vec) float64 {
	ab := b.sub(a)
	t := clamp(p.sub(a).dot(ab)/ab.dot(ab), 0, 1)
	return p.sub(a.add(ab.mul(t))).len()
}

// distArc, p'nin halka yayına uzaklığıdır.
func distArc(p vec) float64 {
	a0 := gapFrom * math.Pi / 180
	sweep := ringSweep * math.Pi / 180
	d := p.sub(center)
	t := math.Mod(math.Atan2(d.y, d.x)-a0+4*math.Pi, 2*math.Pi)
	if t <= sweep {
		return math.Abs(d.len() - ringRadius)
	}
	e0 := center.add(vec{math.Cos(a0), math.Sin(a0)}.mul(ringRadius))
	e1 := center.add(vec{math.Cos(a0 + sweep), math.Sin(a0 + sweep)}.mul(ringRadius))
	return math.Min(p.sub(e0).len(), p.sub(e1).len())
}

// glyph, p'nin işaretin çizgilerine işaretli uzaklığıdır (içerisi eksi).
func glyph(p vec, stroke float64) float64 {
	diag := vec{math.Sqrt2 / 2, -math.Sqrt2 / 2} // sağ üst
	tip := center.add(diag.mul(tipDist))
	tail := center.add(diag.mul(tailDist))
	d := distArc(p)
	d = math.Min(d, distSegment(p, tail, tip))
	d = math.Min(d, distSegment(p, tip, tip.add(vec{-headLen, 0})))
	d = math.Min(d, distSegment(p, tip, tip.add(vec{0, headLen})))
	return d - stroke/2
}

// İşaretin sınır kutusu tuvalin tam ortasında değil; ortalamak için kaydırılır.
var glyphOffset = vec{-8.7, 9.0}

// ---- gövde -----------------------------------------------------------------

// roundRect, merkezdeki yuvarlatılmış kareye işaretli uzaklıktır.
func roundRect(p vec, half, radius float64) float64 {
	q := vec{math.Abs(p.x-center.x) - (half - radius), math.Abs(p.y-center.y) - (half - radius)}
	out := vec{math.Max(q.x, 0), math.Max(q.y, 0)}.len()
	return out + math.Min(math.Max(q.x, q.y), 0) - radius
}

type rgb struct{ r, g, b float64 }

func lerp(a, b rgb, t float64) rgb {
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

var (
	violet = rgb{124, 92, 255}
	blue   = rgb{64, 132, 246}
	teal   = rgb{22, 200, 176}
	white  = rgb{255, 255, 255}
	black  = rgb{0, 0, 0}
)

// background, sol üstten sağ alta mor → mavi → turkuaz geçiştir.
func background(p vec, half float64, gray bool) rgb {
	t := clamp(((p.x-center.x)+(p.y-center.y))/(4*half)+0.5, 0, 1)
	var c rgb
	if t < 0.5 {
		c = lerp(violet, blue, t*2)
	} else {
		c = lerp(blue, teal, (t-0.5)*2)
	}
	// Üstte hafif bir aydınlık, altta hafif bir koyuluk derinlik verir.
	v := clamp((p.y-center.y)/half, -1, 1)
	if v < 0 {
		c = lerp(c, white, -v*0.10)
	} else {
		c = lerp(c, black, v*0.10)
	}
	if gray {
		l := 0.299*c.r + 0.587*c.g + 0.114*c.b
		c = lerp(rgb{l, l, l}, rgb{120, 124, 134}, 0.55)
	}
	return c
}

// ---- çizim -----------------------------------------------------------------

type spec struct {
	size int
	// Gövde: half 0 ise zemin çizilmez (yalnızca işaret).
	half, radius float64
	shadow       bool
	gray         bool
	opaque       bool // saydamlık yok, tuvalin tamamı zemin (iOS)
	// İşaret
	scale, stroke float64
	ink           rgb
	alpha         float64
}

func render(s spec) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, s.size, s.size))
	px := canvas / float64(s.size) // bir pikselin tuval birimi
	cover := func(d float64) float64 { return clamp(0.5-d/px, 0, 1) }
	for y := 0; y < s.size; y++ {
		for x := 0; x < s.size; x++ {
			p := vec{(float64(x) + 0.5) * px, (float64(y) + 0.5) * px}
			var c rgb
			a := 0.0
			over := func(src rgb, sa float64) {
				if sa <= 0 {
					return
				}
				na := sa + a*(1-sa)
				c = rgb{
					(src.r*sa + c.r*a*(1-sa)) / na,
					(src.g*sa + c.g*a*(1-sa)) / na,
					(src.b*sa + c.b*a*(1-sa)) / na,
				}
				a = na
			}
			if s.opaque {
				over(background(p, canvas/2, s.gray), 1)
			} else if s.half > 0 {
				if s.shadow {
					d := roundRect(vec{p.x, p.y - 14}, s.half, s.radius)
					f := clamp(1-(d+10)/46, 0, 1)
					over(black, 0.30*f*f)
				}
				d := roundRect(p, s.half, s.radius)
				over(background(p, s.half, s.gray), cover(d))
			}
			q := p.sub(center).sub(glyphOffset.mul(s.scale)).mul(1 / s.scale).add(center)
			over(s.ink, s.alpha*cover(glyph(q, s.stroke)*s.scale))
			img.SetNRGBA(x, y, color.NRGBA{
				uint8(clamp(c.r, 0, 255) + 0.5),
				uint8(clamp(c.g, 0, 255) + 0.5),
				uint8(clamp(c.b, 0, 255) + 0.5),
				uint8(a*255 + 0.5),
			})
		}
	}
	return img
}

func pngBytes(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func write(path string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		panic(err)
	}
	fmt.Println("yazıldı:", path)
}

// ico, PNG görüntüleri Windows'un ICO kabına koyar.
func ico(images [][]byte, sizes []int) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, []uint16{0, 1, uint16(len(images))})
	offset := 6 + 16*len(images)
	for i, data := range images {
		dim := byte(sizes[i]) // 256, kapta 0 olarak yazılır
		buf.Write([]byte{dim, dim, 0, 0})
		binary.Write(&buf, binary.LittleEndian, []uint16{1, 32})
		binary.Write(&buf, binary.LittleEndian, []uint32{uint32(len(data)), uint32(offset)})
		offset += len(data)
	}
	for _, data := range images {
		buf.Write(data)
	}
	return buf.Bytes()
}

// Uygulama ikonu: yuvarlatılmış kare zemin üzerinde beyaz işaret.
func appIcon(size int, half, radius float64, shadow bool) spec {
	return spec{
		size: size, half: half, radius: radius, shadow: shadow,
		scale: half / 412 * 0.84, stroke: 76, ink: white, alpha: 1,
	}
}

// winSizes, Windows exe ikonunun boyutlarıdır.
var winSizes = []int{16, 24, 32, 48, 64, 256}

// winIcons: gövde tuvali dolduruyor; exe ikonu için birkaç boyut bir arada.
func winIcons() [][]byte {
	var imgs [][]byte
	for _, n := range winSizes {
		sp := appIcon(n, 496, 120, false)
		if n <= 32 {
			sp.stroke = 96 // küçük boyutta çizgi incelmesin
		}
		imgs = append(imgs, pngBytes(render(sp)))
	}
	return imgs
}

// writeWindows, exe'lere gömülen kaynakları verilen sürümle yazar.
func writeWindows(root string, imgs [][]byte, version string) error {
	for _, p := range winPrograms {
		info, err := versionInfo(p, version)
		if err != nil {
			return err
		}
		res := append(iconResources(imgs, winSizes),
			resource{rtVersion, 1, info},
			resource{rtManifest, 1, []byte(manifest)})
		write(filepath.Join(root, "cmd", p.dir, "ikon_windows_amd64.syso"), syso(res))
	}
	return nil
}

func main() {
	version := flag.String("windows", "", "yalnızca Windows kaynaklarını bu sürümle yaz")
	flag.Parse()
	root := "."
	if flag.NArg() > 0 {
		root = flag.Arg(0)
	}
	if *version != "" {
		if err := writeWindows(root, winIcons(), *version); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	at := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }

	// macOS: Apple'ın ızgarası, 1024'lük tuvalde 824'lük gövde ve gölge.
	iconset, err := os.MkdirTemp("", "levi-dpi-*.iconset")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(iconset)
	for _, e := range []struct {
		name string
		size int
	}{
		{"icon_16x16.png", 16}, {"icon_16x16@2x.png", 32},
		{"icon_32x32.png", 32}, {"icon_32x32@2x.png", 64},
		{"icon_128x128.png", 128}, {"icon_128x128@2x.png", 256},
		{"icon_256x256.png", 256}, {"icon_256x256@2x.png", 512},
		{"icon_512x512.png", 512}, {"icon_512x512@2x.png", 1024},
	} {
		data := pngBytes(render(appIcon(e.size, 412, 185, true)))
		if err := os.WriteFile(filepath.Join(iconset, e.name), data, 0o644); err != nil {
			panic(err)
		}
	}
	icns := at("packaging", "levi-dpi.icns")
	if out, err := exec.Command("iconutil", "-c", "icns", "-o", icns, iconset).CombinedOutput(); err != nil {
		fmt.Printf("iconutil çalışmadı (%v): %s\n", err, out)
	} else {
		fmt.Println("yazıldı:", icns)
	}
	write(at("packaging", "icon", "onizleme.png"), pngBytes(render(appIcon(512, 412, 185, true))))

	// Windows exe ikonu. Exe'lere gömülmesi make windows ile olur.
	write(at("packaging", "levi-dpi.ico"), ico(winIcons(), winSizes))

	// Windows sistem tepsisi: açıkken renkli, kapalıyken gri.
	for name, gray := range map[string]bool{"tray-win-on.ico": false, "tray-win-off.ico": true} {
		sp := appIcon(64, 496, 120, false)
		sp.stroke, sp.gray = 96, gray
		write(at("cmd", "levi-dpi-tray", "assets", name), ico([][]byte{pngBytes(render(sp))}, []int{64}))
	}

	// macOS menü çubuğu: yalnızca işaret, siyah; rengi sistem ayarlar.
	// Kapalıyken soluk.
	for name, alpha := range map[string]float64{"tray-mac-on.png": 1, "tray-mac-off.png": 0.42} {
		sp := spec{size: 44, scale: 1.5, stroke: 78, ink: black, alpha: alpha}
		write(at("cmd", "levi-dpi-tray", "assets", name), pngBytes(render(sp)))
	}

	// iOS: saydamlık olmayan tam kare; köşeleri sistem yuvarlar.
	ios := spec{size: 1024, opaque: true, scale: 1.02, stroke: 76, ink: white, alpha: 1}
	set := at("ios", "LeviDPI", "Assets.xcassets", "AppIcon.appiconset")
	write(filepath.Join(set, "icon-1024.png"), pngBytes(render(ios)))
	write(filepath.Join(set, "Contents.json"), []byte(`{
  "images" : [
    {
      "filename" : "icon-1024.png",
      "idiom" : "universal",
      "platform" : "ios",
      "size" : "1024x1024"
    }
  ],
  "info" : { "author" : "xcode", "version" : 1 }
}
`))
	write(at("ios", "LeviDPI", "Assets.xcassets", "Contents.json"), []byte(`{
  "info" : { "author" : "xcode", "version" : 1 }
}
`))
}

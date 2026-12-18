// levi-dpi, sağlayıcının SNI ve DNS tabanlı engellerini aşan yerel bir proxy'dir.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"levi-dpi/core"
	"levi-dpi/desktop"
	"levi-dpi/sysproxy"
)

func main() {
	args := os.Args[1:]
	cmd := "ac"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "ac":
		os.Exit(cmdRun(args, true))
	case "proxy":
		os.Exit(cmdRun(args, false))
	case "kapat":
		os.Exit(cmdOff())
	case "test":
		os.Exit(cmdTest(args))
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `kullanım:
  levi-dpi [ac]          proxy'yi başlat ve sistem proxy ayarını yap (Ctrl-C ile kapat)
  levi-dpi proxy         yalnızca proxy'yi başlat, sistem ayarına dokunma
  levi-dpi kapat         yarıda kalmış bir çalıştırmadan kalan sistem ayarını geri al
  levi-dpi test [site]   hangi yöntemin bu ağda işe yaradığını dene

seçenekler (ac ve proxy için):
  -port N        dinlenecek port (varsayılan 1923)
  -yontem AD     oto (varsayılan) ya da test çıktısındaki bir yöntem adı
  -ag            aynı ağdaki cihazların (telefon vb.) da bağlanmasına izin ver
`)
}

func cmdRun(args []string, system bool) int {
	fs := flag.NewFlagSet("levi-dpi", flag.ExitOnError)
	fs.Usage = usage
	port := fs.Int("port", desktop.DefaultPort, "")
	method := fs.String("yontem", "oto", "")
	lan := fs.Bool("ag", false, "")
	fs.Parse(args)

	logger := log.New(os.Stdout, "", log.Ltime)
	s, err := desktop.Start(desktop.Config{
		Port:     *port,
		Strategy: *method,
		LAN:      *lan,
		System:   system,
		Logf:     logger.Printf,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	logger.Printf("proxy 127.0.0.1:%d üzerinde (HTTP ve SOCKS5)", s.Proxy.Port())
	if *lan {
		for _, ip := range desktop.LANAddrs() {
			logger.Printf("telefondan: Wi-Fi > Proxy > Otomatik > %s", s.PACURL(ip))
		}
	}
	if system {
		logger.Printf("sistem proxy ayarı yapıldı; kapatmak için Ctrl-C")
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	<-sig
	if err := s.Stop(); err != nil {
		fmt.Fprintf(os.Stderr, "sistem proxy ayarı geri alınamadı: %v\n", err)
		return 1
	}
	if system {
		logger.Printf("sistem proxy ayarı geri alındı")
	}
	return 0
}

func cmdOff() int {
	if !sysproxy.Active() {
		fmt.Println("geri alınacak bir ayar yok")
		return 0
	}
	if err := sysproxy.Disable(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("sistem proxy ayarı geri alındı")
	return 0
}

func cmdTest(sites []string) int {
	if len(sites) == 0 {
		sites = []string{"discord.com"}
	}
	r := core.NewResolver(nil)
	code := 1
	for _, site := range sites {
		fmt.Printf("%s\n", site)
		results, err := core.Probe(context.Background(), r, site, core.Strategies)
		if err != nil {
			fmt.Printf("  çözülemedi: %v\n", err)
			continue
		}
		for _, res := range results {
			mark := "✗"
			detail := res.Err
			if res.OK {
				mark = "✓"
				detail = res.Desc
				code = 0
			}
			fmt.Printf("  %s %-11s %6dms  %s\n", mark, res.Strategy, res.Took.Milliseconds(), detail)
		}
	}
	return code
}

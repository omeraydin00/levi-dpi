package core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Proxy, aynı porttan hem SOCKS5 hem HTTP proxy isteklerini karşılar.
type Proxy struct {
	Engine *Engine

	ln        net.Listener
	transport *http.Transport
	wg        sync.WaitGroup
}

// ListenProxy, addr üzerinde dinlemeye başlar.
func ListenProxy(e *Engine, addr string) (*Proxy, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	p := &Proxy{Engine: e, ln: ln}
	p.transport = &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			port, _ := strconv.Atoi(portStr)
			c, err := e.DialHost(ctx, host, port)
			if err != nil {
				return nil, err
			}
			return &httpSplitConn{c}, nil
		},
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		DisableCompression:    true,
	}
	go p.serve()
	return p, nil
}

// Addr, dinlenen adresi döner.
func (p *Proxy) Addr() net.Addr { return p.ln.Addr() }

// Port, dinlenen portu döner.
func (p *Proxy) Port() int { return p.ln.Addr().(*net.TCPAddr).Port }

// Close, dinlemeyi bırakır. Açık bağlantılar kendi kendine biter.
func (p *Proxy) Close() error {
	err := p.ln.Close()
	p.transport.CloseIdleConnections()
	return err
}

func (p *Proxy) serve() {
	for {
		c, err := p.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go p.handle(c)
	}
}

func (p *Proxy) handle(c net.Conn) {
	c.SetReadDeadline(time.Now().Add(30 * time.Second))
	var b [1]byte
	if _, err := io.ReadFull(c, b[:]); err != nil {
		c.Close()
		return
	}
	if b[0] == 0x05 {
		p.socks5(c)
		return
	}
	br := bufio.NewReader(io.MultiReader(bytes.NewReader(b[:]), c))
	p.http(c, br)
}

// ---- SOCKS5 ---------------------------------------------------------------

func (p *Proxy) socks5(c net.Conn) {
	fail := func(code byte) {
		c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0})
		c.Close()
	}
	var n [1]byte
	if _, err := io.ReadFull(c, n[:]); err != nil {
		c.Close()
		return
	}
	methods := make([]byte, n[0])
	if _, err := io.ReadFull(c, methods); err != nil {
		c.Close()
		return
	}
	if !bytes.Contains(methods, []byte{0}) {
		c.Write([]byte{5, 0xff})
		c.Close()
		return
	}
	c.Write([]byte{5, 0})

	var h [4]byte
	if _, err := io.ReadFull(c, h[:]); err != nil || h[0] != 5 {
		c.Close()
		return
	}
	var host string
	switch h[3] {
	case 1:
		var a [4]byte
		if _, err := io.ReadFull(c, a[:]); err != nil {
			c.Close()
			return
		}
		host = net.IP(a[:]).String()
	case 3:
		if _, err := io.ReadFull(c, n[:]); err != nil {
			c.Close()
			return
		}
		name := make([]byte, n[0])
		if _, err := io.ReadFull(c, name); err != nil {
			c.Close()
			return
		}
		host = string(name)
	case 4:
		var a [16]byte
		if _, err := io.ReadFull(c, a[:]); err != nil {
			c.Close()
			return
		}
		host = net.IP(a[:]).String()
	default:
		fail(8)
		return
	}
	var pb [2]byte
	if _, err := io.ReadFull(c, pb[:]); err != nil {
		c.Close()
		return
	}
	port := int(binary.BigEndian.Uint16(pb[:]))
	if h[1] != 1 { // yalnızca CONNECT
		fail(7)
		return
	}
	c.SetReadDeadline(time.Time{})

	redial := func(ctx context.Context) (net.Conn, error) {
		return p.Engine.DialHost(ctx, host, port)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	up, err := redial(ctx)
	cancel()
	if err != nil {
		fail(4)
		return
	}
	if _, err := c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		c.Close()
		up.Close()
		return
	}
	p.Engine.Relay(c, up, redial, host)
}

// ---- HTTP -----------------------------------------------------------------

// bufConn, bufio.Reader'da birikmiş veriyi kaybetmeden okumayı sürdürür.
type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufConn) Read(p []byte) (int, error) { return b.r.Read(p) }

func (b *bufConn) CloseWrite() error {
	if cw, ok := b.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return b.Conn.Close()
}

// httpSplitConn, şifresiz HTTP isteklerini Host başlığından bölerek yollar.
type httpSplitConn struct{ net.Conn }

func (h *httpSplitConn) Write(b []byte) (int, error) {
	if looksLikeHTTP(b) {
		if err := sendHTTP(h.Conn, b); err != nil {
			return 0, err
		}
		return len(b), nil
	}
	return h.Conn.Write(b)
}

var hopHeaders = []string{
	"Proxy-Connection", "Proxy-Authenticate", "Proxy-Authorization",
	"Connection", "Keep-Alive", "TE", "Trailer", "Transfer-Encoding", "Upgrade",
}

func (p *Proxy) http(c net.Conn, br *bufio.Reader) {
	for {
		c.SetReadDeadline(time.Now().Add(90 * time.Second))
		req, err := http.ReadRequest(br)
		if err != nil {
			c.Close()
			return
		}
		c.SetReadDeadline(time.Time{})

		if req.Method == http.MethodConnect {
			p.connect(c, br, req)
			return
		}
		if !req.URL.IsAbs() {
			// Proxy'ye doğrudan gelen istek: PAC dosyası ya da durum.
			if !p.local(c, req) {
				c.Close()
				return
			}
			continue
		}
		if req.URL.Scheme != "http" {
			writeStatus(c, http.StatusBadRequest, "yalnızca http")
			c.Close()
			return
		}

		req.RequestURI = ""
		for _, h := range hopHeaders {
			req.Header.Del(h)
		}
		resp, err := p.transport.RoundTrip(req)
		if err != nil {
			writeStatus(c, http.StatusBadGateway, err.Error())
			c.Close()
			return
		}
		for _, h := range hopHeaders {
			resp.Header.Del(h)
		}
		err = resp.Write(c)
		resp.Body.Close()
		if err != nil || resp.Close || req.Close {
			c.Close()
			return
		}
	}
}

func (p *Proxy) connect(c net.Conn, br *bufio.Reader, req *http.Request) {
	host, portStr, err := net.SplitHostPort(req.Host)
	if err != nil {
		host, portStr = req.Host, "443"
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		writeStatus(c, http.StatusBadRequest, "geçersiz port")
		c.Close()
		return
	}
	host = strings.Trim(host, "[]")
	redial := func(ctx context.Context) (net.Conn, error) {
		return p.Engine.DialHost(ctx, host, port)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	up, err := redial(ctx)
	cancel()
	if err != nil {
		writeStatus(c, http.StatusBadGateway, err.Error())
		c.Close()
		return
	}
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		c.Close()
		up.Close()
		return
	}
	p.Engine.Relay(&bufConn{Conn: c, r: br}, up, redial, host)
}

// local, proxy'nin kendisine gelen istekleri yanıtlar. Bağlantı açık
// kalabilecekse true döner.
func (p *Proxy) local(c net.Conn, req *http.Request) bool {
	io.Copy(io.Discard, req.Body)
	req.Body.Close()
	if !p.localHost(req.Host) {
		// Başka bir adla gelen istek, DNS rebinding ile buraya yönlenmiş bir
		// web sayfası olabilir; açılan sitelerin listesini görmemeli.
		writeStatus(c, http.StatusForbidden, "levi-dpi\n")
		return false
	}
	switch req.URL.Path {
	case "/proxy.pac":
		// PAC'ta proxy adresi, isteğin geldiği adrestir.
		host := req.Host
		if host == "" {
			host = p.ln.Addr().String()
		}
		body := PAC(host)
		fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Type: application/x-ns-proxy-autoconfig\r\nCache-Control: no-store\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	default:
		var sb strings.Builder
		sb.WriteString("levi-dpi çalışıyor\n")
		for _, l := range p.Engine.LearnedList() {
			sb.WriteString(l + "\n")
		}
		body := sb.String()
		fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	}
	return !req.Close
}

// localHost, isteğin proxy'nin kendi adresiyle (127.0.0.1, localhost, ::1
// ya da dinlenen adres) gelip gelmediğini söyler.
func (p *Proxy) localHost(hostport string) bool {
	if hostport == "" {
		return true
	}
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	if a, ok := p.ln.Addr().(*net.TCPAddr); ok {
		if own, ok := netip.AddrFromSlice(a.IP); ok && own.Unmap() == ip.Unmap() {
			return true
		}
	}
	return false
}

func writeStatus(c net.Conn, code int, msg string) {
	fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		code, http.StatusText(code), len(msg), msg)
}

// PAC, yerel adresler dışındaki her şeyi proxy'ye yönlendiren otomatik
// proxy betiğini üretir. Proxy'ye ulaşılamazsa tarayıcı doğrudan bağlanır;
// böylece program kapansa bile internet kesilmez.
func PAC(proxyAddr string) string {
	return `function FindProxyForURL(url, host) {
  if (isPlainHostName(host)) return "DIRECT";
  if (host == "localhost" || shExpMatch(host, "*.local") || shExpMatch(host, "*.lan")) return "DIRECT";
  if (/^(127\.|10\.|192\.168\.|169\.254\.|172\.(1[6-9]|2[0-9]|3[01])\.)/.test(host)) return "DIRECT";
  if (host.indexOf(":") >= 0 && /^\[?(::1|f[cd]|fe80)/i.test(host)) return "DIRECT";
  return "PROXY ` + proxyAddr + `; DIRECT";
}
`
}

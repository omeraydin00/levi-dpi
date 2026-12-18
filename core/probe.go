package core

import (
	"context"
	"crypto/tls"
	"net"
	"sync"
	"time"
)

// ProbeResult, bir yöntemin bir siteye karşı denenmesinin sonucudur.
type ProbeResult struct {
	Strategy string
	Desc     string
	OK       bool
	Took     time.Duration
	Err      string
}

// firstWriteConn, ilk Write çağrısını (ClientHello) yönteme göre yollar.
type firstWriteConn struct {
	net.Conn
	strat Strategy
	once  sync.Once
}

func (c *firstWriteConn) Write(b []byte) (int, error) {
	var err error
	did := false
	c.once.Do(func() {
		did = true
		err = c.strat.send(c.Conn, b)
	})
	if did {
		if err != nil {
			return 0, err
		}
		return len(b), nil
	}
	return c.Conn.Write(b)
}

// Probe, host:443'e her yöntemle gerçek bir TLS el sıkışması dener. Sertifika
// doğrulandığı için sağlayıcının engel sayfası başarı sayılmaz.
func Probe(ctx context.Context, r *Resolver, host string, strategies []Strategy) ([]ProbeResult, error) {
	ips, err := r.LookupIP(ctx, host)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(ips[0].String(), "443")
	var out []ProbeResult
	for _, s := range strategies {
		res := ProbeResult{Strategy: s.Name, Desc: s.Desc}
		start := time.Now()
		err := probeOnce(ctx, addr, host, s)
		res.Took = time.Since(start)
		if err != nil {
			res.Err = err.Error()
		} else {
			res.OK = true
		}
		out = append(out, res)
	}
	return out, nil
}

func probeOnce(ctx context.Context, addr, host string, s Strategy) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	d := net.Dialer{}
	raw, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer raw.Close()
	tc := tls.Client(&firstWriteConn{Conn: raw, strat: s}, &tls.Config{ServerName: host})
	return tc.HandshakeContext(ctx)
}

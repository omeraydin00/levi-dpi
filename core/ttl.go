package core

import (
	"net"

	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// setTTL, bağlantının TTL (IPv6'da hop limit) değerini değiştirir ve eski
// değere döndüren bir fonksiyon verir.
func setTTL(tc *net.TCPConn, ttl int) (restore func(), err error) {
	ra, _ := tc.RemoteAddr().(*net.TCPAddr)
	if ra != nil && ra.IP.To4() == nil {
		c := ipv6.NewConn(tc)
		old, gerr := c.HopLimit()
		if gerr != nil || old <= 0 {
			old = 64
		}
		if err := c.SetHopLimit(ttl); err != nil {
			return nil, err
		}
		return func() { c.SetHopLimit(old) }, nil
	}
	c := ipv4.NewConn(tc)
	old, gerr := c.TTL()
	if gerr != nil || old <= 0 {
		old = 64
	}
	if err := c.SetTTL(ttl); err != nil {
		return nil, err
	}
	return func() { c.SetTTL(old) }, nil
}

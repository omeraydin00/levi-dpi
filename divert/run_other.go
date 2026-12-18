//go:build !windows

package divert

import (
	"errors"

	"levi-dpi/core"
)

// Runner, yalnızca Windows'ta vardır.
type Runner struct{}

// Dial, Windows dışında kullanılmaz; motor kendi dialer'ını kullanır.
var Dial core.DialFunc

// IsAdmin, Windows dışında her zaman false döner.
func IsAdmin() bool { return false }

// Start, Windows dışında desteklenmez.
func Start(*core.Engine, func(string, ...any)) (*Runner, error) {
	return nil, errors.New("derin kip yalnızca Windows'ta var")
}

// Sites, Windows dışında 0'dır.
func (r *Runner) Sites() int { return 0 }

// Stop, Windows dışında bir şey yapmaz.
func (r *Runner) Stop() {}

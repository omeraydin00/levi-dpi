//go:build tools

package mobile

// gomobile bind, bu paketin go.mod'da bulunmasını ister. Bu dosya derlemeye
// girmez; yalnızca `go mod tidy` bağımlılığı silmesin diye duruyor.
import _ "golang.org/x/mobile/bind"

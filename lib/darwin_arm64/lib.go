// Package lib liga a biblioteca nativa do fire-flower para macOS em Apple Silicon. Quem o usa é
// o pacote github.com/evertondays/fire-flower-go, que escolhe a plataforma.
package lib

// #cgo LDFLAGS: -L${SRCDIR} -lfire_flower_ffi -lc++
import "C"

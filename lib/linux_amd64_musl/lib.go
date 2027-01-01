// Package lib liga a biblioteca nativa do fire-flower para Linux x86_64 com musl (Alpine). Quem o usa é
// o pacote github.com/evertondays/fire-flower-go, que escolhe a plataforma.
package lib

// #cgo LDFLAGS: -L${SRCDIR} -lfire_flower_ffi -lstdc++ -lm -ldl -lpthread
import "C"

// Package lib liga a biblioteca nativa do fire-flower para Windows x86_64 (MinGW). Quem o usa é
// o pacote github.com/evertondays/fire-flower-go, que escolhe a plataforma.
package lib

// #cgo LDFLAGS: -L${SRCDIR} -lfire_flower_ffi -lstdc++ -lws2_32 -lbcrypt -luserenv -lntdll -lrpcrt4 -lshlwapi
import "C"

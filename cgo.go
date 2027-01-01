package fireflower

/*
// O cabeçalho fica nesta pasta porque `go mod vendor` só copia pastas com
// código Go. A biblioteca vem do módulo da plataforma: ver link_*.go.
#include "fire_flower.h"
*/
import "C"

import (
	"encoding/binary"
	"fmt"
	"unsafe"
)

// str é uma string do Go como ponteiro e tamanho, sem cópia. Só vale durante a
// chamada.
func str(s string) (*C.uint8_t, C.size_t) {
	if s == "" {
		return nil, 0
	}
	return (*C.uint8_t)(unsafe.StringData(s)), C.size_t(len(s))
}

// ids é um vetor de IDs como ponteiro e tamanho, sem cópia.
func idsPtr(ids []uint64) (*C.uint64_t, C.size_t) {
	return (*C.uint64_t)(unsafe.SliceData(ids)), C.size_t(len(ids))
}

// take copia um buffer da biblioteca para uma string e o libera.
func take(buf C.ff_buf) string {
	if buf.ptr == nil {
		return ""
	}
	s := string(unsafe.Slice((*byte)(buf.ptr), int(buf.len)))
	C.ff_buf_free(buf)
	return s
}

// check traduz o código de uma chamada; num erro, out traz a mensagem.
func check(code C.int32_t, out C.ff_buf) error {
	if code == C.FF_OK {
		return nil
	}
	return &Error{Code: codeName(int32(code)), Message: take(out)}
}

// abiCheck confere que a biblioteca ligada é a que este pacote espera.
func abiCheck() error {
	if v := uint32(C.ff_abi_version()); v != C.FF_ABI_VERSION {
		return &Error{Code: "FF_ABI", Message: fmt.Sprintf(
			"a biblioteca tem a ABI %d e o pacote espera a %d: recompile com `make lib`", v, uint32(C.FF_ABI_VERSION))}
	}
	return nil
}

// payload lê os textos de um ff_buf já copiado: as strings devolvidas são
// pedaços dele, sem outra cópia.
type payload struct{ rest string }

const absent = ^uint32(0)

func (p *payload) more() bool { return p.rest != "" }

func (p *payload) count() uint32 {
	n := binary.NativeEndian.Uint32([]byte(p.rest[:4]))
	p.rest = p.rest[4:]
	return n
}

// next é o próximo texto; "" também para um ausente.
func (p *payload) next() string {
	n := p.count()
	if n == absent {
		return ""
	}
	s := p.rest[:n]
	p.rest = p.rest[n:]
	return s
}

// strings lê os n próximos textos.
func (p *payload) strings(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = p.next()
	}
	return out
}

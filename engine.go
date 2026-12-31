// Package fireflower é o fire-flower para Go: busca full-text embutida, no
// mesmo processo, sem servidor.
//
//	engine, err := fireflower.Open("./indice")
//	if err != nil {
//		return err
//	}
//	defer engine.Close()
//
//	_, err = engine.Index([]fireflower.Doc{{ID: 1, Title: "Planeta Terra", Text: "…"}})
//	top, err := engine.SearchTop("planeta ter*", 10)
//
// Na consulta, palavras se combinam com E, "termo*" casa por prefixo e um
// trecho entre aspas é uma frase. Acentos e maiúsculas não importam.
//
// Um banco tem um só escritor, neste processo ou em outro. Os demais processos
// abrem com OpenReader, que acompanha o que o escritor grava.
package fireflower

/*
#include "fire_flower.h"

// O caminho quente: ver search.go.
#cgo noescape ff_search
#cgo nocallback ff_search
#cgo noescape ff_suggest
#cgo nocallback ff_suggest
*/
import "C"

import (
	"encoding/json"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

// Engine é um banco aberto. Pode ser usado por várias goroutines ao mesmo
// tempo; buscas rodam em paralelo entre si e com a gravação.
type Engine struct {
	// Quem usa o handle segura a leitura; Close, a escrita.
	mu      sync.RWMutex
	handle  *C.ff_engine
	closing atomic.Bool
	cleanup runtime.Cleanup
	// O direito de abrir um lote: quem espera por ele espera no Go, sem
	// prender uma thread do sistema.
	writer chan struct{}
	// O lote aberto, para Close descartar.
	batch atomic.Pointer[Batch]
	// Fecha para terminar a goroutine de OpenReader; nil sem ela.
	stop chan struct{}
	// O erro da última conferência; nil se deu certo.
	refreshErr atomic.Pointer[error]
}

// Open abre o banco da pasta path, criando-o se não existir.
//
// Feche com Close. Um Engine esquecido é fechado quando o GC o coletar, mas até
// lá o banco fica travado para outros escritores.
func Open(path string, opts ...Option) (*Engine, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return openWith(path, o, nil)
}

// openWith abre o banco; stop, se houver, é fechado junto com ele.
func openWith(path string, o options, stop chan struct{}) (*Engine, error) {
	if err := abiCheck(); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(o)
	if err != nil {
		return nil, err
	}
	p, pn := str(path)
	j, jn := str(string(encoded))
	var handle *C.ff_engine
	var out C.ff_buf
	if err := check(C.ff_open(p, pn, j, jn, &handle, &out), out); err != nil {
		return nil, err
	}
	e := &Engine{handle: handle, writer: make(chan struct{}, 1), stop: stop}
	e.cleanup = runtime.AddCleanup(e, func(h *C.ff_engine) {
		if stop != nil {
			close(stop)
		}
		C.ff_close(h)
	}, handle)
	return e, nil
}

// Close espera as chamadas em andamento, descarta um lote aberto e fecha o
// banco. Depois dele, tudo dá ErrClosed. Fechar de novo não faz nada.
func (e *Engine) Close() error {
	if !e.closing.CompareAndSwap(false, true) {
		return nil
	}
	if e.stop != nil {
		close(e.stop)
	}
	// O lote antes da trava: uma compactação em andamento pode estar esperando
	// por ele, e a trava, pela compactação.
	if b := e.batch.Load(); b != nil {
		b.finish(ErrClosed)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cleanup.Stop()
	C.ff_close(e.handle)
	e.handle = nil
	return nil
}

// use trava o handle contra Close durante uma chamada; release o solta.
func (e *Engine) use() (*C.ff_engine, error) {
	e.mu.RLock()
	if e.closing.Load() {
		e.mu.RUnlock()
		return nil, ErrClosed
	}
	return e.handle, nil
}

func (e *Engine) release() { e.mu.RUnlock() }

// Search devolve os IDs de todos os documentos que casam, em ordem crescente,
// sem ranking. Uma palavra frequente traz centenas de KB: num laço, prefira
// SearchInto.
func (e *Engine) Search(query string) ([]uint64, error) {
	var ids []uint64
	err := e.SearchInto(&ids, query)
	return ids, err
}

// SearchInto é Search reaproveitando a memória de found, cujo conteúdo anterior
// é sobrescrito: só aloca quando o resultado não cabe. Num erro, found fica
// vazio.
func (e *Engine) SearchInto(found *[]uint64, query string) error {
	*found = (*found)[:0]
	h, err := e.use()
	if err != nil {
		return err
	}
	defer e.release()
	q, qn := str(query)
	var ids C.ff_ids
	var out C.ff_buf
	if err := check(C.ff_search(h, q, qn, &ids, &out), out); err != nil {
		return err
	}
	if ids.ptr != nil {
		*found = append(*found, unsafe.Slice((*uint64)(ids.ptr), int(ids.len))...)
		C.ff_ids_free(ids)
	}
	return nil
}

// Suggest devolve até limit palavras do índice que começam com prefix, das mais
// curtas para as mais longas.
func (e *Engine) Suggest(prefix string, limit int) ([]string, error) {
	if limit < 0 {
		return nil, &Error{ErrArgument.Code, "limit negativo"}
	}
	h, err := e.use()
	if err != nil {
		return nil, err
	}
	defer e.release()
	p, pn := str(prefix)
	var out C.ff_buf
	if err := check(C.ff_suggest(h, p, pn, C.size_t(limit), &out), out); err != nil {
		return nil, err
	}
	rest := payload{take(out)}
	if !rest.more() {
		return nil, nil
	}
	words := make([]string, 0, min(limit, 16))
	for rest.more() {
		words = append(words, rest.next())
	}
	return words, nil
}

// Labels devolve os rótulos dos documentos, na ordem de ids, com "" para quem
// não tem. É uma leitura em lote só.
func (e *Engine) Labels(ids []uint64) ([]string, error) {
	h, err := e.use()
	if err != nil {
		return nil, err
	}
	defer e.release()
	p, n := idsPtr(ids)
	var out C.ff_buf
	if err := check(C.ff_labels(h, p, n, &out), out); err != nil {
		return nil, err
	}
	texts := payload{take(out)}
	return texts.strings(len(ids)), nil
}

// ExternalIDs devolve os IDs externos dos documentos, na ordem de ids, com ""
// para quem não tem.
func (e *Engine) ExternalIDs(ids []uint64) ([]string, error) {
	h, err := e.use()
	if err != nil {
		return nil, err
	}
	defer e.release()
	p, n := idsPtr(ids)
	var out C.ff_buf
	if err := check(C.ff_external_ids(h, p, n, &out), out); err != nil {
		return nil, err
	}
	texts := payload{take(out)}
	return texts.strings(len(ids)), nil
}

// DocByExternalID devolve o documento dono do ID externo; ok é false se não há.
func (e *Engine) DocByExternalID(externalID string) (id uint64, ok bool, err error) {
	h, err := e.use()
	if err != nil {
		return 0, false, err
	}
	defer e.release()
	x, xn := str(externalID)
	var doc C.uint64_t
	var found C.bool
	var out C.ff_buf
	if err := check(C.ff_doc_by_external_id(h, x, xn, &doc, &found, &out), out); err != nil {
		return 0, false, err
	}
	return uint64(doc), bool(found), nil
}

// Contains diz se o documento está indexado.
func (e *Engine) Contains(id uint64) (bool, error) {
	h, err := e.use()
	if err != nil {
		return false, err
	}
	defer e.release()
	var found C.bool
	var out C.ff_buf
	err = check(C.ff_contains(h, C.uint64_t(id), &found, &out), out)
	return bool(found), err
}

// Stats são os números do índice que o ranking usa.
type Stats struct {
	// Docs é o total de documentos.
	Docs uint64
	// TotalLen é a soma dos tamanhos, em palavras indexadas, e TotalTitleLen,
	// a parte dela que está nos títulos.
	TotalLen, TotalTitleLen uint64
}

// Stats devolve os números do índice.
func (e *Engine) Stats() (Stats, error) {
	h, err := e.use()
	if err != nil {
		return Stats{}, err
	}
	defer e.release()
	var s C.ff_index_stats
	var out C.ff_buf
	if err := check(C.ff_stats(h, &s, &out), out); err != nil {
		return Stats{}, err
	}
	return Stats{uint64(s.doc_count), uint64(s.total_len), uint64(s.total_title_len)}, nil
}

// CompactResult é o que uma compactação limpou.
type CompactResult struct {
	// Purged são as versões antigas de documentos substituídos ou removidos.
	Purged uint64
	// EmptiedWords são as palavras que ficaram sem documento.
	EmptiedWords uint64
}

// Compact junta os pedaços do índice e tira dele as versões antigas dos
// documentos editados. Num índice grande leva minutos; buscas continuam. No fim
// espera um lote aberto terminar: não chame com um aberto na mesma goroutine.
func (e *Engine) Compact() (CompactResult, error) {
	h, err := e.use()
	if err != nil {
		return CompactResult{}, err
	}
	defer e.release()
	var s C.ff_compact_stats
	var out C.ff_buf
	if err := check(C.ff_compact(h, &s, &out), out); err != nil {
		return CompactResult{}, err
	}
	return CompactResult{uint64(s.purged), uint64(s.emptied_words)}, nil
}

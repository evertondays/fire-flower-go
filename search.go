package fireflower

/*
#include "fire_flower.h"

// O caminho quente: sem estas marcas, as variáveis de saída iriam para o heap do
// Go a cada chamada. A função não guarda ponteiros nem chama o Go.
#cgo noescape ff_search_top
#cgo nocallback ff_search_top
*/
import "C"

import "unsafe"

// Hit é um resultado de SearchTop.
type Hit struct {
	ID    uint64
	Score float64
	// Label e ExternalID só vêm com WithLabels e WithExternalIDs; "" também é
	// de quem não tem.
	Label      string
	ExternalID string
}

// Correction é uma palavra da consulta que a busca corrigiu (WithTypos).
type Correction struct {
	From string
	// To são as palavras do índice buscadas no lugar dela.
	To []string
}

// TopHits são os documentos mais relevantes, da maior nota para a menor.
type TopHits struct {
	Hits []Hit
	// Total é quantos documentos casaram, não só os devolvidos.
	Total       uint64
	Corrections []Correction
	// Onde a biblioteca escreve; reaproveitado por SearchTopInto.
	raw []C.ff_hit
}

// SearchOption configura SearchTop.
type SearchOption uint32

// WithLabels traz o rótulo de cada resultado.
func WithLabels() SearchOption { return C.FF_WITH_LABELS }

// WithExternalIDs traz o ID externo de cada resultado.
func WithExternalIDs() SearchOption { return C.FF_WITH_EXTERNAL_IDS }

// Acima disso, k é conferido contra o tamanho do índice antes de alocar.
const largeK = 4096

// SearchTop devolve os k documentos mais relevantes para a consulta (BM25).
func (e *Engine) SearchTop(query string, k int, opts ...SearchOption) (TopHits, error) {
	var top TopHits
	err := e.SearchTopInto(&top, query, k, opts...)
	return top, err
}

// SearchTopInto é SearchTop reaproveitando a memória de top: a partir da
// segunda busca, sem rótulos nem IDs externos, não aloca. O conteúdo anterior de
// top.Hits é sobrescrito. Num erro, top fica vazio.
func (e *Engine) SearchTopInto(top *TopHits, query string, k int, opts ...SearchOption) error {
	top.Hits, top.Total, top.Corrections = top.Hits[:0], 0, nil
	if k < 0 {
		return &Error{ErrArgument.Code, "k negativo"}
	}
	if k > largeK {
		// Uma visão só do tamanho: um documento que entre no meio pode ficar
		// de fora, como se a busca tivesse rodado antes dele.
		stats, err := e.Stats()
		if err != nil {
			return err
		}
		k = int(min(uint64(k), max(stats.Docs, largeK)))
	}
	var flags SearchOption
	for _, opt := range opts {
		flags |= opt
	}
	if cap(top.raw) < k {
		top.raw = make([]C.ff_hit, k)
	}
	raw := top.raw[:k]

	h, err := e.use()
	if err != nil {
		return err
	}
	defer e.release()
	q, qn := str(query)
	var found C.ff_top
	var out C.ff_buf
	code := C.ff_search_top(h, q, qn, C.size_t(k), C.uint32_t(flags), unsafe.SliceData(raw), &found, &out)
	if err := check(code, out); err != nil {
		return err
	}
	raw = raw[:int(found.len)]
	if cap(top.Hits) < len(raw) {
		top.Hits = make([]Hit, 0, len(raw))
	}
	top.Total = uint64(found.total)
	for _, r := range raw {
		top.Hits = append(top.Hits, Hit{ID: uint64(r.id), Score: float64(r.score)})
	}
	if out.ptr != nil {
		top.extras(payload{take(out)}, flags)
	}
	return nil
}

// extras lê o que ff_search_top manda além das notas, na ordem dela.
func (top *TopHits) extras(p payload, flags SearchOption) {
	if flags&C.FF_WITH_LABELS != 0 {
		for i := range top.Hits {
			top.Hits[i].Label = p.next()
		}
	}
	if flags&C.FF_WITH_EXTERNAL_IDS != 0 {
		for i := range top.Hits {
			top.Hits[i].ExternalID = p.next()
		}
	}
	for p.more() {
		from := p.next()
		top.Corrections = append(top.Corrections, Correction{from, p.strings(int(p.count()))})
	}
}

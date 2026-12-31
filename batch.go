package fireflower

/*
#include "fire_flower.h"

// O caminho quente: sem estas marcas, as variáveis de saída iriam para o heap do
// Go a cada chamada. A função não guarda ponteiros nem chama o Go.
#cgo noescape ff_batch_add
#cgo nocallback ff_batch_add
*/
import "C"

import (
	"runtime"
	"sync"
	"time"
)

// Doc é um documento para indexar. O Text só alimenta o índice: ele não volta
// nas buscas, então guarde o original em outro lugar.
type Doc struct {
	// ID vai de 1 a 2^40 − 1. Um que já existe é substituído. Zero é "sem ID", e
	// aí ExternalID é obrigatório. (O documento 0, que outras linguagens
	// podem criar, é achado e removido daqui, mas não gravado.)
	ID uint64
	// ExternalID é a chave do seu sistema (link, UUID…), única no banco, até
	// 512 bytes. Sem ID, substitui o documento dono dela ou cria um novo.
	ExternalID string
	// Title pesa mais que Text no ranking.
	Title string
	Text  string
	// Label volta com os resultados (o caminho de um arquivo, por exemplo).
	Label string
}

// IndexResult é o que um commit gravou.
type IndexResult struct {
	// Docs são os adicionados ou substituídos; Replaced, só os substituídos.
	Docs, Replaced, Deleted uint64
	Duration                time.Duration
}

// Index adiciona ou substitui os documentos num lote só: ou todos entram, ou
// nenhum. Espera um lote aberto terminar, então não chame com um aberto na mesma
// goroutine. O lote fica na memória: para cargas grandes, divida em chamadas de
// uns 10 mil documentos.
func (e *Engine) Index(docs []Doc) (IndexResult, error) {
	b, err := e.Batch()
	if err != nil {
		return IndexResult{}, err
	}
	defer b.Discard()
	for i := range docs {
		if _, err := b.Add(docs[i]); err != nil {
			return IndexResult{}, err
		}
	}
	return b.Commit()
}

// Delete remove os documentos num lote só. Um ID que não existe é ignorado.
// Espera um lote aberto, como Index.
func (e *Engine) Delete(ids ...uint64) (IndexResult, error) {
	b, err := e.Batch()
	if err != nil {
		return IndexResult{}, err
	}
	defer b.Discard()
	for _, id := range ids {
		if err := b.Delete(id); err != nil {
			return IndexResult{}, err
		}
	}
	return b.Commit()
}

// Batch é um lote aberto: junta mudanças na memória e grava tudo de uma vez em
// Commit. Só um existe por vez em cada banco. No mesmo lote, a última operação
// de cada documento vence.
//
//	batch, err := engine.Batch()
//	if err != nil {
//		return err
//	}
//	defer batch.Discard() // não faz nada depois do Commit
type Batch struct {
	engine  *Engine
	mu      sync.Mutex
	handle  *C.ff_batch
	cleanup runtime.Cleanup
	// Por que o lote não aceita mais nada.
	done error
}

// Batch abre um lote, esperando o que estiver aberto terminar.
func (e *Engine) Batch() (*Batch, error) {
	e.writer <- struct{}{}
	return e.begin(true)
}

// TryBatch abre um lote, ou dá ErrBusy na hora se outro estiver aberto.
func (e *Engine) TryBatch() (*Batch, error) {
	select {
	case e.writer <- struct{}{}:
		return e.begin(false)
	default:
		return nil, ErrBusy
	}
}

// begin abre o lote de quem já tem o direito de gravar, e o devolve se falhar.
// wait só importa contra o fim de uma compactação, que também usa o escritor.
func (e *Engine) begin(wait bool) (*Batch, error) {
	b, err := e.beginNative(wait)
	if err != nil {
		<-e.writer
		return nil, err
	}
	// Close marca closing e depois procura o lote; aqui é na ordem inversa.
	// Um dos dois sempre vê o outro.
	e.batch.Store(b)
	if e.closing.Load() {
		b.finish(ErrClosed)
		return nil, ErrClosed
	}
	return b, nil
}

func (e *Engine) beginNative(wait bool) (*Batch, error) {
	h, err := e.use()
	if err != nil {
		return nil, err
	}
	defer e.release()
	var handle *C.ff_batch
	var out C.ff_buf
	if err := check(C.ff_batch_begin(h, C.bool(wait), &handle, &out), out); err != nil {
		return nil, err
	}
	b := &Batch{engine: e, handle: handle}
	b.cleanup = runtime.AddCleanup(b, func(h *C.ff_batch) { C.ff_batch_free(h) }, handle)
	return b, nil
}

// Add adiciona ou substitui um documento e devolve o ID dele, que só é novidade
// num Doc sem ID. Um erro não deixa nada desse documento no lote, e o lote
// continua valendo.
func (b *Batch) Add(doc Doc) (uint64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done != nil {
		return 0, b.done
	}
	if doc.ID == 0 && doc.ExternalID == "" {
		return 0, &Error{ErrArgument.Code, "o documento precisa de um ID (a partir de 1) ou de um ExternalID"}
	}
	id := C.uint64_t(doc.ID)
	title, titleLen := str(doc.Title)
	text, textLen := str(doc.Text)
	label, labelLen := str(doc.Label)
	external, externalLen := str(doc.ExternalID)
	var out C.ff_buf
	code := C.ff_batch_add(b.handle, C.bool(doc.ID != 0), &id, title, titleLen, text, textLen,
		label, labelLen, external, externalLen, &out)
	if err := b.check(code, out); err != nil {
		return 0, err
	}
	return uint64(id), nil
}

// Delete remove o documento no commit. Um ID que não existe não faz nada.
func (b *Batch) Delete(id uint64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done != nil {
		return b.done
	}
	var out C.ff_buf
	return b.check(C.ff_batch_delete(b.handle, C.uint64_t(id), &out), out)
}

// DeleteExternal remove o documento dono do ID externo e diz se havia um.
func (b *Batch) DeleteExternal(externalID string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done != nil {
		return false, b.done
	}
	x, xn := str(externalID)
	var found C.bool
	var out C.ff_buf
	err := b.check(C.ff_batch_delete_external(b.handle, x, xn, &found, &out), out)
	return bool(found), err
}

// Commit grava o lote atomicamente e o termina, mesmo se der erro.
func (b *Batch) Commit() (IndexResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done != nil {
		return IndexResult{}, b.done
	}
	var s C.ff_commit_stats
	var out C.ff_buf
	err := check(C.ff_batch_commit(b.handle, &s, &out), out)
	b.end(ErrBatchDone)
	if err != nil {
		return IndexResult{}, err
	}
	return IndexResult{
		Docs:     uint64(s.docs),
		Replaced: uint64(s.replaced),
		Deleted:  uint64(s.deleted),
		Duration: time.Duration(float64(s.seconds) * float64(time.Second)),
	}, nil
}

// check é o check das operações do lote. Um pânico pode ter deixado o lote pela
// metade: ele é descartado, para não ser gravado assim. Com b.mu.
func (b *Batch) check(code C.int32_t, out C.ff_buf) error {
	err := check(code, out)
	if code == C.FF_PANIC {
		C.ff_batch_free(b.handle)
		b.end(err)
	}
	return err
}

// Discard termina o lote sem gravar nada. Depois de Commit, não faz nada.
func (b *Batch) Discard() { b.finish(ErrBatchDone) }

// finish descarta o lote, se ainda estiver aberto; reason é o erro de quem o
// usar depois.
func (b *Batch) finish(reason error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done != nil {
		return
	}
	C.ff_batch_free(b.handle)
	b.end(reason)
}

// end marca o lote, já liberado do lado do Rust, como terminado e devolve o
// direito de gravar. Com b.mu.
func (b *Batch) end(reason error) {
	b.cleanup.Stop()
	b.handle, b.done = nil, reason
	b.engine.batch.Store(nil)
	<-b.engine.writer
}

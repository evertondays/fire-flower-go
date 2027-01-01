package fireflower

// #include "fire_flower.h"
import "C"

import (
	"errors"
	"time"
	"weak"
)

// OpenReader abre só para leitura um banco que outro processo grava, e o
// acompanha: a cada interval, uma goroutine confere se houve gravação e, se
// houve, reabre. As buscas não esperam: seguem no estado anterior até o novo
// estar pronto, e cada uma vê um momento só do banco, sem commits pela metade.
//
//	reader, err := fireflower.OpenReader("./indice", time.Second)
//	if err != nil {
//		return err
//	}
//	defer reader.Close()
//
// Conferir é listar a pasta; reabrir repete o log de gravações, a uns 12 ms por
// MB (ver WithMaxWALBytes, para quem grava). interval conta do fim de uma
// conferência ao começo da outra.
//
// O banco precisa existir. Gravar dá ErrReadOnly. Se uma conferência falha, as
// buscas continuam no último estado lido e a próxima tenta de novo: veja
// RefreshError.
func OpenReader(path string, interval time.Duration, opts ...Option) (*Engine, error) {
	if interval <= 0 {
		return nil, &Error{ErrArgument.Code, "o intervalo precisa ser maior que zero"}
	}
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	o.ReadOnly = true
	stop := make(chan struct{})
	e, err := openWith(path, o, stop)
	if err != nil {
		return nil, err
	}
	// A goroutine não segura o Engine: um esquecido ainda é coletado.
	go follow(weak.Make(e), interval, stop)
	return e, nil
}

// follow confere o banco até o Engine fechar ou ser coletado.
func follow(ref weak.Pointer[Engine], interval time.Duration, stop <-chan struct{}) {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-timer.C:
		}
		if !refreshRef(ref) {
			return
		}
		timer.Reset(interval)
	}
}

// refreshRef é uma função à parte para a referência forte acabar com ela.
func refreshRef(ref weak.Pointer[Engine]) bool {
	e := ref.Value()
	if e == nil {
		return false
	}
	_, err := e.Refresh() // o erro fica em RefreshError
	return !errors.Is(err, ErrClosed)
}

// Refresh confere agora se outro processo gravou e, se gravou, reabre; changed
// diz se reabriu. Quando volta, as buscas novas já veem tudo o que foi gravado
// antes da chamada. Serve a OpenReader, para não esperar o intervalo, e a
// WithReadOnly. Num banco aberto para escrita não faz nada: ele já vê tudo.
//
// Num erro, o último estado lido continua valendo.
func (e *Engine) Refresh() (changed bool, err error) {
	h, err := e.use()
	if err != nil {
		return false, err
	}
	defer e.release()
	var reopened C.bool
	var out C.ff_buf
	if err := check(C.ff_refresh(h, &reopened, &out), out); err != nil {
		e.refreshErr.Store(&err)
		return false, err
	}
	e.refreshErr.Store(nil)
	return bool(reopened), nil
}

// RefreshError é o erro da última conferência, ou nil se ela deu certo. Com um
// erro, as buscas de um OpenReader respondem com um estado antigo: é o que uma
// verificação de saúde do serviço deve olhar. Um erro isolado é normal enquanto
// quem grava compacta sem parar; um que continua, não.
func (e *Engine) RefreshError() error {
	if err := e.refreshErr.Load(); err != nil {
		return *err
	}
	return nil
}

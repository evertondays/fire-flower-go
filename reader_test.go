package fireflower

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Um intervalo que não chega durante o teste: só Refresh confere.
const never = time.Hour

func openReader(t testing.TB, path string, interval time.Duration) *Engine {
	t.Helper()
	r, err := OpenReader(path, interval)
	must(t, err)
	t.Cleanup(func() { must(t, r.Close()) })
	return r
}

// waitFor espera cond, que alguém em segundo plano torna verdadeira.
func waitFor(t testing.TB, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("não aconteceu: %s", what)
		}
	}
}

func refresh(t testing.TB, e *Engine, want bool) {
	t.Helper()
	changed, err := e.Refresh()
	must(t, err)
	if changed != want {
		t.Fatalf("Refresh = %v, esperava %v", changed, want)
	}
}

func searchIs(t *testing.T, e *Engine, query string, want ...uint64) {
	t.Helper()
	ids, err := e.Search(query)
	must(t, err)
	equal(t, query, ids, want)
}

func TestRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	w, err := Open(path)
	must(t, err)
	defer w.Close()
	_, err = w.Index([]Doc{{ID: 1, Text: "mar"}})
	must(t, err)

	readOnly, err := Open(path, WithReadOnly())
	must(t, err)
	defer readOnly.Close()
	for name, r := range map[string]*Engine{"OpenReader": openReader(t, path, never), "WithReadOnly": readOnly} {
		t.Run(name, func(t *testing.T) {
			_, err := w.Index([]Doc{{ID: 1, Text: "mar"}})
			must(t, err)
			refresh(t, r, true)
			refresh(t, r, false)
			_, err = w.Index([]Doc{{ID: 2, Text: "mar"}})
			must(t, err)
			searchIs(t, r, "mar", 1)
			refresh(t, r, true)
			searchIs(t, r, "mar", 1, 2)
			_, err = w.Delete(2)
			must(t, err)
			_, err = w.Compact()
			must(t, err)
			refresh(t, r, true)
			searchIs(t, r, "mar", 1)

			_, err = r.Index([]Doc{{ID: 3, Text: "x"}})
			wantErr(t, err, ErrReadOnly)
			_, err = r.Compact()
			wantErr(t, err, ErrReadOnly)
		})
	}
	// Quem grava já vê tudo.
	refresh(t, w, false)
}

func TestReaderFollowsByItself(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	w, err := Open(path)
	must(t, err)
	defer w.Close()
	r := openReader(t, path, 10*time.Millisecond)
	for id := uint64(1); id <= 3; id++ {
		_, err = w.Index([]Doc{{ID: id, Text: "mar"}})
		must(t, err)
		waitFor(t, "o leitor ver o documento", func() bool {
			ok, err := r.Contains(id)
			must(t, err)
			return ok
		})
	}
}

func TestOpenReaderArguments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	for _, interval := range []time.Duration{0, -time.Second} {
		_, err := OpenReader(path, interval)
		wantErr(t, err, ErrArgument)
	}
	_, err := OpenReader(path, time.Second)
	wantErr(t, err, ErrOpen)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("o leitor criou a pasta: %v", err)
	}
}

// Uma conferência que falha não derruba o leitor, e ele se recupera sozinho.
func TestReaderSurvivesFailedRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	w, err := Open(path)
	must(t, err)
	_, err = w.Index([]Doc{{ID: 1, Text: "mar"}})
	must(t, err)
	must(t, w.Close())
	r := openReader(t, path, 10*time.Millisecond)
	must(t, r.RefreshError())

	must(t, os.Rename(path, path+".fora"))
	waitFor(t, "o erro aparecer", func() bool { return r.RefreshError() != nil })
	_, err = r.Refresh()
	wantErr(t, err, ErrOpen)
	wantErr(t, r.RefreshError(), ErrOpen)
	searchIs(t, r, "mar", 1)

	must(t, os.Rename(path+".fora", path))
	waitFor(t, "o erro sumir", func() bool { return r.RefreshError() == nil })
	w, err = Open(path)
	must(t, err)
	defer w.Close()
	_, err = w.Index([]Doc{{ID: 2, Text: "mar"}})
	must(t, err)
	_, err = r.Refresh()
	must(t, err)
	searchIs(t, r, "mar", 1, 2)
}

// followers conta as goroutines de OpenReader.
func followers() int {
	buf := make([]byte, 1<<20)
	return strings.Count(string(buf[:runtime.Stack(buf, true)]), "fire-flower-go.follow(")
}

// Nem um leitor fechado nem um esquecido deixam a goroutine para trás.
func TestReaderGoroutineEnds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	w, err := Open(path)
	must(t, err)
	must(t, w.Close())
	r, err := OpenReader(path, never)
	must(t, err)
	waitFor(t, "a goroutine começar", func() bool { return followers() == 1 })
	must(t, r.Close())
	must(t, r.Close())
	waitFor(t, "a goroutine do fechado terminar", func() bool { return followers() == 0 })
	_, err = r.Refresh()
	wantErr(t, err, ErrClosed)

	func() {
		_, err := OpenReader(path, never)
		must(t, err)
		_, err = OpenReader(path, time.Millisecond)
		must(t, err)
	}()
	waitFor(t, "a goroutine do esquecido terminar", func() bool { runtime.GC(); return followers() == 0 })
}

// 100 goroutines buscando, outras pedindo Refresh, um escritor gravando, e um
// Close no meio: tudo termina, com resultado ou ErrClosed.
func TestReaderConcurrentUseAndClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	w, err := Open(path)
	must(t, err)
	defer w.Close()
	_, err = w.Index([]Doc{{ID: 1, Text: "mar", Label: "a"}})
	must(t, err)
	r, err := OpenReader(path, time.Millisecond)
	must(t, err)

	var wg sync.WaitGroup
	var reopened atomic.Int64
	loop := func(f func(i int) error) {
		wg.Go(func() {
			for i := 0; ; i++ {
				if err := f(i); errors.Is(err, ErrClosed) {
					return
				} else if err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	for range 100 {
		var top TopHits
		loop(func(int) error {
			err := r.SearchTopInto(&top, "mar", 10, WithLabels())
			if err == nil && (len(top.Hits) == 0 || top.Hits[len(top.Hits)-1].ID == 0) {
				return fmt.Errorf("resultado errado: %+v", top)
			}
			return err
		})
	}
	for range 3 {
		loop(func(int) error {
			changed, err := r.Refresh()
			if changed {
				reopened.Add(1)
			}
			return err
		})
	}
	loop(func(i int) error {
		if r.closing.Load() {
			return ErrClosed
		}
		_, err := w.Index([]Doc{{ID: uint64(2 + i%1000), Text: "mar " + fmt.Sprint(i)}})
		return err
	})
	time.Sleep(500 * time.Millisecond)
	// Com a máquina cheia, o escritor pode demorar a ganhar a vez.
	waitFor(t, "uma reabertura no meio das buscas", func() bool { return reopened.Load() > 0 })
	must(t, r.Close())
	wg.Wait()
}

const (
	childDB      = "FF_TEST_WRITER_DB"
	childCommits = 300
)

// O escritor em outro processo: o próprio binário de teste, chamado de novo só
// com este teste e FF_TEST_WRITER_DB.
func TestWriterProcess(t *testing.T) {
	path := os.Getenv(childDB)
	if path == "" {
		t.Skip("só roda como filho de TestReaderFollowsAnotherProcess")
	}
	e, err := Open(path, WithMaxWALBytes(1<<20))
	must(t, err)
	defer e.Close()
	for i := uint64(1); i <= childCommits; i++ {
		// O commit i deixa 1 + 2i documentos com "comum", e o rótulo do
		// documento 1 diz i: um leitor pode conferir um pelo outro.
		_, err := e.Index([]Doc{
			{ID: 1, Title: "alfa", Text: "comum", Label: strconv.FormatUint(i, 10)},
			{ID: 2 * i, Text: "beta comum"},
			{ID: 2*i + 1, Text: "gama comum"},
		})
		must(t, err)
		// Apaga logs, arquivos e versões antigas com leitores abrindo.
		if i%3 == 0 {
			_, err := e.Compact()
			must(t, err)
		}
		// Rajadas: uma abertura pode não achar brecha entre compactações sem
		// pausa, e numa máquina rápida tudo acabaria antes da primeira.
		if i%30 == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// Com outro processo gravando e compactando, cada busca vê um commit inteiro, e
// ninguém volta no tempo.
func TestReaderFollowsAnotherProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	w, err := Open(path)
	must(t, err)
	_, err = w.Index([]Doc{{ID: 1, Title: "alfa", Text: "comum", Label: "0"}})
	must(t, err)
	must(t, w.Close())
	r := openReader(t, path, time.Millisecond)

	exe, err := os.Executable()
	must(t, err)
	child := exec.Command(exe, "-test.run=^TestWriterProcess$", "-test.count=1")
	child.Env = append(os.Environ(), childDB+"="+path)
	var written sync.WaitGroup
	var childErr error
	done := make(chan struct{})
	written.Go(func() {
		out, err := child.CombinedOutput()
		if err != nil {
			childErr = fmt.Errorf("%w: %s", err, out)
		}
		close(done)
	})

	var wg sync.WaitGroup
	var states atomic.Int64
	// Buscas sem pausa em todos os núcleos deixariam quem grava e quem reabre sem
	// CPU: numa máquina pequena, nenhuma abertura cabe entre duas compactações.
	readers := max(1, min(8, runtime.NumCPU()-2))
	for range readers {
		wg.Go(func() {
			var top TopHits
			last := uint64(0)
			for {
				select {
				case <-done:
					return
				default:
				}
				if err := r.SearchTopInto(&top, "comum", 2*childCommits+1, WithLabels()); err != nil {
					t.Error(err)
					return
				}
				commit := uint64(0)
				for _, h := range top.Hits {
					if h.ID == 1 {
						n, err := strconv.ParseUint(h.Label, 10, 64)
						if err != nil {
							t.Errorf("rótulo %q", h.Label)
							return
						}
						commit = n
					}
				}
				if top.Total != 1+2*commit || uint64(len(top.Hits)) != top.Total {
					t.Errorf("um commit pela metade: %d documentos no commit %d", top.Total, commit)
					return
				}
				if commit < last {
					t.Errorf("voltou no tempo: do commit %d para o %d", last, commit)
					return
				}
				if commit > last {
					states.Add(1)
				}
				last = commit
			}
		})
	}
	wg.Wait()
	written.Wait()
	must(t, childErr)
	_, err = r.Refresh()
	must(t, err)
	must(t, r.RefreshError())
	stats, err := r.Stats()
	must(t, err)
	if stats.Docs != 1+2*childCommits {
		t.Errorf("no fim: %+v", stats)
	}
	if states.Load() < int64(2*readers) {
		t.Errorf("os leitores viram só %d mudanças", states.Load())
	}
	t.Logf("%d mudanças vistas por %d leitores", states.Load(), readers)
}

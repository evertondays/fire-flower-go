package fireflower

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantErr(t testing.TB, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("veio %v, esperava %v", err, want)
	}
}

func open(t testing.TB, opts ...Option) *Engine {
	t.Helper()
	e, err := Open(filepath.Join(t.TempDir(), "indice"), opts...)
	must(t, err)
	t.Cleanup(func() { must(t, e.Close()) })
	return e
}

func TestIndexResultAndStats(t *testing.T) {
	e := open(t)
	res, err := e.Index([]Doc{{ID: 1, Title: "Terra", Text: "planeta azul"}, {ID: 2, Text: "planeta vermelho"}})
	must(t, err)
	if res.Docs != 2 || res.Replaced != 0 || res.Duration <= 0 {
		t.Errorf("primeiro lote: %+v", res)
	}
	res, err = e.Index([]Doc{{ID: 1, Text: "lua"}})
	must(t, err)
	if res.Docs != 1 || res.Replaced != 1 {
		t.Errorf("substituição: %+v", res)
	}
	stats, err := e.Stats()
	must(t, err)
	if stats != (Stats{Docs: 2, TotalLen: 3}) {
		t.Errorf("stats: %+v", stats)
	}
	res, err = e.Delete(1, 99)
	must(t, err)
	if res.Deleted != 1 {
		t.Errorf("remoção: %+v", res)
	}
	for id, want := range map[uint64]bool{1: false, 2: true} {
		got, err := e.Contains(id)
		must(t, err)
		if got != want {
			t.Errorf("Contains(%d) = %v", id, got)
		}
	}
	compacted, err := e.Compact()
	must(t, err)
	if compacted.Purged != 2 || compacted.EmptiedWords == 0 {
		t.Errorf("compactação: %+v", compacted)
	}
}

func TestLabelsAndExternalIDs(t *testing.T) {
	e := open(t)
	link := "https://exemplo.com/ação"
	_, err := e.Index([]Doc{
		{ID: 7, Text: "mar", Label: "mar.md"},
		{ExternalID: link, Title: "Mar", Text: "mar azul"},
		{ID: 9, ExternalID: "nove", Text: "mar"},
		{ID: 10, Text: "mar"},
	})
	must(t, err)

	top, err := e.SearchTop("mar", 10, WithLabels(), WithExternalIDs())
	must(t, err)
	got := map[uint64][2]string{}
	for _, h := range top.Hits {
		got[h.ID] = [2]string{h.Label, h.ExternalID}
		if h.Score <= 0 {
			t.Errorf("nota %v", h.Score)
		}
	}
	id, ok, err := e.DocByExternalID(link)
	must(t, err)
	if !ok || top.Hits[0].ID != id {
		t.Errorf("DocByExternalID = %d, %v; primeiro resultado %d", id, ok, top.Hits[0].ID)
	}
	want := map[uint64][2]string{7: {"mar.md", ""}, id: {"", link}, 9: {"", "nove"}, 10: {"", ""}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("veio %v, esperava %v", got, want)
	}
	// Só um dos dois: a ordem do que a biblioteca manda não pode se misturar.
	top, err = e.SearchTop("mar", 10, WithExternalIDs())
	must(t, err)
	if top.Hits[0].ExternalID != link || top.Hits[0].Label != "" {
		t.Errorf("só IDs externos: %+v", top.Hits[0])
	}

	labels, err := e.Labels([]uint64{7, 10, 12345})
	must(t, err)
	equal(t, "Labels", labels, []string{"mar.md", "", ""})
	external, err := e.ExternalIDs([]uint64{9, 7})
	must(t, err)
	equal(t, "ExternalIDs", external, []string{"nove", ""})
	labels, err = e.Labels(nil)
	must(t, err)
	equal(t, "Labels vazio", labels, nil)

	// O mesmo ID externo substitui o mesmo documento.
	_, err = e.Index([]Doc{{ExternalID: link, Text: "rio"}})
	must(t, err)
	ids, err := e.Search("rio")
	must(t, err)
	equal(t, "substituído pelo ID externo", ids, []uint64{id})

	_, ok, err = e.DocByExternalID("nada")
	must(t, err)
	if ok {
		t.Error("ID externo que não existe")
	}
}

func TestIndexIsAllOrNothing(t *testing.T) {
	e := open(t)
	_, err := e.Index([]Doc{{ID: 1, ExternalID: "x", Text: "um"}})
	must(t, err)
	_, err = e.Index([]Doc{{ID: 2, Text: "dois"}, {ID: 3, ExternalID: "x", Text: "tres"}})
	wantErr(t, err, ErrDuplicate)
	ids, err := e.Search("dois")
	must(t, err)
	equal(t, "lote que falhou", ids, nil)
	// E o escritor ficou livre.
	_, err = e.Index([]Doc{{ID: 2, Text: "dois"}})
	must(t, err)
}

func TestBatch(t *testing.T) {
	e := open(t)
	_, err := e.Index([]Doc{{ID: 1, ExternalID: "um", Text: "velho"}, {ID: 2, Text: "velho"}})
	must(t, err)

	b, err := e.TryBatch()
	must(t, err)
	_, err = e.TryBatch()
	wantErr(t, err, ErrBusy)

	id, err := b.Add(Doc{ExternalID: "novo", Text: "novo"})
	must(t, err)
	if id != 3 {
		t.Errorf("ID automático %d", id)
	}
	// Um documento recusado não entra nem estraga o lote.
	_, err = b.Add(Doc{ID: 50, ExternalID: "um", Text: "recusado"})
	wantErr(t, err, ErrDuplicate)
	found, err := b.DeleteExternal("um")
	must(t, err)
	if !found {
		t.Error("DeleteExternal não achou")
	}
	found, err = b.DeleteExternal("nada")
	must(t, err)
	if found {
		t.Error("DeleteExternal achou o que não existe")
	}
	must(t, b.Delete(2))

	ids, err := e.Search("novo")
	must(t, err)
	equal(t, "antes do commit", ids, nil)
	res, err := b.Commit()
	must(t, err)
	if res.Docs != 1 || res.Deleted != 2 {
		t.Errorf("commit: %+v", res)
	}
	for query, want := range map[string][]uint64{"novo": {3}, "velho": nil, "recusado": nil} {
		ids, err := e.Search(query)
		must(t, err)
		equal(t, query, ids, want)
	}

	_, err = b.Commit()
	wantErr(t, err, ErrBatchDone)
	_, err = b.Add(Doc{ID: 1, Text: "x"})
	wantErr(t, err, ErrBatchDone)
	b.Discard()

	b, err = e.Batch()
	must(t, err)
	_, err = b.Add(Doc{ID: 9, Text: "descartado"})
	must(t, err)
	b.Discard()
	ids, err = e.Search("descartado")
	must(t, err)
	equal(t, "lote descartado", ids, nil)
}

func TestArguments(t *testing.T) {
	e := open(t)
	for name, doc := range map[string]Doc{
		"sem ID":              {Text: "x"},
		"texto não UTF-8":     {ID: 1, Text: "a\xff"},
		"título não UTF-8":    {ID: 1, Title: "a\xff"},
		"rótulo não UTF-8":    {ID: 1, Label: "a\xff"},
		"ID externo inválido": {ExternalID: "a\xff"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.Index([]Doc{doc})
			wantErr(t, err, ErrArgument)
		})
	}
	_, err := e.Index([]Doc{{ID: 1 << 40, Text: "x"}})
	wantErr(t, err, ErrConfig)
	_, err = e.Index([]Doc{{ExternalID: strings.Repeat("x", 513), Text: "x"}})
	wantErr(t, err, ErrInvalidID)
	_, err = e.SearchTop("x", -1)
	wantErr(t, err, ErrArgument)
	_, err = e.Suggest("x", -1)
	wantErr(t, err, ErrArgument)
	_, err = e.Search("\xff")
	wantErr(t, err, ErrArgument)
	_, err = Open(t.TempDir(), WithLanguages("xx"))
	wantErr(t, err, ErrArgument)
	_, err = e.SearchTop("x", 1<<40)
	must(t, err)
}

func TestReopenAndConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	_, err := Open(path, WithCreateIfMissing(false))
	wantErr(t, err, ErrOpen)
	_, err = Open(path, WithReadOnly())
	wantErr(t, err, ErrOpen)

	e, err := Open(path, WithLanguages("pt"), WithPositions(false), WithBlockCache(8<<20))
	must(t, err)
	_, err = e.Index([]Doc{{ID: 1, Text: "papel de parede"}})
	must(t, err)
	_, err = e.Search(`"papel de parede"`)
	wantErr(t, err, ErrConfig)

	// Outro escritor não entra; um leitor, sim.
	_, err = Open(path)
	wantErr(t, err, ErrOpen)
	r, err := Open(path, WithReadOnly())
	must(t, err)
	ids, err := r.Search("papel")
	must(t, err)
	equal(t, "leitor", ids, []uint64{1})
	_, err = r.Index([]Doc{{ID: 2, Text: "x"}})
	wantErr(t, err, ErrReadOnly)
	_, err = r.Compact()
	wantErr(t, err, ErrReadOnly)
	must(t, r.Close())
	must(t, e.Close())

	_, err = Open(path, WithLanguages("en"))
	wantErr(t, err, ErrConfig)
	e, err = Open(path)
	must(t, err)
	ids, err = e.Search("parede")
	must(t, err)
	equal(t, "reaberto", ids, []uint64{1})
	must(t, e.Close())
}

func TestTyposAndInflections(t *testing.T) {
	e := open(t, WithTypos(), WithInflections("pt-plural"))
	_, err := e.Index([]Doc{{ID: 1, Text: "revolução francesa"}, {ID: 2, Text: "revolução industrial"}, {ID: 3, Text: "revoluções"}})
	must(t, err)
	top, err := e.SearchTop("revolucso", 10, WithLabels())
	must(t, err)
	if len(top.Hits) < 2 || len(top.Corrections) != 1 || top.Corrections[0].From != "revolucso" ||
		top.Corrections[0].To[0] != "revolucao" {
		t.Errorf("veio %+v", top)
	}
}

func TestSearchTopIntoReusesMemory(t *testing.T) {
	e := open(t)
	_, err := e.Index([]Doc{{ID: 1, Text: "mar", Label: "a"}, {ID: 2, Text: "mar"}, {ID: 3, Text: "rio"}})
	must(t, err)
	var top TopHits
	must(t, e.SearchTopInto(&top, "mar", 10, WithLabels()))
	// Nada da busca anterior pode sobrar.
	must(t, e.SearchTopInto(&top, "rio", 10))
	if len(top.Hits) != 1 || top.Hits[0].ID != 3 || top.Hits[0].Label != "" || top.Total != 1 {
		t.Errorf("veio %+v", top)
	}
	if n := testing.AllocsPerRun(100, func() { must(t, e.SearchTopInto(&top, "mar", 10)) }); n != 0 {
		t.Errorf("%v alocações por busca", n)
	}
	wantErr(t, e.SearchTopInto(&top, "\xff", 10), ErrArgument)
	if len(top.Hits) != 0 || top.Total != 0 {
		t.Errorf("depois de um erro: %+v", top)
	}
}

func TestSearchIntoReusesMemory(t *testing.T) {
	e := open(t)
	_, err := e.Index([]Doc{{ID: 1, Text: "mar"}, {ID: 2, Text: "mar"}, {ID: 3, Text: "rio"}})
	must(t, err)
	var ids []uint64
	for query, want := range map[string][]uint64{"mar": {1, 2}, "rio": {3}, "nada": nil} {
		must(t, e.SearchInto(&ids, query))
		equal(t, query, ids, want)
	}
	must(t, e.SearchInto(&ids, "mar"))
	if n := testing.AllocsPerRun(100, func() { must(t, e.SearchInto(&ids, "mar")) }); n != 0 {
		t.Errorf("%v alocações por busca", n)
	}
	wantErr(t, e.SearchInto(&ids, "\xff"), ErrArgument)
	equal(t, "depois de um erro", ids, nil)
	// Search devolve memória própria a cada chamada.
	first, err := e.Search("mar")
	must(t, err)
	_, err = e.Search("rio")
	must(t, err)
	equal(t, "primeira busca", first, []uint64{1, 2})
}

func TestClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	e, err := Open(path)
	must(t, err)
	b, err := e.Batch()
	must(t, err)
	_, err = b.Add(Doc{ID: 1, Text: "x"})
	must(t, err)
	waiting := make(chan error)
	go func() {
		_, err := e.Index([]Doc{{ID: 2, Text: "x"}})
		waiting <- err
	}()
	must(t, e.Close())
	must(t, e.Close())
	wantErr(t, <-waiting, ErrClosed)
	_, err = b.Commit()
	wantErr(t, err, ErrClosed)
	_, err = e.Search("x")
	wantErr(t, err, ErrClosed)
	_, err = e.TryBatch()
	wantErr(t, err, ErrClosed)

	// A trava do banco foi solta, e o lote não gravou nada.
	e, err = Open(path)
	must(t, err)
	stats, err := e.Stats()
	must(t, err)
	if stats.Docs != 0 {
		t.Errorf("stats: %+v", stats)
	}
	must(t, e.Close())
}

// Buscas, gravações e compactações em paralelo, e um Close no meio: tudo
// termina, com resultado ou ErrClosed.
func TestConcurrentUseAndClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	e, err := Open(path)
	must(t, err)
	_, err = e.Index([]Doc{{ID: 1, Text: "mar azul", Label: "a"}})
	must(t, err)

	var wg sync.WaitGroup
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
			err := e.SearchTopInto(&top, "mar", 10, WithLabels())
			if err == nil && (len(top.Hits) == 0 || top.Hits[len(top.Hits)-1].ID == 0) {
				return fmt.Errorf("resultado errado: %+v", top)
			}
			return err
		})
	}
	for w := range 4 {
		loop(func(i int) error {
			_, err := e.Index([]Doc{{ID: uint64(2 + w*1000 + i%1000), Text: "mar " + fmt.Sprint(i)}})
			return err
		})
	}
	loop(func(int) error { _, err := e.Compact(); return err })
	time.Sleep(time.Second)
	must(t, e.Close())
	wg.Wait()
}

// Um Close com um lote esquecido e uma compactação esperando por ele termina.
func TestCloseWithCompactWaitingForBatch(t *testing.T) {
	e, err := Open(filepath.Join(t.TempDir(), "indice"))
	must(t, err)
	_, err = e.Index([]Doc{{ID: 1, Text: "x"}})
	must(t, err)
	_, err = e.Delete(1)
	must(t, err)
	_, err = e.Batch()
	must(t, err)
	compacted := make(chan struct{})
	go func() { e.Compact(); close(compacted) }()
	time.Sleep(200 * time.Millisecond)
	done := make(chan struct{})
	go func() { e.Close(); close(done) }()
	select {
	case <-done:
		<-compacted
	case <-time.After(10 * time.Second):
		t.Fatal("Close travou")
	}
}

func TestForgottenEngineIsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indice")
	func() {
		e, err := Open(path)
		must(t, err)
		_, err = e.Batch()
		must(t, err)
	}()
	for range 100 {
		runtime.GC()
		if e, err := Open(path); err == nil {
			must(t, e.Close())
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("o banco continua travado")
}

// Um banco gravado por outra compilação do core (a CLI publicada). O CI o cria;
// ver .github/workflows/test.yml.
func TestOpensDatabaseFromCLI(t *testing.T) {
	path := os.Getenv("FF_CLI_DB")
	if path == "" {
		t.Skip("FF_CLI_DB não definida")
	}
	e, err := Open(path)
	must(t, err)
	defer e.Close()
	top, err := e.SearchTop("coração bras*", 10, WithLabels(), WithExternalIDs())
	must(t, err)
	if len(top.Hits) != 1 || top.Hits[0].ID != 1 || top.Hits[0].Label != "Brasil" || top.Hits[0].ExternalID != "br" {
		t.Errorf("veio %+v", top)
	}
}

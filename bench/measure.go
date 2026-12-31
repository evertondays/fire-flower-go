package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	fireflower "github.com/evertondays/fire-flower-go"
)

// O mesmo trabalho de ffi/examples/native.rs. Mudou o que se mede aqui, mude lá.

const (
	k      = 10
	passes = 3
)

// cases são os conjuntos de consultas e o que se faz com cada uma.
var cases = [][2]string{
	{"t-mid", "top"},
	{"t-mid", "labels"},
	{"t-mid", "all"},
	{"t-miss", "top"},
	{"titles", "top"},
	{"rank-freq", "top"},
	{"phrase-freq", "top"},
	{"p-2", "top"},
	{"s-2", "suggest"},
	{"t-freq", "all"},
}

type numbers map[string]float64

func load(db, corpus string, take, batch int) (numbers, error) {
	docs, err := readCorpus(corpus, take)
	if err != nil {
		return nil, err
	}
	engine, err := fireflower.Open(db)
	if err != nil {
		return nil, err
	}
	defer engine.Close()
	started := time.Now()
	for chunk := range slices.Chunk(docs, batch) {
		if _, err := engine.Index(chunk); err != nil {
			return nil, err
		}
	}
	seconds := time.Since(started).Seconds()
	_, err = engine.Compact()
	return numbers{"seconds": seconds}, err
}

// readCorpus põe tudo na memória antes: ler o JSON não é o que se compara.
func readCorpus(path string, take int) ([]fireflower.Doc, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	docs := make([]fireflower.Doc, 0, take)
	lines := json.NewDecoder(bufio.NewReaderSize(f, 1<<20))
	for len(docs) < take && lines.More() {
		var line struct {
			ID          uint64
			Title, Text string
		}
		if err := lines.Decode(&line); err != nil {
			return nil, err
		}
		docs = append(docs, fireflower.Doc{ID: line.ID, Title: line.Title, Text: line.Text, Label: line.Title})
	}
	return docs, nil
}

func readQueries(dir, set string) ([]string, error) {
	text, err := os.ReadFile(filepath.Join(dir, set+".txt"))
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n"), err
}

// buffers é a memória que um laço de buscas reaproveita.
type buffers struct {
	top fireflower.TopHits
	ids []uint64
}

func run(engine *fireflower.Engine, buf *buffers, mode, query string) error {
	var err error
	switch mode {
	case "top":
		err = engine.SearchTopInto(&buf.top, query, k)
	case "labels":
		err = engine.SearchTopInto(&buf.top, query, k, fireflower.WithLabels())
	case "all":
		err = engine.SearchInto(&buf.ids, query)
	case "suggest":
		_, err = engine.Suggest(query, k)
	}
	return err
}

func search(db, dir string) (numbers, error) {
	engine, err := fireflower.Open(db)
	if err != nil {
		return nil, err
	}
	defer engine.Close()
	out := numbers{}
	var buf buffers
	// Tudo uma vez antes, para o primeiro conjunto não pagar os caches frios.
	sets := make([][]string, len(cases))
	for i, c := range cases {
		if sets[i], err = readQueries(dir, c[0]); err != nil {
			return nil, err
		}
		for _, query := range sets[i] {
			if err := run(engine, &buf, c[1], query); err != nil {
				return nil, err
			}
		}
	}
	for i, c := range cases {
		set, mode, queries := c[0], c[1], sets[i]
		times := make([]float64, 0, len(queries)*passes)
		for range passes {
			for _, query := range queries {
				started := time.Now()
				if err := run(engine, &buf, mode, query); err != nil {
					return nil, err
				}
				times = append(times, float64(time.Since(started).Nanoseconds())/1000)
			}
		}
		slices.Sort(times)
		out[fmt.Sprintf("%s %s p50", set, mode)] = times[len(times)/2]
		out[fmt.Sprintf("%s %s p99", set, mode)] = times[len(times)*99/100]
	}
	return out, nil
}

func threads(db, dir string, seconds float64) (numbers, error) {
	engine, err := fireflower.Open(db)
	if err != nil {
		return nil, err
	}
	defer engine.Close()
	queries, err := readQueries(dir, "mixed")
	if err != nil {
		return nil, err
	}
	var buf buffers
	for _, query := range queries {
		if err := run(engine, &buf, "top", query); err != nil {
			return nil, err
		}
	}
	out := numbers{}
	for _, n := range []int{1, 2, 4, 8} {
		var stop atomic.Bool
		var total atomic.Int64
		var wg sync.WaitGroup
		started := time.Now()
		for t := range n {
			wg.Go(func() {
				var buf buffers
				done := 0
				for ; !stop.Load(); done++ {
					if err := run(engine, &buf, "top", queries[(t*125+done)%len(queries)]); err != nil {
						panic(err)
					}
				}
				total.Add(int64(done))
			})
		}
		time.Sleep(time.Duration(seconds * float64(time.Second)))
		stop.Store(true)
		wg.Wait()
		out[fmt.Sprintf("%d threads", n)] = float64(total.Load()) / time.Since(started).Seconds()
	}
	return out, nil
}

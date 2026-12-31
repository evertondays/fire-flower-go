// O programa bench compara o pacote Go com o core em Rust, chamado direto. Os
// dois lados são processos separados, que se alternam no mesmo banco e ligam a
// mesma compilação do core.
//
//	make bench CORPUS=ptwiki-100000.jsonl QUERIES=../fire-flower/bench/queries/100k
//
// O corpus é um JSON por linha (id, title, text), e as consultas, um arquivo de
// texto por conjunto: os dois saem do harness do core (examples/wiki).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
)

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	if len(args) == 0 {
		return errors.New("uso: bench compare -native BINÁRIO -corpus ARQUIVO -queries PASTA")
	}
	var out numbers
	var err error
	switch args[0] {
	case "compare":
		return compare(args[1:])
	case "load":
		take, _ := strconv.Atoi(args[3])
		batch, _ := strconv.Atoi(args[4])
		out, err = load(args[1], args[2], take, batch)
	case "search":
		out, err = search(args[1], args[2])
	case "threads":
		seconds, _ := strconv.ParseFloat(args[3], 64)
		out, err = threads(args[1], args[2], seconds)
	default:
		return fmt.Errorf("comando desconhecido: %s", args[0])
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func compare(args []string) error {
	flags := flag.NewFlagSet("compare", flag.ExitOnError)
	native := flags.String("native", "", "o programa em Rust (ffi/examples/native.rs)")
	corpus := flags.String("corpus", "", "o corpus, um JSON por linha")
	queries := flags.String("queries", "", "a pasta com os conjuntos de consultas")
	kept := flags.String("db", "", "um banco já carregado com o corpus: pula a carga; se não existir, a carga o cria")
	docs := flags.Int("docs", 100_000, "documentos da carga")
	batch := flags.Int("batch", 10_000, "documentos por lote")
	rounds := flags.Int("rounds", 5, "rodadas de busca de cada lado")
	loads := flags.Int("loads", 3, "cargas de cada lado")
	seconds := flags.Float64("seconds", 2, "segundos de cada medida em paralelo")
	flags.Parse(args)

	self, err := os.Executable()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "fire-flower-bench")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	call := func(side int, args ...string) (numbers, error) {
		cmd := exec.Command([]string{*native, self}[side], args...)
		cmd.Stderr = os.Stderr
		text, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", cmd, err)
		}
		var out numbers
		return out, json.Unmarshal(text, &out)
	}

	// As buscas dos dois lados usam o banco da primeira carga.
	if *kept == "" {
		*kept = filepath.Join(work, "db")
	}
	exists := func() bool { _, err := os.Stat(*kept); return err == nil }
	if !exists() {
		err := alternate("Carga (s)", []string{"seconds"}, *loads, func(side int) (numbers, error) {
			db := *kept
			if exists() {
				db = filepath.Join(work, "outro")
				defer os.RemoveAll(db)
			}
			return call(side, "load", db, *corpus, strconv.Itoa(*docs), strconv.Itoa(*batch))
		})
		if err != nil {
			return err
		}
	}
	if *rounds == 0 {
		return nil
	}
	var names []string
	for _, c := range cases {
		names = append(names, c[0]+" "+c[1]+" p50", c[0]+" "+c[1]+" p99")
	}
	err = alternate("Busca (µs)", names, *rounds, func(side int) (numbers, error) {
		return call(side, "search", *kept, *queries)
	})
	if err != nil {
		return err
	}
	names = []string{"1 threads", "2 threads", "4 threads", "8 threads"}
	return alternate("Em paralelo (buscas/s)", names, *rounds, func(side int) (numbers, error) {
		return call(side, "threads", *kept, *queries, fmt.Sprint(*seconds))
	})
}

// alternate mede os dois lados n vezes, trocando quem começa, e mostra a mediana
// de cada um e a da diferença dentro de cada rodada: assim, a máquina ficar mais
// lenta no meio não pesa para um lado só. A última coluna é onde essa diferença
// ficou na metade central das rodadas.
func alternate(title string, names []string, n int, measure func(side int) (numbers, error)) error {
	var all [2][]numbers
	for round := range n {
		for i := range 2 {
			side := (i + round) % 2
			out, err := measure(side)
			if err != nil {
				return err
			}
			all[side] = append(all[side], out)
		}
	}
	fmt.Printf("\n%s, %d rodadas\n%-22s %10s %10s %18s   %s\n", title, n, "", "Rust", "Go", "diferença", "metade central")
	for _, name := range names {
		var rust, golang, diff []float64
		for round := range n {
			r, g := all[0][round][name], all[1][round][name]
			rust, golang, diff = append(rust, r), append(golang, g), append(diff, g-r)
		}
		r, d := quantile(rust, 0.5), quantile(diff, 0.5)
		fmt.Printf("%-22s %10.2f %10.2f %+10.2f %+6.1f%%   %+.2f a %+.2f\n",
			name, r, quantile(golang, 0.5), d, d/r*100, quantile(diff, 0.25), quantile(diff, 0.75))
	}
	return nil
}

func quantile(values []float64, q float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	at := q * float64(len(sorted)-1)
	low := int(at)
	high := min(low+1, len(sorted)-1)
	return sorted[low] + (at-float64(low))*(sorted[high]-sorted[low])
}

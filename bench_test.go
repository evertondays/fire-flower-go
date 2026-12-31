package fireflower

import (
	"fmt"
	"testing"
)

func benchEngine(b *testing.B) *Engine {
	e := open(b)
	docs := make([]Doc, 10_000)
	for i := range docs {
		docs[i] = Doc{ID: uint64(i + 1), Title: fmt.Sprint("Documento ", i), Text: fmt.Sprintf("mar azul p%d q%d", i%100, i%1000),
			Label: fmt.Sprint(i, ".md")}
	}
	_, err := e.Index(docs)
	must(b, err)
	_, err = e.Compact()
	must(b, err)
	return e
}

// Contains de um documento é a chamada mais barata que lê o banco.
func BenchmarkContains(b *testing.B) {
	e := benchEngine(b)
	for b.Loop() {
		e.Contains(5)
	}
}

func BenchmarkSearchTop(b *testing.B) {
	e := benchEngine(b)
	b.Run("novo", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			e.SearchTop("p7", 10)
		}
	})
	b.Run("reaproveitado", func(b *testing.B) {
		b.ReportAllocs()
		var top TopHits
		for b.Loop() {
			e.SearchTopInto(&top, "p7", 10)
		}
	})
	b.Run("com rótulos", func(b *testing.B) {
		b.ReportAllocs()
		var top TopHits
		for b.Loop() {
			e.SearchTopInto(&top, "p7", 10, WithLabels())
		}
	})
	b.Run("paralelo", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			var top TopHits
			for pb.Next() {
				e.SearchTopInto(&top, "p7", 10)
			}
		})
	})
}

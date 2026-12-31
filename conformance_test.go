package fireflower

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// Os casos valem para qualquer binding: ver conformance/README.md.
type conformanceCase struct {
	Name    string
	Options struct {
		Languages *[]string
		Stemming  *string
	}
	Docs, Replace []struct {
		ID          uint64
		Title, Text string
	}
	Delete []uint64
	Search []struct {
		Query string
		IDs   []uint64
	}
	Top []struct {
		Query string
		K     int
		IDs   []uint64
		Total uint64
	}
	Suggest []struct {
		Prefix string
		Limit  int
		Words  []string
	}
}

func TestConformance(t *testing.T) {
	data, err := os.ReadFile("conformance/cases.json")
	must(t, err)
	var cases []conformanceCase
	must(t, json.Unmarshal(data, &cases))
	if len(cases) == 0 {
		t.Fatal("nenhum caso")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var opts []Option
			if c.Options.Languages != nil {
				opts = append(opts, WithLanguages(*c.Options.Languages...))
			}
			if c.Options.Stemming != nil {
				opts = append(opts, WithStemming(*c.Options.Stemming))
			}
			e := open(t, opts...)
			for _, docs := range [][]struct {
				ID          uint64
				Title, Text string
			}{c.Docs, c.Replace} {
				var batch []Doc
				for _, d := range docs {
					batch = append(batch, Doc{ID: d.ID, Title: d.Title, Text: d.Text})
				}
				_, err := e.Index(batch)
				must(t, err)
			}
			_, err := e.Delete(c.Delete...)
			must(t, err)

			check := func(t *testing.T) {
				for _, q := range c.Search {
					ids, err := e.Search(q.Query)
					must(t, err)
					equal(t, "Search "+q.Query, ids, q.IDs)
				}
				for _, q := range c.Top {
					top, err := e.SearchTop(q.Query, q.K)
					must(t, err)
					equal(t, "SearchTop "+q.Query, hitIDs(top), q.IDs)
					if top.Total != q.Total {
						t.Errorf("SearchTop %q: total %d, esperava %d", q.Query, top.Total, q.Total)
					}
				}
				for _, q := range c.Suggest {
					words, err := e.Suggest(q.Prefix, q.Limit)
					must(t, err)
					equal(t, "Suggest "+q.Prefix, words, q.Words)
				}
			}
			check(t)
			_, err = e.Compact()
			must(t, err)
			t.Run("compactado", check)
		})
	}
}

func hitIDs(top TopHits) []uint64 {
	var ids []uint64
	for _, h := range top.Hits {
		ids = append(ids, h.ID)
	}
	return ids
}

// equal trata nil e vazio como iguais.
func equal[T comparable](t *testing.T, what string, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: veio %v, esperava %v", what, got, want)
	}
}

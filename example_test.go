package fireflower_test

import (
	"fmt"
	"os"

	fireflower "github.com/evertondays/fire-flower-go"
)

func Example() {
	dir, err := os.MkdirTemp("", "fire-flower")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)

	engine, err := fireflower.Open(dir, fireflower.WithLanguages("pt", "en"))
	if err != nil {
		panic(err)
	}
	defer engine.Close()

	_, err = engine.Index([]fireflower.Doc{
		{ID: 1, Title: "Planeta Terra", Text: "A Terra é o terceiro planeta do Sistema Solar.", Label: "terra.md"},
		{ID: 2, Title: "Marte", Text: "Marte é o planeta vermelho.", Label: "marte.md"},
	})
	if err != nil {
		panic(err)
	}

	top, err := engine.SearchTop("planeta", 10, fireflower.WithLabels())
	if err != nil {
		panic(err)
	}
	fmt.Println(top.Total, "resultados")
	for _, hit := range top.Hits {
		fmt.Println(hit.ID, hit.Label)
	}
	// Output:
	// 2 resultados
	// 1 terra.md
	// 2 marte.md
}

// O exemplo do README: indexa dois documentos e busca.
package main

import (
	"fmt"
	"log"
	"os"

	fireflower "github.com/evertondays/fire-flower-go"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dir, err := os.MkdirTemp("", "fire-flower")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	engine, err := fireflower.Open(dir, fireflower.WithLanguages("pt", "en"))
	if err != nil {
		return err
	}
	defer engine.Close()

	_, err = engine.Index([]fireflower.Doc{
		{ID: 1, Title: "Planeta Terra", Text: "A Terra é o terceiro planeta do Sistema Solar.", Label: "terra.md"},
		{ID: 2, Title: "Marte", Text: "Marte é o planeta vermelho.", Label: "marte.md"},
	})
	if err != nil {
		return err
	}
	top, err := engine.SearchTop("planeta ter*", 10, fireflower.WithLabels())
	if err != nil {
		return err
	}
	for _, hit := range top.Hits {
		fmt.Println(hit.ID, hit.Label)
	}
	return nil
}

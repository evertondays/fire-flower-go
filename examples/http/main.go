// Um serviço de busca com net/http: grava com POST /docs e busca com GET
// /search.
//
//	go run ./examples/http
//	curl -d '[{"ID": 1, "Title": "Planeta Terra", "Label": "terra.md"}]' localhost:8080/docs
//	curl 'localhost:8080/search?q=planeta'
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	fireflower "github.com/evertondays/fire-flower-go"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "endereço do serviço")
	db := flag.String("db", "indice", "pasta do banco")
	flag.Parse()
	if err := run(*addr, *db); err != nil {
		log.Fatal(err)
	}
}

func run(addr, db string) error {
	engine, err := fireflower.Open(db)
	if err != nil {
		return err
	}
	defer engine.Close()

	server := &http.Server{Addr: addr, Handler: handler(engine), ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		// Termina os pedidos em andamento antes de fechar o banco.
		limit, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		stopped <- server.Shutdown(limit)
	}()
	log.Printf("ouvindo em http://%s", addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-stopped
}

// Um Engine serve a todos os pedidos ao mesmo tempo.
func handler(engine *fireflower.Engine) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
		top, err := engine.SearchTop(r.FormValue("q"), 10, fireflower.WithLabels())
		reply(w, top, err)
	})
	mux.HandleFunc("POST /docs", func(w http.ResponseWriter, r *http.Request) {
		var docs []fireflower.Doc
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20)).Decode(&docs); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		result, err := engine.Index(docs)
		reply(w, result, err)
	})
	return mux
}

func reply(w http.ResponseWriter, body any, err error) {
	switch {
	case errors.Is(err, fireflower.ErrArgument), errors.Is(err, fireflower.ErrInvalidID), errors.Is(err, fireflower.ErrDuplicate):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case err != nil:
		log.Print(err)
		http.Error(w, "erro interno", http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(body)
	}
}

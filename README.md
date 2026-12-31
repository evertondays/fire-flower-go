# fire-flower-go

O [fire-flower](https://github.com/evertondays/fire-flower) para Go: busca
full-text embutida, no mesmo processo, sem servidor.

> **Estado: planejamento.** Ainda não há código. O plano, com as decisões, a
> API e as fases, está em [docs/plano.md](docs/plano.md).

Pacote Go (cgo) sobre uma ABI C fina do core, com a biblioteca já compilada: quem usa não precisa do Rust.

Como deve ficar (a API ainda pode mudar):

```go
engine, err := fireflower.Open("./indice", fireflower.WithLanguages("pt", "en"))
if err != nil {
	return err
}
defer engine.Close()

top, err := engine.SearchTop("planeta ter*", 10)
for _, hit := range top.Hits {
	fmt.Println(hit.ID, hit.Score)
}
```

O motor é o mesmo do core em Rust: Trie persistida no RocksDB, ranking BM25F,
busca por prefixo e por frase, autocompletar, edição e remoção. O banco
gravado aqui abre nas outras linguagens.

| Linguagem | Onde |
|---|---|
| Rust (core) e linha de comando | [fire-flower](https://github.com/evertondays/fire-flower) |
| JavaScript (Node, Bun, Deno) | [fire-flower/bindings/node](https://github.com/evertondays/fire-flower/tree/main/bindings/node) |
| PHP | [fire-flower-php](https://github.com/evertondays/fire-flower-php) |
| Go | [fire-flower-go](https://github.com/evertondays/fire-flower-go) |
| Python | [fire-flower-python](https://github.com/evertondays/fire-flower-python) |

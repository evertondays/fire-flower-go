# fire-flower-go

O [fire-flower](https://github.com/evertondays/fire-flower) para Go: busca
full-text embutida, no mesmo processo, sem servidor.

> **Estado: usável, compilando a biblioteca.** Funciona no Linux x86_64. Ainda
> não dá para usar só com `go get`: a biblioteca pronta por plataforma é a
> Fase 4 do [plano](docs/plano.md).

## Compilar

Precisa do Go 1.26, do Rust 1.90, de um compilador C++ e da libclang
(`apt install g++ clang libclang-dev`). A primeira vez compila o RocksDB e leva
alguns minutos:

```bash
make lib
```

```bash
make test
```

Para usar em outro projeto, suba o módulo dele para o Go 1.26 (o próprio Go
baixa a versão, se faltar) e aponte para esta pasta:

```bash
go get go@1.26
```

```bash
go mod edit -require github.com/evertondays/fire-flower-go@v0.0.0 -replace github.com/evertondays/fire-flower-go=/caminho/para/fire-flower-go
```

## Usar

```go
engine, err := fireflower.Open("./indice", fireflower.WithLanguages("pt", "en"))
if err != nil {
	return err
}
defer engine.Close()

// Um lote, um commit atômico: ou entram todos, ou nenhum.
_, err = engine.Index([]fireflower.Doc{
	{ID: 1, Title: "Planeta Terra", Text: "A Terra é o terceiro planeta…", Label: "terra.md"},
	{ExternalID: "https://exemplo.com/marte", Title: "Marte", Text: "O planeta vermelho…"},
})

top, err := engine.SearchTop("planeta ter*", 10, fireflower.WithLabels())
for _, hit := range top.Hits {
	fmt.Println(hit.ID, hit.Score, hit.Label)
}
```

- **Consulta:** palavras se combinam com E, `ter*` é prefixo e
  `"sistema solar"`, entre aspas, é frase. Acentos e maiúsculas não importam.
- **Concorrência:** um `Engine` serve a todas as goroutines. Buscas não esperam
  gravações.
- **Um escritor por banco.** `Batch` e `Index` esperam o lote aberto terminar;
  `TryBatch` dá `ErrBusy`. Outro processo só abre o mesmo banco com
  `WithReadOnly`, e vê o momento da abertura (reabrir sozinho é a Fase 2).
- **Erros:** `errors.Is(err, fireflower.ErrBusy)`, ou `Code` em
  `*fireflower.Error`.
- **Laço quente:** `SearchTopInto` reaproveita a memória e não aloca.
- **Depois de editar muito,** chame `Compact`: ele tira do índice as versões
  antigas.

A API inteira está nos comentários: `go doc -all .`

## Fire Flower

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

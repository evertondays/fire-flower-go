# fire-flower-go

O [fire-flower](https://github.com/evertondays/fire-flower) para Go: busca
full-text embutida, no mesmo processo, sem servidor.

## Instalar

Precisa do Go 1.26 e de um compilador C++ (`apt install g++`, no Mac o Xcode
Command Line Tools), por causa do cgo. Não precisa do Rust:

```bash
go get github.com/evertondays/fire-flower-go
```

O motor já vem compilado, num módulo por plataforma. `go get` e `go mod tidy`
baixam todas, uns 80 MB; `go build` com o `go.mod` pronto, como num CI ou num
Dockerfile, só a que usa (11,5 MB).

Abaixo da 1.0, a API ainda pode mudar entre versões.

## Plataformas

| Plataforma | Observação |
|---|---|
| Linux x86_64 e ARM de 64 bits | glibc 2.31 em diante (Debian 11, Ubuntu 20.04) |
| Alpine (musl), nas duas arquiteturas | compile com `-tags=musl`: o Go não distingue as duas libc |
| macOS 12 em diante | Intel e Apple Silicon |
| Windows x86_64 | com o MinGW-w64 para UCRT, GCC 14 em diante (MSYS2 UCRT64 ou WinLibs) |

No Linux, o programa pronto precisa da `libstdc++` onde for rodar: as imagens
`debian`, com o pacote `libstdc++6`, e `gcr.io/distroless/cc` servem; `scratch`,
não. No Windows, `go build -ldflags "-extldflags -static"` deixa tudo num `.exe`
só.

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
  `TryBatch` dá `ErrBusy`. Os outros processos leem com `OpenReader`.
- **Erros:** `errors.Is(err, fireflower.ErrBusy)`, ou `Code` em
  `*fireflower.Error`.
- **Laço quente:** `SearchTopInto` e `SearchInto` reaproveitam a memória e não
  alocam.
- **Desempenho:** perto do core em Rust: cerca de 1 µs a mais numa busca típica
  de 30 µs, e 98% da velocidade de carga
  ([medidas](docs/plano.md#fase-3-performance-feita-em-31122026)).
- **Depois de editar muito,** chame `Compact`: ele tira do índice as versões
  antigas.

### Ler de outro processo

Enquanto um processo indexa, os outros buscam no mesmo banco:

```go
reader, err := fireflower.OpenReader("./indice", time.Second)
if err != nil {
	return err
}
defer reader.Close()

top, err := reader.SearchTop("planeta", 10)
```

- **Acompanha sozinho:** a cada intervalo, uma goroutine confere se houve
  gravação e reabre. As buscas não esperam por isso, e cada uma vê um commit
  inteiro ou nada dele. Para não esperar o intervalo, chame `Refresh`.
- **Se não conseguir reabrir,** continua respondendo com o último estado lido e
  tenta de novo; `RefreshError` diz se isso está acontecendo.
- **Atraso:** reabrir leva uns 12 ms por MB de gravações recentes. Se quem grava
  faz cargas grandes, `WithMaxWALBytes` nele encurta esse tempo.

A API inteira está nos comentários: `go doc -all .` Em
[examples/http](examples/http/main.go) há um serviço de busca com `net/http`.

## Desenvolver

Para compilar o motor aqui, precisa também do Rust 1.90 e da libclang (`apt
install clang libclang-dev`). A primeira vez compila o RocksDB e leva alguns
minutos:

```bash
make lib
```

```bash
make test
```

`make lib` cria um `go.work`, fora do git, que faz o Go usar a biblioteca compilada
aqui. Sem o Rust, mas com o Docker, `scripts/lib-docker.sh linux_amd64` compila a
mesma que é publicada.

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

## Licença

[MIT](LICENSE). As bibliotecas nativas embutem o RocksDB (Apache-2.0) e outros
projetos, com as licenças em
[THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).

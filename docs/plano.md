# Plano: fire-flower para Go

Escrito em 31/12/2026, sobre o core em `cc4679a` (formato de banco v7). Segue
o [plano de bindings](https://github.com/evertondays/fire-flower/blob/main/docs/plano-bindings.md)
do core, cujas Fases 0 a 2 (core pronto, Node e `Reader`) já estão feitas.

## Resumo

- **Pacote Go (cgo) sobre uma ABI C fina do core,** no mesmo processo. Não é
  uma reescrita: ranking e formato do banco são os mesmos, e um banco gravado
  aqui abre no Node, no PHP e no Python.
- **`go get` e pronto:** a biblioteca vem compilada, por plataforma. Quem usa
  precisa de um compilador C (exigência do cgo), não do Rust.
- **Sem alocação na fronteira:** a busca escreve em buffers do Go.
- **Goroutines à vontade:** o `Engine` é seguro para uso concorrente.

## Prova já feita

Uma ABI mínima (abrir, indexar, buscar), ligada estaticamente a um teste em
Go 1.25 nesta máquina (Ryzen 5 5600X, Linux x86_64):

| Medida | Resultado |
|---|---|
| Termo sem acento, prefixo e frase pelo Go | resultados certos |
| Chamada vazia pelo cgo | 33 ns |
| Busca num banco de 2 documentos | 3,8 µs, 0 alocações |
| `libfire_flower_ffi.a`, sem símbolos de depuração | 58 MB (~15 MB com gzip) |
| Binário Go final | 22 MB |
| Compilar o core e o RocksDB do zero | 3 min 21 s |

Na Fase 1, sem o bitcode do LLVM que o Go 1.26.11 recusa, a biblioteca caiu para
50 MB (~11 MB com gzip).

Isso confirma a arquitetura e mostra o que decide a distribuição: a
biblioteca é grande demais para cinco plataformas num módulo só.

## Decisões

| Decisão | Por quê | Alternativa descartada |
|---|---|---|
| cgo com biblioteca estática | um binário só, 33 ns por chamada | `purego` com `.so`: dispensa o compilador C, mas o binário passa a depender de um arquivo ao lado |
| ABI C neste repositório (`ffi/`) | só o Go precisa dela: PHP e Python falam direto com o Rust | crate no core: fica para quando houver um segundo usuário |
| Um módulo Go por plataforma para as bibliotecas, escolhido por *build tag* | `go build` baixa só a sua (~11,5 MB). É o que o DuckDB faz | tudo num módulo: ~80 MB para todo mundo, também no CI e no Docker |
| Porte em Go puro: não | ainda precisaria do RocksDB em cgo, e duplicaria análise, ranking e formato | |
| Cada documento cruza a fronteira numa chamada, por ponteiro | sem cópia: 33 ns não pesam perto da análise do texto | o lote empacotado num buffer só, previsto antes: uma cópia a mais de cada texto |
| Go 1.26 ou mais novo | são as versões com suporte (1.26 e 1.27) | |

## API

```go
engine, err := fireflower.Open("./indice", fireflower.WithLanguages("pt", "en"))
if err != nil {
	return err
}
defer engine.Close()

res, err := engine.Index([]fireflower.Doc{
	{ID: 1, Title: "Planeta Terra", Text: "A Terra é o terceiro planeta…", Label: "terra.md"},
	{ExternalID: "https://exemplo.com/marte", Title: "Marte", Text: "…"},
}) // um lote, um commit atômico

top, err := engine.SearchTop("planeta verm*", 10, fireflower.WithLabels(), fireflower.WithExternalIDs())
top.Total
for _, hit := range top.Hits {
	fmt.Println(hit.ID, hit.Score, hit.Label, hit.ExternalID)
}

err = engine.SearchTopInto(&top, "planeta", 10) // reaproveita os buffers de top

ids, err := engine.Search(`"sistema solar"`) // todos os IDs, em ordem
err = engine.SearchInto(&ids, "planeta")     // reaproveita ids
words, err := engine.Suggest("pla", 10)

batch, err := engine.TryBatch() // ErrBusy se houver outro lote aberto
defer batch.Discard()
batch.Add(fireflower.Doc{ID: 1, Text: "texto novo"})
batch.Delete(2)
err = batch.Commit()

reader, err := fireflower.OpenReader("./indice", time.Second) // reabre sozinho
changed, err := reader.Refresh()                              // confere agora
err = reader.RefreshError()                                   // a última conferência falhou?
```

- **Erros:** `errors.Is(err, fireflower.ErrBusy)` para o que se trata no
  código, e `*fireflower.Error` com `Code` (`FF_*`) para o resto.
- **IDs:** `uint64`, até 2^40 − 1. No `Doc`, zero é "sem ID" e pede um
  `ExternalID`. O documento 0, que outras linguagens podem criar, é achado e
  removido, mas não gravado, pelo Go.
- **Um tipo só:** `OpenReader` devolve um `*Engine`, como `Open` com
  `WithReadOnly`; gravar por ele dá `ErrReadOnly`. O código que busca não
  precisa saber de qual dos dois veio.
- **Sem `context.Context`:** o core não cancela uma busca no meio. Aceitar um
  contexto que não faz nada enganaria quem usa.

## A ABI C

- Handles opacos; toda função devolve um código (`0` é sucesso) e escreve o
  resultado em parâmetros de saída.
- **Mensagem de erro num buffer de saída,** nunca numa variável por thread:
  uma goroutine pode trocar de thread entre duas chamadas.
- **Textos entram por ponteiro e tamanho,** um argumento cada. Um vetor de
  structs com strings do Go violaria as regras de ponteiros do cgo.
- Busca, rótulos e IDs externos na mesma chamada, lidos da mesma instância do
  banco: em duas chamadas, uma reabertura do `Reader` no meio misturaria dois
  momentos do índice.
- `catch_unwind` em toda função; pânico vira `FF_PANIC`.
- Cabeçalho gerado pelo cbindgen; um teste confere que o do repositório é
  igual (`make header` o atualiza).
- `ff_abi_version()`: o pacote Go confere na abertura se a biblioteca é a dele.

## Pontos de atenção

1. **Fechar enquanto alguém busca.** O `Engine` guarda um `RWMutex`: `Close`
   descarta o lote aberto, espera as chamadas em andamento, e depois dele tudo
   dá `ErrClosed`. O lote vem antes da espera: uma compactação em andamento
   pode estar esperando por ele.
2. **Esquecer o `Close`.** `runtime.AddCleanup` solta o banco, como rede de
   segurança; a documentação pede `defer engine.Close()`.
3. **Cada chamada cgo longa prende uma thread do sistema.** Buscas levam µs;
   `Compact` e `Commit` podem levar segundos, e o runtime cria outra thread.
4. **Um só escritor por banco,** no processo e fora dele. Outros processos
   usam `OpenReader`.
5. **Compilação cruzada** com cgo pede um compilador C do alvo. A
   documentação mostra o caminho com `zig cc`, depois de testado.
6. **Alpine (musl)** precisa de uma biblioteca própria e de um *build tag*,
   porque o Go não distingue glibc de musl.

## Fases

### Fase 0: preparação (comum aos três bindings)

- [x] Core: levar a `typo-correction` para a `main`, com a correção do `Reader`
      que "volta no tempo" (feito no PR 18 do core).
- [ ] Core: criar a tag `v0.2.0`; este repositório passa a apontar para ela.
- [ ] Escolher a licença (o core não tem uma).

### Fase 1: usável localmente (feita em 31/12/2026)

- [x] `ffi/`: a ABI C completa, com testes em Rust e o cabeçalho gerado.
- [x] Pacote Go: `Open`, `Close`, `Index`, `Delete`, `TryBatch`, `Search`,
      `SearchTop`, `Suggest`, `Labels`, `ExternalIDs`, `Compact`, `Stats`.
- [x] `make lib` compila a biblioteca da plataforma atual.
- [x] Testes, incluindo `-race` e os casos de conformidade (abaixo).
- [x] CI no Linux x86_64 com Go 1.26 e 1.27.

**Pronto quando:** `make lib && go test -race ./...` passa, e o exemplo do README roda.

### Fase 2: vários processos (feita em 31/12/2026)

- [x] `OpenReader` com uma goroutine que confere e reabre; nenhuma busca paga
      a reabertura (~12 ms por MB de WAL). Ela também fecha a instância antiga,
      depois de esperar quem ainda a usa.
- [x] `Refresh`, para conferir na hora, e `RefreshError`, para saber que o
      leitor parou no tempo.
- [x] `WithMaxWALBytes` para quem grava.
- [x] Teste entre processos: um escritor grava e compacta, leitores nunca
      veem um commit pela metade nem voltam no tempo.
- [x] Teste de `Close` com 100 goroutines buscando.

Medido com 4 goroutines buscando sem parar e o escritor gravando de mil em mil
documentos: reabrir levou de 58 a 129 ms (17 a 72 ms com `WithMaxWALBytes` de 8
MB), e a busca mais lenta nesse meio tempo, 2,6 ms (p99 de 42 µs, contra 40 µs
sem reabertura).

### Fase 3: performance (feita em 31/12/2026)

`make bench` alterna um programa em Go (`bench/`) e um em Rust
(`ffi/examples/native.rs`) que fazem o mesmo trabalho no mesmo banco, com a mesma
compilação do core. Números com 100 mil artigos da Wikipédia e as consultas do
core, num Ryzen 5 5600X com WSL2:

| Medida | Meta | Resultado |
|---|---|---|
| Chamada vazia | ≤ 0,1 µs | 0,022 µs |
| `SearchTop` k = 10, `t-mid` p50 | ≤ nativo + max(1 µs, 5%) | 30,4 µs contra 29,5 µs (+0,9 µs; 25 rodadas) |
| `SearchTopInto` e `SearchInto` | 0 alocações | 0 |
| Carga de 100k (lote de 10k) | ≥ 95% do nativo | 98% (14,8 s contra 14,6 s; 3 rodadas) |
| 1, 2, 4 e 8 goroutines buscando | escala como o Rust | −3%, −1%, −3% e −5% |

O que apareceu no caminho:

- **Buscar todos os IDs de uma palavra frequente** (`Search`) tinha o p99 em 329
  µs, contra 75 µs no Rust: cada resultado, de centenas de KB, era memória nova
  para o Go alocar e coletar. `SearchInto` reaproveita o buffer: p99 de 81 µs.
- **Consultas longas ficam de 2% a 5% mais lentas,** mais que o custo da
  chamada (`rank-freq`: +7 µs em 181), com o mesmo código nativo dos dois lados.
  Não é a thread nem a arena do `malloc`: os dois foram testados. A causa segue
  em aberto.
- **Rótulos** somam ~2,5 µs a uma busca de 10 resultados: são dez textos
  copiados para o Go.

### Fase 4: distribuição (preparada em 31/12/2026, não publicada)

- [x] Módulos de biblioteca por plataforma (`lib/<plataforma>/`), escolhidos por
      *build tag* (`link_*.go`): linux amd64 e arm64, em glibc e musl, darwin
      arm64 e amd64, e windows amd64. ~11,5 MB cada um, comprimido.
- [x] Compilar com glibc antiga: `scripts/lib-docker.sh`, no Debian 11 (glibc
      2.31), com os pacotes de uma data fixa. O Windows usa o MinGW do Debian 13
      com a UCRT: os objetos C++ de um GCC muito mais velho, ou feitos para a
      `msvcrt`, não ligam nos ambientes de hoje.
- [x] Windows sem corrupção de memória: no MinGW, o destrutor de uma variável de
      thread roda depois de a memória dela ser liberada, e o do `PerfContext` do
      RocksDB derrubava o processo em ~1 de cada 150 execuções da suíte.
      `scripts/lib.sh` compila sem ele e recusa outro destrutor assim. Abrir para
      gravar também insiste por até 1 s: o Windows nega a troca do `CURRENT`
      enquanto um leitor o lê.
- [x] CI das sete plataformas (`libs.yml`): compila, roda os testes em cada uma e
      faz `go get` do conjunto numa imagem sem Rust, contra um proxy local.
- [x] Build tag para musl (`-tags=musl`) e exemplo com `net/http`.
- [ ] Publicar (abaixo).

**Pronto quando:** `go get` seguido do exemplo do README funciona na imagem
`golang:1.27`. Já funciona com o proxy local; falta com o que for publicado.

**O que o Go baixa:** `go build` com o `go.mod` pronto (um CI, um Dockerfile) só
baixa a plataforma usada. `go get`, `go mod tidy` e `go mod download` baixam
todas, ~80 MB, porque olham as importações de todas as *build tags*. A única
saída seria cada um importar o módulo da sua plataforma à mão.

#### Para publicar

Depende de decisões do dono do projeto: a licença, a versão do core e abrir os
repositórios (com um privado, `go get` só funciona para quem tem acesso).

1. Core: fazer o merge da correção do `Reader` no Windows (PR 19 do core, que
   `ffi/Cargo.toml` já usa), escolher a licença e criar a tag `v0.2.0`; apontar
   `ffi/Cargo.toml` para ela.
2. Criar o repositório `fire-flower-go-libs`, com a licença.
3. Rodar o workflow `libs`, baixar o artefato `release` e pôr o conteúdo nele, com
   uma tag por módulo: `linux_amd64/v0.1.0`, `linux_arm64/v0.1.0`…
4. Aqui: trocar o `replace` do `go.mod` pelas versões publicadas (`go run
   ./scripts/release` mostra como fica, em `dist/fire-flower-go/go.mod`), rodar
   `go mod tidy` e criar a tag `v0.1.0`.
5. `go get` numa imagem `golang:1.27`, agora sem o proxy local.

Depois disso, `make lib` continua servindo a quem desenvolve aqui, com um
`go.work` que inclua `lib/<plataforma>`.

## Conformidade entre linguagens

Um arquivo JSON único (documentos, consultas e IDs esperados na ordem), que
cada binding roda contra a própria API. Nasce no primeiro binding a ser
implementado e depois vai para o core. Um segundo teste abre aqui um banco
gravado pela CLI do core.

## Ambiente de desenvolvimento

Pronto na máquina atual, menos a versão do Go: a instalada é a 1.25.1, já sem
suporte. Com `go 1.26` no `go.mod`, o próprio Go baixa a versão certa.

## Em aberto

1. O caminho do módulo: `github.com/evertondays/fire-flower-go`, com o pacote
   chamado `fireflower`. Mudar depois do 1.0 quebra quem usa.

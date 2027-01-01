# A biblioteca nativa da plataforma atual, que o pacote Go liga
# estaticamente. A primeira vez compila o RocksDB e leva alguns minutos. O
# go.work (fora do git) faz o Go usar esta, e não a publicada.
PLATFORM := $(shell go env GOOS)_$(shell go env GOARCH)
TARGET := $(or $(CARGO_TARGET_DIR),ffi/target)

.PHONY: lib header test bench

lib:
	scripts/lib.sh $(PLATFORM)
	test -f go.work || go work init .
	go work use ./lib/$(PLATFORM)

# Depois de mudar a ABI.
header:
	cd ffi && FF_UPDATE_HEADER=1 cargo test --release --test header

test: lib
	cd ffi && cargo test --release --locked
	go vet ./...
	go test -race ./...

# Compara com o core em Rust, chamado direto: ver bench/main.go.
bench: lib
	cd ffi && cargo build --release --locked --example native
	go run ./bench compare -native $(TARGET)/release/examples/native -corpus $(CORPUS) -queries $(QUERIES) $(ARGS)

# A biblioteca nativa da plataforma atual, que o pacote Go liga
# estaticamente. A primeira vez compila o RocksDB e leva alguns minutos.
PLATFORM := $(shell go env GOOS)_$(shell go env GOARCH)
LIB := lib/$(PLATFORM)/libfire_flower_ffi.a
TARGET := $(or $(CARGO_TARGET_DIR),ffi/target)

.PHONY: lib header test bench

# O objcopy tira os símbolos de depuração e o bitcode do LLVM que vem com a
# biblioteca padrão do Rust: ninguém o usa, e o Go 1.26.11 recusa ligar uma
# biblioteca que o tenha ("disallowed LTO section").
lib:
	cd ffi && cargo build --release --locked
	mkdir -p $(dir $(LIB))
	cp $(TARGET)/release/libfire_flower_ffi.a $(LIB)
	objcopy --strip-debug --remove-section .llvmbc --remove-section .llvmcmd $(LIB)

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

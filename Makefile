# A biblioteca nativa da plataforma atual, que o pacote Go liga
# estaticamente. A primeira vez compila o RocksDB e leva alguns minutos.
PLATFORM := $(shell go env GOOS)_$(shell go env GOARCH)
LIB := lib/$(PLATFORM)/libfire_flower_ffi.a
TARGET := $(or $(CARGO_TARGET_DIR),ffi/target)

.PHONY: lib header test

lib:
	cd ffi && cargo build --release --locked
	mkdir -p $(dir $(LIB))
	cp $(TARGET)/release/libfire_flower_ffi.a $(LIB)
	strip -S $(LIB)

# Depois de mudar a ABI.
header:
	cd ffi && FF_UPDATE_HEADER=1 cargo test --release --test header

test: lib
	cd ffi && cargo test --release --locked
	go vet ./...
	go test -race ./...

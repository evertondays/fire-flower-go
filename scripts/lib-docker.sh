#!/bin/sh
# scripts/lib.sh dentro de uma imagem com as ferramentas da plataforma: é assim
# que se compila o que vai para os outros. A glibc antiga do Debian 11 (2.31) faz
# a biblioteca servir em sistemas dela em diante. Ele saiu de suporte: os pacotes
# vêm de uma data fixa do snapshot.debian.org.
#
#   scripts/lib-docker.sh linux_amd64
#
# Linux sai na arquitetura desta máquina; windows_amd64 é compilação cruzada; para
# o macOS, só num Mac. JOBS limita as compilações em paralelo (o RocksDB usa muita
# memória).
set -eu
platform=$1
cd "$(dirname "$0")/.."

case $platform in
*_musl)
	image=fire-flower-libs-alpine
	docker build -q -t $image - <<-'DOCKERFILE'
		FROM rust:1.90-alpine
		RUN apk add --no-cache g++ make linux-headers clang20-dev binutils
	DOCKERFILE
	;;
windows_*)
	# Um MinGW atual e com a UCRT, a biblioteca C dos ambientes de hoje (MSYS2,
	# WinLibs): os objetos C++ da antiga, a msvcrt, não ligam neles.
	image=fire-flower-libs-windows
	docker build -q -t $image - <<-'DOCKERFILE'
		FROM rust:1.90-trixie
		RUN apt-get update && apt-get install -y --no-install-recommends clang libclang-dev g++-mingw-w64-ucrt64 \
			&& rustup target add x86_64-pc-windows-gnu
	DOCKERFILE
	;;
linux_*)
	image=fire-flower-libs-debian
	docker build -q -t $image - <<-'DOCKERFILE'
		FROM rust:1.90-bullseye
		RUN rm -rf /etc/apt/sources.list /etc/apt/sources.list.d \
			&& for repo in "debian bullseye" "debian-security bullseye-security"; do \
				set -- $repo; \
				echo "deb [check-valid-until=no] http://snapshot.debian.org/archive/$1/20260801T000000Z $2 main"; \
			done > /etc/apt/sources.list \
			&& apt-get -o Acquire::Retries=5 update \
			&& apt-get -o Acquire::Retries=5 install -y --no-install-recommends clang libclang-dev
	DOCKERFILE
	;;
*) echo "sem imagem para $platform: use scripts/lib.sh" >&2; exit 2 ;;
esac

# As pastas do cargo ficam em ffi/target, para a próxima vez ser rápida.
cache=ffi/target/docker/$platform
mkdir -p "$cache/home" "$cache/target"
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/src" -w /src \
	-e CARGO_HOME="/src/$cache/home" -e CARGO_TARGET_DIR="/src/$cache/target" \
	-e CARGO_BUILD_JOBS="${JOBS:-4}" -e NUM_JOBS="${JOBS:-4}" \
	$image scripts/lib.sh "$platform"

#!/bin/sh
# Compila a biblioteca nativa de uma plataforma em lib/<plataforma>/.
#
#   scripts/lib.sh linux_amd64
#
# Usa as ferramentas do ambiente atual; scripts/lib-docker.sh traz as que faltam.
# Plataformas: linux_amd64, linux_arm64, linux_amd64_musl, linux_arm64_musl,
# darwin_amd64, darwin_arm64 e windows_amd64.
set -eu
platform=$1
cd "$(dirname "$0")/.."

case $platform in
linux_amd64) rust=x86_64-unknown-linux-gnu ;;
linux_arm64) rust=aarch64-unknown-linux-gnu ;;
linux_amd64_musl) rust=x86_64-unknown-linux-musl ;;
linux_arm64_musl) rust=aarch64-unknown-linux-musl ;;
darwin_amd64) rust=x86_64-apple-darwin ;;
darwin_arm64) rust=aarch64-apple-darwin ;;
windows_amd64) rust=x86_64-pc-windows-gnu ;;
*) echo "plataforma desconhecida: $platform" >&2; exit 2 ;;
esac

target=${CARGO_TARGET_DIR:-$PWD/ffi/target}
out=release
set --
if [ "$rust" != "$(rustc -vV | sed -n 's/^host: //p')" ]; then
	set -- --target "$rust"
	out=$rust/release
fi
objcopy=objcopy ar=ar nm=nm
case $platform in
# Sem isto, a biblioteca traz a própria cópia da musl, e o bindgen não consegue
# carregar a libclang.
*_musl) export RUSTFLAGS="-C target-feature=-crt-static" ;;
# As mesmas versões mínimas que o Go exige.
darwin_*) export MACOSX_DEPLOYMENT_TARGET=12.0 ;;
windows_*)
	# No MinGW, o destrutor de uma variável de thread roda depois de a memória dela
	# ser liberada, e o do PerfContext do RocksDB corrompia o heap quando uma
	# thread terminava. Os contadores dele não são usados aqui.
	export CXXFLAGS_x86_64_pc_windows_gnu=-DNPERF_CONTEXT
	mingw=x86_64-w64-mingw32ucrt
	if command -v $mingw-g++ >/dev/null; then
		export CC_x86_64_pc_windows_gnu=$mingw-gcc CXX_x86_64_pc_windows_gnu=$mingw-g++
		export AR_x86_64_pc_windows_gnu=$mingw-ar BINDGEN_EXTRA_CLANG_ARGS_x86_64_pc_windows_gnu=-I/usr/$mingw/include
		objcopy=$mingw-objcopy ar=$mingw-ar nm=$mingw-nm
	fi
	;;
esac

(cd ffi && CARGO_TARGET_DIR=$target cargo build --release --locked "$@")
mkdir -p "lib/$platform"
lib=lib/$platform/libfire_flower_ffi.a
cp "$target/$out/libfire_flower_ffi.a" "$lib"

# Fora os símbolos de depuração e o bitcode do LLVM que vem com a biblioteca
# padrão do Rust: ninguém o usa, e o Go 1.26.11 recusa ligar uma biblioteca que o
# tenha ("disallowed LTO section").
case $platform in
# No Windows, arquivos só de depuração ficariam vazios, e o objcopy não aceita.
windows_*)
	$ar t "$lib" | { grep '\.dwo$' || true; } | sort -u | xargs -r $ar d "$lib"
	# Nenhum outro destrutor assim. O agg_merge fica de fora: o fire-flower não o
	# usa, e a variável só existe na thread que o usar.
	if $nm -A "$lib" 2>/dev/null | grep '__cxa_thread_atexit' | grep -v 'agg_merge'; then
		echo "destrutor de variável de thread no Windows: ver o comentário do NPERF_CONTEXT" >&2
		exit 1
	fi
	;;
esac
case $platform in
darwin_*) strip -S "$lib" ;;
*) $objcopy --strip-debug --remove-section .llvmbc --remove-section .llvmcmd "$lib" ;;
esac
ls -l "$lib"

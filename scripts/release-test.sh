#!/bin/sh
# Faz `go get` da versão montada em dist/ e roda um exemplo numa imagem do Go,
# sem Rust e sem acesso ao repositório: o que quem usa o pacote vai fazer.
#
#   scripts/release-test.sh golang:1.27
#   scripts/release-test.sh golang:1.27-alpine -tags=musl
set -eu
image=$1
shift
cd "$(dirname "$0")/.."
version=$(cat dist/.release)

# O proxy é a única origem: um módulo que falte nele dá erro.
docker run --rm -v "$PWD/dist/proxy:/proxy:ro" -v "$PWD/examples/basic:/example:ro" \
	-e GOPROXY=file:///proxy -e GOSUMDB=off -e GOTOOLCHAIN=local -e GOFLAGS="$*" "$image" sh -euc '
	if command -v apk >/dev/null; then apk add --no-cache g++ >/dev/null; fi
	if command -v cargo; then echo "a imagem tem Rust" >&2; exit 1; fi
	mkdir /tmp/app && cd /tmp/app
	go mod init exemplo.com/app
	go get github.com/evertondays/fire-flower-go@'"$version"'
	cp /example/main.go .
	go run . | tee /tmp/out
	grep -q "1 terra.md" /tmp/out

	# Num CI ou num Dockerfile, com o go.mod pronto, só a plataforma usada desce.
	go clean -modcache
	go build -o app .
	ls /go/pkg/mod/github.com/evertondays/fire-flower-go-libs
	test "$(ls /go/pkg/mod/github.com/evertondays/fire-flower-go-libs | wc -l)" = 1

	go mod vendor
	go run -mod=vendor . | grep -q "1 terra.md"
	echo "go get, go build e go mod vendor: certo"
'

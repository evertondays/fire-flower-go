module github.com/evertondays/fire-flower-go

go 1.26

// As bibliotecas nativas, uma por plataforma. `go build` só baixa a que usa;
// `go get` e `go mod tidy` baixam todas.
require (
	github.com/evertondays/fire-flower-go-libs/darwin_amd64 v0.0.0
	github.com/evertondays/fire-flower-go-libs/darwin_arm64 v0.0.0
	github.com/evertondays/fire-flower-go-libs/linux_amd64 v0.0.0
	github.com/evertondays/fire-flower-go-libs/linux_amd64_musl v0.0.0
	github.com/evertondays/fire-flower-go-libs/linux_arm64 v0.0.0
	github.com/evertondays/fire-flower-go-libs/linux_arm64_musl v0.0.0
	github.com/evertondays/fire-flower-go-libs/windows_amd64 v0.0.0
)

// Ainda não publicadas: valem as pastas daqui, que `make lib` preenche. O
// scripts/release tira estas linhas da versão publicada.
replace (
	github.com/evertondays/fire-flower-go-libs/darwin_amd64 => ./lib/darwin_amd64
	github.com/evertondays/fire-flower-go-libs/darwin_arm64 => ./lib/darwin_arm64
	github.com/evertondays/fire-flower-go-libs/linux_amd64 => ./lib/linux_amd64
	github.com/evertondays/fire-flower-go-libs/linux_amd64_musl => ./lib/linux_amd64_musl
	github.com/evertondays/fire-flower-go-libs/linux_arm64 => ./lib/linux_arm64
	github.com/evertondays/fire-flower-go-libs/linux_arm64_musl => ./lib/linux_arm64_musl
	github.com/evertondays/fire-flower-go-libs/windows_amd64 => ./lib/windows_amd64
)

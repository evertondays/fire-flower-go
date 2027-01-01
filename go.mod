module github.com/evertondays/fire-flower-go

go 1.26

// As bibliotecas nativas, uma por plataforma. `go build` só baixa a que usa;
// `go get` e `go mod tidy` baixam todas. Aqui, `make lib` compila a da máquina e a
// põe no go.work, que vale no lugar da publicada.
require (
	github.com/evertondays/fire-flower-go-libs/darwin_amd64 v0.1.0
	github.com/evertondays/fire-flower-go-libs/darwin_arm64 v0.1.0
	github.com/evertondays/fire-flower-go-libs/linux_amd64 v0.1.0
	github.com/evertondays/fire-flower-go-libs/linux_amd64_musl v0.1.0
	github.com/evertondays/fire-flower-go-libs/linux_arm64 v0.1.0
	github.com/evertondays/fire-flower-go-libs/linux_arm64_musl v0.1.0
	github.com/evertondays/fire-flower-go-libs/windows_amd64 v0.1.0
)

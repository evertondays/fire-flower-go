package fireflower

// Error é um erro do fire-flower. Code é estável entre versões e igual nas
// outras linguagens (FF_BUSY, FF_OPEN…); Message é para pessoas.
//
// Para decidir pelo tipo, use errors.Is com um dos Err* deste pacote.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Is compara pelo código: errors.Is(err, ErrBusy).
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

var (
	// ErrDB é um erro do RocksDB (disco cheio, por exemplo).
	ErrDB = &Error{"FF_DB", "erro do RocksDB"}
	// ErrCorrupt é um índice que não pôde ser lido.
	ErrCorrupt = &Error{"FF_CORRUPT", "índice corrompido"}
	// ErrConfig é uma opção que não combina com a gravada no banco.
	ErrConfig = &Error{"FF_CONFIG", "config incompatível"}
	// ErrOpen é um banco que não abriu: não existe, ou outro o tem aberto
	// para escrita.
	ErrOpen = &Error{"FF_OPEN", "o banco não abriu"}
	// ErrReadOnly é uma gravação num banco aberto com WithReadOnly.
	ErrReadOnly = &Error{"FF_READ_ONLY", "banco aberto só para leitura"}
	// ErrBusy é TryBatch com outro lote aberto.
	ErrBusy = &Error{"FF_BUSY", "outro lote está aberto"}
	// ErrClosed é o uso de um Engine fechado.
	ErrClosed = &Error{"FF_CLOSED", "o banco foi fechado"}
	// ErrDuplicate é um ID externo que já pertence a outro documento.
	ErrDuplicate = &Error{"FF_DUPLICATE", "ID externo repetido"}
	// ErrInvalidID é um ID externo vazio ou com mais de 512 bytes.
	ErrInvalidID = &Error{"FF_INVALID_ID", "ID externo inválido"}
	// ErrArgument é um argumento inválido (texto que não é UTF-8, documento
	// sem ID, idioma desconhecido).
	ErrArgument = &Error{"FF_ARGUMENT", "argumento inválido"}
	// ErrPanic é um pânico do Rust, pego na fronteira.
	ErrPanic = &Error{"FF_PANIC", "pânico na biblioteca"}
	// ErrBatchDone é o uso de um lote depois de Commit ou Discard.
	ErrBatchDone = &Error{"FF_BATCH_DONE", "o lote já terminou"}
)

// codeName é o nome estável de um código da ABI (ver ffi/src/lib.rs).
func codeName(code int32) string {
	names := [...]string{
		1: "FF_DB", 2: "FF_CORRUPT", 3: "FF_CONFIG", 4: "FF_OPEN", 5: "FF_READ_ONLY", 6: "FF_BUSY",
		7: "FF_CLOSED", 8: "FF_DUPLICATE", 9: "FF_INVALID_ID", 10: "FF_ARGUMENT", 11: "FF_PANIC",
	}
	if code > 0 && int(code) < len(names) {
		return names[code]
	}
	return "FF_UNKNOWN"
}

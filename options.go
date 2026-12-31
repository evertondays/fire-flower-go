package fireflower

// options é o que vai em JSON para ff_open (ffi/src/options.rs). Ponteiros
// nulos ficam no padrão do core, ou no que está gravado no banco.
type options struct {
	Languages       *[]string `json:"languages,omitempty"`
	Positions       *bool     `json:"positions,omitempty"`
	Stemming        *string   `json:"stemming,omitempty"`
	Inflections     *string   `json:"inflections,omitempty"`
	BlockCacheBytes *uint64   `json:"block_cache_bytes,omitempty"`
	CreateIfMissing *bool     `json:"create_if_missing,omitempty"`
	ReadOnly        bool      `json:"read_only,omitempty"`
	Typos           bool      `json:"typos,omitempty"`
}

// Option configura Open.
type Option func(*options)

// WithLanguages escolhe os idiomas das stopwords ("pt", "en") de um banco
// novo; sem argumentos, nenhuma stopword. O padrão é português e inglês. Fica
// gravado: abrir depois com outros idiomas dá ErrConfig.
func WithLanguages(codes ...string) Option {
	return func(o *options) {
		languages := append([]string{}, codes...)
		o.Languages = &languages
	}
}

// WithPositions diz se um banco novo grava posições, que a busca por frase usa
// (padrão: sim). Fica gravado no banco.
func WithPositions(on bool) Option { return func(o *options) { o.Positions = &on } }

// WithStemming reduz as palavras ao radical num banco novo: "pt-plural"
// ("planetas" acha "Planeta"), "pt", "en-plural", "en" ou "none" (o padrão).
// Fica gravado no banco.
func WithStemming(code string) Option { return func(o *options) { o.Stemming = &code } }

// WithInflections soma as flexões na consulta, com peso menor que a palavra
// exata. Os códigos são os de WithStemming, e os dois não combinam. Fica gravado
// no banco.
func WithInflections(code string) Option { return func(o *options) { o.Inflections = &code } }

// WithBlockCache é a memória do cache de blocos, em bytes (padrão: 256 MB, ou
// 32 MB com WithReadOnly).
func WithBlockCache(bytes uint64) Option { return func(o *options) { o.BlockCacheBytes = &bytes } }

// WithCreateIfMissing diz se Open cria o banco quando a pasta não tem um
// (padrão: sim; nunca com WithReadOnly).
func WithCreateIfMissing(on bool) Option { return func(o *options) { o.CreateIfMissing = &on } }

// WithReadOnly abre só para leitura, ao lado do processo que grava. A visão é a
// do momento da abertura.
func WithReadOnly() Option { return func(o *options) { o.ReadOnly = true } }

// WithTypos corrige erros de digitação: uma palavra que não está no índice soma
// as que estão a um erro dela. TopHits.Corrections diz o que foi corrigido.
func WithTypos() Option { return func(o *options) { o.Typos = true } }

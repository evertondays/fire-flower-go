//! ABI C do fire-flower, a fronteira do pacote Go.
//!
//! Regras de toda função que pode falhar:
//! - devolve um código (`FF_OK` é 0) e escreve o resultado nos parâmetros de
//!   saída;
//! - `out` recebe os dados de tamanho variável ou, num erro, a mensagem. Quem
//!   chama libera com `ff_buf_free`. Nada fica numa variável por thread: uma
//!   goroutine pode trocar de thread entre duas chamadas;
//! - um pânico vira `FF_PANIC`, em vez de derrubar o processo.
//!
//! Textos entram como ponteiro e tamanho, em UTF-8, e só são lidos durante a
//! chamada. O cabeçalho (`include/fire_flower.h`) é gerado daqui: ver
//! `tests/header.rs`.
#![allow(non_camel_case_types)]

use std::ops::Deref;
use std::panic::{AssertUnwindSafe, catch_unwind};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use fire_flower::{Engine, Error, OwnedBatch, Reader};

mod options;
mod strings;

pub use strings::{ff_buf, ff_ids};

use strings::{Payload, text};

/// Muda quando uma assinatura ou um formato daqui muda. O pacote Go confere na
/// abertura se a biblioteca ligada é a dele.
pub const FF_ABI_VERSION: u32 = 2;

pub const FF_OK: i32 = 0;
pub const FF_DB: i32 = 1;
pub const FF_CORRUPT: i32 = 2;
pub const FF_CONFIG: i32 = 3;
pub const FF_OPEN: i32 = 4;
pub const FF_READ_ONLY: i32 = 5;
pub const FF_BUSY: i32 = 6;
pub const FF_CLOSED: i32 = 7;
pub const FF_DUPLICATE: i32 = 8;
pub const FF_INVALID_ID: i32 = 9;
pub const FF_ARGUMENT: i32 = 10;
pub const FF_PANIC: i32 = 11;
/// Um erro do core que esta ABI ainda não conhece.
pub const FF_UNKNOWN: i32 = 12;

/// Em `ff_search_top`: traz os rótulos dos resultados.
pub const FF_WITH_LABELS: u32 = 1;
/// Em `ff_search_top`: traz os IDs externos dos resultados.
pub const FF_WITH_EXTERNAL_IDS: u32 = 2;

/// Um banco aberto. Pode ser usado por várias threads ao mesmo tempo.
pub struct ff_engine(Backend);

/// O que um handle abre. A diferença de tamanho não pesa: há um por banco
/// aberto, já no heap.
#[allow(clippy::large_enum_variant)]
pub(crate) enum Backend {
    Writer(Arc<Engine>),
    /// Só leitura: `ff_refresh` troca a instância quando o banco muda, uma troca
    /// por vez (`swapping`).
    Reader { reader: Reader, swapping: Mutex<()> },
}

/// A instância que uma chamada usa do começo ao fim, mesmo que uma reabertura
/// aconteça no meio dela.
enum Current<'a> {
    Writer(&'a Arc<Engine>),
    Reader(Arc<Engine>),
}

impl Deref for Current<'_> {
    type Target = Arc<Engine>;

    fn deref(&self) -> &Arc<Engine> {
        match self {
            Current::Writer(engine) => engine,
            Current::Reader(engine) => engine,
        }
    }
}

impl ff_engine {
    /// Uma vez por chamada: duas podem ver momentos diferentes do banco.
    fn current(&self) -> Current<'_> {
        match &self.0 {
            Backend::Writer(engine) => Current::Writer(engine),
            Backend::Reader { reader, .. } => Current::Reader(reader.engine()),
        }
    }
}

/// Um lote aberto. Pode mudar de thread, mas só uma o usa por vez.
pub struct ff_batch(OwnedBatch);

#[repr(C)]
#[derive(Clone, Copy, Debug, Default)]
pub struct ff_hit {
    pub id: u64,
    pub score: f64,
}

/// Quantos resultados `ff_search_top` escreveu e quantos casaram ao todo.
#[repr(C)]
#[derive(Clone, Copy, Debug, Default)]
pub struct ff_top {
    pub len: usize,
    pub total: u64,
}

#[repr(C)]
#[derive(Clone, Copy, Debug, Default)]
pub struct ff_commit_stats {
    pub docs: u64,
    pub replaced: u64,
    pub deleted: u64,
    pub seconds: f64,
}

#[repr(C)]
#[derive(Clone, Copy, Debug, Default)]
pub struct ff_compact_stats {
    pub purged: u64,
    pub emptied_words: u64,
}

#[repr(C)]
#[derive(Clone, Copy, Debug, Default)]
pub struct ff_index_stats {
    pub doc_count: u64,
    pub total_len: u64,
    pub total_title_len: u64,
}

/// Um erro a caminho da fronteira: o código e a mensagem.
struct Failure(i32, String);

type Outcome<T = ()> = Result<T, Failure>;

impl Failure {
    fn argument(message: impl Into<String>) -> Self {
        Failure(FF_ARGUMENT, message.into())
    }
}

impl From<Error> for Failure {
    fn from(e: Error) -> Self {
        let code = match e.code() {
            "FF_DB" => FF_DB,
            "FF_CORRUPT" => FF_CORRUPT,
            "FF_CONFIG" => FF_CONFIG,
            "FF_OPEN" => FF_OPEN,
            "FF_READ_ONLY" => FF_READ_ONLY,
            "FF_BUSY" => FF_BUSY,
            "FF_CLOSED" => FF_CLOSED,
            "FF_DUPLICATE" => FF_DUPLICATE,
            "FF_INVALID_ID" => FF_INVALID_ID,
            _ => FF_UNKNOWN,
        };
        Failure(code, e.to_string())
    }
}

/// Roda `f` e traduz o resultado: o que ela devolver vai para `out`, e um erro
/// ou pânico deixa a mensagem lá.
///
/// # Safety
/// `out` aponta para um `ff_buf` gravável.
unsafe fn guard(out: *mut ff_buf, f: impl FnOnce() -> Outcome<ff_buf>) -> i32 {
    // Um pânico pode deixar um lote pela metade: quem chama o descarta (ver
    // `Batch.check` no Go). O motor em si só muda no commit, que é atômico.
    let result = catch_unwind(AssertUnwindSafe(f)).unwrap_or_else(|panic| {
        let message = panic
            .downcast_ref::<&str>()
            .map(|s| s.to_string())
            .or_else(|| panic.downcast_ref::<String>().cloned())
            .unwrap_or_else(|| "pânico sem mensagem".into());
        Err(Failure(FF_PANIC, message))
    });
    let (code, buf) = match result {
        Ok(buf) => (FF_OK, buf),
        Err(Failure(code, message)) => (code, ff_buf::from(message.into_bytes())),
    };
    // SAFETY: garantido por quem chama.
    unsafe { out.write(buf) };
    code
}

#[unsafe(no_mangle)]
pub extern "C" fn ff_abi_version() -> u32 {
    FF_ABI_VERSION
}

/// O formato de banco que esta biblioteca lê e grava.
#[unsafe(no_mangle)]
pub extern "C" fn ff_format_version() -> u64 {
    fire_flower::FORMAT_VERSION
}

/// Abre um banco. `options` é um objeto JSON (ver `options.rs`); vazio usa os
/// padrões. Feche com `ff_close`.
///
/// # Safety
/// Ponteiros válidos pelos tamanhos dados; `engine` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_open(
    path: *const u8,
    path_len: usize,
    options: *const u8,
    options_len: usize,
    engine: *mut *mut ff_engine,
    out: *mut ff_buf,
) -> i32 {
    unsafe {
        guard(out, || {
            let path = text(path, path_len, "caminho")?;
            let backend = options::open(path, text(options, options_len, "opções")?)?;
            engine.write(Box::into_raw(Box::new(ff_engine(backend))));
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Solta o banco. Um lote ainda aberto o mantém aberto até ser liberado.
///
/// # Safety
/// `engine` veio de `ff_open`, nenhuma chamada o está usando, e ele não é usado
/// depois.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_close(engine: *mut ff_engine) {
    if !engine.is_null() {
        let engine = unsafe { Box::from_raw(engine) };
        let _ = catch_unwind(AssertUnwindSafe(|| drop(engine)));
    }
}

/// Quanto `ff_refresh` espera as chamadas que ainda usam a instância antiga.
const OLD_INSTANCE_WAIT: Duration = Duration::from_secs(1);

/// Num banco aberto só para leitura, confere se outro processo gravou e, se
/// gravou, passa a ler o estado novo; `changed` diz se passou. Reabrir repete o
/// WAL (~12 ms por MB); as outras chamadas continuam na instância antiga até a
/// nova estar pronta. Num erro, a antiga continua valendo.
///
/// Num banco aberto para escrita não faz nada: ele já vê tudo.
///
/// # Safety
/// `engine` aberto; `changed` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_refresh(engine: *const ff_engine, changed: *mut bool, out: *mut ff_buf) -> i32 {
    unsafe {
        guard(out, || {
            let Backend::Reader { reader, swapping } = &(*engine).0 else {
                changed.write(false);
                return Ok(ff_buf::EMPTY);
            };
            // Sem a trava, duas trocas juntas segurariam a mesma instância
            // antiga e esperariam uma pela outra.
            let lock = swapping.lock().unwrap_or_else(|e| e.into_inner());
            let old = reader.engine();
            let reopened = reader.refresh_now()?;
            drop(lock);
            changed.write(reopened);
            if reopened {
                // Quem solta a instância por último a fecha. Que seja esta
                // chamada, e não uma busca.
                let started = Instant::now();
                while Arc::strong_count(&old) > 1 && started.elapsed() < OLD_INSTANCE_WAIT {
                    std::thread::sleep(Duration::from_millis(1));
                }
            }
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Os `k` mais relevantes em `hits` (cabem `k`). `out` só vem preenchido se
/// houver o que dizer além das notas; as partes, nesta ordem:
/// - com `FF_WITH_LABELS`, um texto por resultado (ausente se não tem rótulo);
/// - com `FF_WITH_EXTERNAL_IDS`, um texto por resultado;
/// - se a busca corrigiu palavras, até o fim: a palavra digitada, a quantidade
///   de correções (`u32`) e cada correção.
///
/// Tudo é lido da mesma instância do banco, numa chamada só.
///
/// # Safety
/// Ponteiros válidos pelos tamanhos dados; `hits`, por `k` elementos.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_search_top(
    engine: *const ff_engine,
    query: *const u8,
    query_len: usize,
    k: usize,
    flags: u32,
    hits: *mut ff_hit,
    top: *mut ff_top,
    out: *mut ff_buf,
) -> i32 {
    unsafe {
        guard(out, || {
            let engine = (*engine).current();
            let found = engine.search_ranked(text(query, query_len, "consulta")?, k)?;
            for (i, hit) in found.hits.iter().take(k).enumerate() {
                hits.add(i).write(ff_hit { id: hit.doc, score: hit.score });
            }
            top.write(ff_top { len: found.hits.len().min(k), total: found.total as u64 });
            let extras = flags & (FF_WITH_LABELS | FF_WITH_EXTERNAL_IDS);
            if extras == 0 && found.corrections.is_empty() {
                return Ok(ff_buf::EMPTY);
            }
            let mut payload = Payload::default();
            if extras != 0 {
                let docs: Vec<u64> = found.hits.iter().map(|h| h.doc).collect();
                if flags & FF_WITH_LABELS != 0 {
                    payload.optional_strings(&engine.labels(&docs)?)?;
                }
                if flags & FF_WITH_EXTERNAL_IDS != 0 {
                    payload.optional_strings(&engine.external_ids(&docs)?)?;
                }
            }
            for correction in &found.corrections {
                payload.string(&correction.from)?;
                payload.count(correction.to.len())?;
                for word in &correction.to {
                    payload.string(word)?;
                }
            }
            Ok(payload.into())
        })
    }
}

/// Todos os documentos que casam, em ordem de ID. Libere com `ff_ids_free`.
///
/// # Safety
/// Ponteiros válidos pelos tamanhos dados; `ids` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_search(
    engine: *const ff_engine,
    query: *const u8,
    query_len: usize,
    ids: *mut ff_ids,
    out: *mut ff_buf,
) -> i32 {
    unsafe {
        guard(out, || {
            let found = (*engine).current().search(text(query, query_len, "consulta")?)?;
            ids.write(ff_ids::from(found));
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Até `limit` palavras do índice que começam com `prefix`, em `out`.
///
/// # Safety
/// Ponteiros válidos pelos tamanhos dados; `out` gravável.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_suggest(
    engine: *const ff_engine,
    prefix: *const u8,
    prefix_len: usize,
    limit: usize,
    out: *mut ff_buf,
) -> i32 {
    unsafe {
        guard(out, || {
            let mut payload = Payload::default();
            for word in (*engine).current().suggest(text(prefix, prefix_len, "prefixo")?, limit)? {
                payload.string(&word)?;
            }
            Ok(payload.into())
        })
    }
}

/// Os rótulos de `n` documentos em `out`, na mesma ordem.
///
/// # Safety
/// `ids` válido por `n` elementos; `out` gravável.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_labels(engine: *const ff_engine, ids: *const u64, n: usize, out: *mut ff_buf) -> i32 {
    unsafe {
        guard(out, || {
            let mut payload = Payload::default();
            payload.optional_strings(&(*engine).current().labels(strings::slice(ids, n))?)?;
            Ok(payload.into())
        })
    }
}

/// Os IDs externos de `n` documentos em `out`, na mesma ordem.
///
/// # Safety
/// `ids` válido por `n` elementos; `out` gravável.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_external_ids(engine: *const ff_engine, ids: *const u64, n: usize, out: *mut ff_buf) -> i32 {
    unsafe {
        guard(out, || {
            let mut payload = Payload::default();
            payload.optional_strings(&(*engine).current().external_ids(strings::slice(ids, n))?)?;
            Ok(payload.into())
        })
    }
}

/// O documento dono de um ID externo. `found` diz se há um.
///
/// # Safety
/// Ponteiros válidos pelos tamanhos dados; `id`, `found` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_doc_by_external_id(
    engine: *const ff_engine,
    external_id: *const u8,
    external_id_len: usize,
    id: *mut u64,
    found: *mut bool,
    out: *mut ff_buf,
) -> i32 {
    unsafe {
        guard(out, || {
            let doc = (*engine).current().doc_by_external_id(text(external_id, external_id_len, "ID externo")?)?;
            found.write(doc.is_some());
            id.write(doc.unwrap_or_default());
            Ok(ff_buf::EMPTY)
        })
    }
}

/// # Safety
/// `engine` aberto; `found` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_contains(engine: *const ff_engine, id: u64, found: *mut bool, out: *mut ff_buf) -> i32 {
    unsafe {
        guard(out, || {
            found.write((*engine).current().contains(id)?);
            Ok(ff_buf::EMPTY)
        })
    }
}

/// # Safety
/// `engine` aberto; `stats` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_stats(engine: *const ff_engine, stats: *mut ff_index_stats, out: *mut ff_buf) -> i32 {
    unsafe {
        guard(out, || {
            let s = (*engine).current().stats()?;
            stats.write(ff_index_stats {
                doc_count: s.doc_count,
                total_len: s.total_len,
                total_title_len: s.total_title_len,
            });
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Compacta o banco. No fim espera um lote aberto terminar: não chame na mesma
/// thread que segura um.
///
/// # Safety
/// `engine` aberto; `stats` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_compact(engine: *const ff_engine, stats: *mut ff_compact_stats, out: *mut ff_buf) -> i32 {
    unsafe {
        guard(out, || {
            let s = (*engine).current().compact()?;
            stats.write(ff_compact_stats { purged: s.purged as u64, emptied_words: s.emptied_words as u64 });
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Abre um lote. Com outro aberto, `wait` espera; sem `wait`, dá `FF_BUSY`.
/// Termine com `ff_batch_commit` ou `ff_batch_free`.
///
/// # Safety
/// `engine` aberto; `batch` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_batch_begin(
    engine: *const ff_engine,
    wait: bool,
    batch: *mut *mut ff_batch,
    out: *mut ff_buf,
) -> i32 {
    unsafe {
        guard(out, || {
            let engine = (*engine).current();
            // O core só recusa no commit; aqui, antes de analisar os documentos.
            if engine.is_read_only() {
                return Err(Error::ReadOnly.into());
            }
            let open = if wait { engine.owned_batch() } else { engine.try_owned_batch()? };
            batch.write(Box::into_raw(Box::new(ff_batch(open))));
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Adiciona ou substitui um documento. Com `has_id`, sob `*id`; sem, sob o
/// documento dono do ID externo (ou um ID novo, se ele não tem dono). `*id` sai
/// com o ID usado. `label` e `external_id` nulos são ausentes.
///
/// Um erro não deixa nada deste documento no lote; o lote continua valendo.
///
/// # Safety
/// Ponteiros válidos pelos tamanhos dados; `id` legível e gravável.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_batch_add(
    batch: *mut ff_batch,
    has_id: bool,
    id: *mut u64,
    title: *const u8,
    title_len: usize,
    body: *const u8,
    body_len: usize,
    label: *const u8,
    label_len: usize,
    external_id: *const u8,
    external_id_len: usize,
    out: *mut ff_buf,
) -> i32 {
    unsafe {
        guard(out, || {
            let batch = &mut (*batch).0;
            // Todo argumento é conferido antes de o lote mudar.
            let title = text(title, title_len, "título")?;
            let body = text(body, body_len, "texto")?;
            let label = if label.is_null() { None } else { Some(text(label, label_len, "rótulo")?) };
            let external_id =
                if external_id.is_null() { None } else { Some(text(external_id, external_id_len, "ID externo")?) };
            let doc = match (has_id, external_id) {
                (true, external_id) => {
                    // O ID externo primeiro: é ele que pode ser recusado.
                    if let Some(external_id) = external_id {
                        batch.set_external_id(*id, external_id)?;
                    }
                    batch.add_titled(*id, title, body)?;
                    *id
                }
                (false, Some(external_id)) => batch.add_with_external_id(external_id, title, body)?,
                (false, None) => return Err(Failure::argument("o documento precisa de um ID ou de um ID externo")),
            };
            if let Some(label) = label {
                batch.set_label(doc, label);
            }
            id.write(doc);
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Remove um documento; um ID que não existe não faz nada.
///
/// # Safety
/// `batch` aberto; `out` gravável.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_batch_delete(batch: *mut ff_batch, id: u64, out: *mut ff_buf) -> i32 {
    unsafe {
        guard(out, || {
            (*batch).0.delete_document(id)?;
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Remove o documento dono do ID externo. `found` diz se havia um.
///
/// # Safety
/// Ponteiros válidos pelos tamanhos dados; `found` e `out`, graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_batch_delete_external(
    batch: *mut ff_batch,
    external_id: *const u8,
    external_id_len: usize,
    found: *mut bool,
    out: *mut ff_buf,
) -> i32 {
    unsafe {
        guard(out, || {
            let doc = (*batch).0.delete_by_external_id(text(external_id, external_id_len, "ID externo")?)?;
            found.write(doc.is_some());
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Grava o lote de uma vez, atomicamente, e o libera, com ou sem erro.
///
/// # Safety
/// `batch` veio de `ff_batch_begin` e não é usado depois; `stats` e `out`,
/// graváveis.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_batch_commit(batch: *mut ff_batch, stats: *mut ff_commit_stats, out: *mut ff_buf) -> i32 {
    unsafe {
        guard(out, || {
            let s = Box::from_raw(batch).0.commit_with_stats()?;
            stats.write(ff_commit_stats {
                docs: s.docs as u64,
                replaced: s.replaced as u64,
                deleted: s.deleted as u64,
                seconds: s.total_secs,
            });
            Ok(ff_buf::EMPTY)
        })
    }
}

/// Descarta o lote sem gravar nada.
///
/// # Safety
/// `batch` veio de `ff_batch_begin` e não é usado depois.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_batch_free(batch: *mut ff_batch) {
    if !batch.is_null() {
        let batch = unsafe { Box::from_raw(batch) };
        let _ = catch_unwind(AssertUnwindSafe(|| drop(batch)));
    }
}

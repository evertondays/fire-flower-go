//! O que cruza a fronteira com tamanho variável: textos de entrada, e os
//! buffers de saída que o Rust aloca e quem chama devolve.

use std::ptr;

use crate::{Failure, Outcome};

/// Bytes alocados aqui. Vazio tem `ptr` nulo e não precisa ser liberado.
///
/// Quando leva textos, cada um é o tamanho (`u32`, na ordem de bytes da
/// máquina) seguido dos bytes; o tamanho `UINT32_MAX` é um texto ausente.
#[repr(C)]
#[derive(Debug)]
pub struct ff_buf {
    pub ptr: *mut u8,
    pub len: usize,
}

/// IDs de documentos alocados aqui. Vazio tem `ptr` nulo.
#[repr(C)]
#[derive(Debug)]
pub struct ff_ids {
    pub ptr: *mut u64,
    pub len: usize,
}

/// `v` como ponteiro e tamanho, para [`free`].
fn leak<T>(v: Vec<T>) -> (*mut T, usize) {
    if v.is_empty() {
        return (ptr::null_mut(), 0);
    }
    let len = v.len();
    (Box::into_raw(v.into_boxed_slice()).cast(), len)
}

/// # Safety
/// O par veio de [`leak`] e não é usado depois.
unsafe fn free<T>(ptr: *mut T, len: usize) {
    if !ptr.is_null() {
        drop(unsafe { Box::from_raw(ptr::slice_from_raw_parts_mut(ptr, len)) });
    }
}

impl ff_buf {
    pub(crate) const EMPTY: Self = Self { ptr: ptr::null_mut(), len: 0 };
}

impl From<Vec<u8>> for ff_buf {
    fn from(v: Vec<u8>) -> Self {
        let (ptr, len) = leak(v);
        Self { ptr, len }
    }
}

impl From<Vec<u64>> for ff_ids {
    fn from(v: Vec<u64>) -> Self {
        let (ptr, len) = leak(v);
        Self { ptr, len }
    }
}

/// # Safety
/// `buf` veio de uma função daqui e não é usado depois.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_buf_free(buf: ff_buf) {
    unsafe { free(buf.ptr, buf.len) };
}

/// # Safety
/// `ids` veio de `ff_search` e não é usado depois.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn ff_ids_free(ids: ff_ids) {
    unsafe { free(ids.ptr, ids.len) };
}

/// Um vetor recebido; com tamanho zero o ponteiro pode ser nulo.
///
/// # Safety
/// `ptr` válido por `len` elementos durante a chamada.
pub(crate) unsafe fn slice<'a, T>(ptr: *const T, len: usize) -> &'a [T] {
    if len == 0 { &[] } else { unsafe { std::slice::from_raw_parts(ptr, len) } }
}

/// Um texto recebido, conferido e sem cópia. `what` o nomeia no erro.
///
/// # Safety
/// `ptr` válido por `len` bytes durante a chamada.
pub(crate) unsafe fn text<'a>(ptr: *const u8, len: usize, what: &str) -> Outcome<&'a str> {
    std::str::from_utf8(unsafe { slice(ptr, len) }).map_err(|_| Failure::argument(format!("{what}: não é UTF-8")))
}

/// Monta os textos de um [`ff_buf`].
#[derive(Default)]
pub(crate) struct Payload(Vec<u8>);

impl Payload {
    pub(crate) fn count(&mut self, n: usize) -> Outcome {
        let n = u32::try_from(n)
            .ok()
            .filter(|&n| n != u32::MAX)
            .ok_or_else(|| Failure::argument("resultado grande demais"))?;
        self.0.extend_from_slice(&n.to_ne_bytes());
        Ok(())
    }

    pub(crate) fn string(&mut self, s: &str) -> Outcome {
        self.count(s.len())?;
        self.0.extend_from_slice(s.as_bytes());
        Ok(())
    }

    pub(crate) fn optional_strings(&mut self, strings: &[Option<String>]) -> Outcome {
        for s in strings {
            match s {
                Some(s) => self.string(s)?,
                None => self.0.extend_from_slice(&u32::MAX.to_ne_bytes()),
            }
        }
        Ok(())
    }
}

impl From<Payload> for ff_buf {
    fn from(p: Payload) -> Self {
        p.0.into()
    }
}

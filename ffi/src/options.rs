//! As opções de `ff_open`, em JSON: abrir é raro, e uma opção nova não muda a
//! assinatura da ABI.

use serde::Deserialize;

use fire_flower::{Config, Engine, Language, Stemming, TypoMode};

use crate::{Failure, Outcome};

/// O que não vier fica no padrão do core. `languages`, `positions`, `stemming` e
/// `inflections` ficam gravados na criação do banco.
#[derive(Default, Deserialize)]
#[serde(default, deny_unknown_fields)]
struct Options {
    languages: Option<Vec<String>>,
    positions: Option<bool>,
    stemming: Option<String>,
    inflections: Option<String>,
    block_cache_bytes: Option<usize>,
    create_if_missing: Option<bool>,
    read_only: bool,
    typos: bool,
}

pub(crate) fn open(path: &str, json: &str) -> Outcome<Engine> {
    let o: Options = if json.is_empty() {
        Options::default()
    } else {
        serde_json::from_str(json).map_err(|e| Failure::argument(format!("opções: {e}")))?
    };
    let mut config = if o.read_only { Config::reader() } else { Config::default() };
    if let Some(codes) = o.languages {
        let languages = codes
            .iter()
            .map(|c| Language::from_code(c).ok_or_else(|| Failure::argument(format!("idioma desconhecido: {c:?}"))))
            .collect::<Outcome<Vec<_>>>()?;
        config.languages = Some(languages);
    }
    config.positions = o.positions;
    config.stemming = o.stemming.as_deref().map(stemming).transpose()?;
    config.inflections = o.inflections.as_deref().map(stemming).transpose()?;
    if let Some(bytes) = o.block_cache_bytes {
        config.block_cache_bytes = bytes;
    }
    if let Some(create) = o.create_if_missing {
        config.create_if_missing = create;
    }
    if o.typos {
        config.typos = TypoMode::Missing;
    }
    let engine = if o.read_only { Engine::open_read_only(path, config) } else { Engine::open(path, config) };
    Ok(engine?)
}

fn stemming(code: &str) -> Outcome<Stemming> {
    Stemming::from_code(code).ok_or_else(|| Failure::argument(format!("stemming desconhecido: {code:?}")))
}

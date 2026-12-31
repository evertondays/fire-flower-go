//! O cabeçalho do repositório é o que o cbindgen gera do código.
//!
//! Mudou a ABI: `FF_UPDATE_HEADER=1 cargo test --test header`, e suba o
//! `FF_ABI_VERSION`.

use std::path::Path;

#[test]
fn header_matches_the_code() {
    let root = Path::new(env!("CARGO_MANIFEST_DIR"));
    let config = cbindgen::Config {
        language: cbindgen::Language::C,
        cpp_compat: false,
        documentation: false,
        include_guard: Some("FIRE_FLOWER_H".into()),
        header: Some("// Gerado de ffi/src por ffi/tests/header.rs. Não edite.".into()),
        usize_is_size_t: true,
        style: cbindgen::Style::Both,
        ..Default::default()
    };
    let bindings = cbindgen::Builder::new()
        .with_config(config)
        .with_src(root.join("src/lib.rs"))
        .with_src(root.join("src/strings.rs"))
        .generate()
        .unwrap();
    let mut generated = Vec::new();
    bindings.write(&mut generated);
    let generated = String::from_utf8(generated).unwrap();

    let path = root.join("../include/fire_flower.h");
    if std::env::var_os("FF_UPDATE_HEADER").is_some() {
        std::fs::create_dir_all(path.parent().unwrap()).unwrap();
        std::fs::write(&path, &generated).unwrap();
    }
    let committed = std::fs::read_to_string(&path).unwrap_or_default();
    assert!(committed == generated, "include/fire_flower.h está velho: rode com FF_UPDATE_HEADER=1");
}

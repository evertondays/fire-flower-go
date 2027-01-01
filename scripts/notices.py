#!/usr/bin/env python3
"""Junta em THIRD_PARTY_NOTICES.txt as licenças do que a biblioteca nativa embute.

Rode depois de mudar ffi/Cargo.lock:

    scripts/notices.py
"""

import json
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
RULE = "=" * 78


def cargo(*args):
    command = ["cargo", *args]
    return subprocess.run(command, cwd=ROOT / "ffi", check=True, stdout=subprocess.PIPE, text=True).stdout


def section(title, text):
    return f"\n{RULE}\n{title}\n{RULE}\n\n{text.strip()}\n"


def rocksdb(source):
    """O pacote librocksdb-sys não traz a licença do que compila."""
    xxhash = (source / "util/xxhash.h").read_text()
    xxhash = re.search(r"^ \* xxHash - .*?(?=^ \*/)", xxhash, re.S | re.M).group()
    return [
        section(
            "RocksDB (Apache-2.0)",
            "Copyright (c) Meta Platforms, Inc. and affiliates.\n\n" + (source / "LICENSE.Apache").read_text(),
        ),
        section("LevelDB, parte do RocksDB (BSD-3-Clause)", (source / "LICENSE.leveldb").read_text()),
        section("xxHash, parte do RocksDB (BSD-2-Clause)", re.sub(r"^ \* ?", "", xxhash, flags=re.M)),
    ]


def main():
    metadata = json.loads(cargo("metadata", "--locked", "--format-version", "1"))
    packages = {(p["name"], p["version"]): p for p in metadata["packages"]}
    # Só o que vai para o binário, em qualquer plataforma: sem as macros nem o que
    # só a compilação usa.
    tree = cargo("tree", "--locked", "--edges", "normal,no-proc-macro", "--target", "all", "--prefix", "none", "--format", "{p}")
    used = sorted({(name, version) for name, version in re.findall(r"^(\S+) v(\S+)", tree, re.M)})

    out = [
        "As bibliotecas nativas do fire-flower-go embutem o que está abaixo, cada um com\n"
        "a sua licença. Onde o autor oferece mais de uma, vale a reproduzida aqui.\n"
        "Gerado por scripts/notices.py.\n"
    ]
    for key in used:
        package = packages[key]
        if not (package["source"] or "").startswith("registry+"):
            continue  # o core e a ABI: a licença é a deste repositório
        folder = Path(package["manifest_path"]).parent
        if key[0] == "librocksdb-sys":
            out += rocksdb(folder / "rocksdb")
        names = ["LICENSE", "LICENSE-MIT", "LICENSE-MIT.md", "LICENSE-UNICODE"]
        texts = [(folder / name).read_text() for name in names if (folder / name).is_file()]
        if not texts and key[0] != "librocksdb-sys":
            raise SystemExit(f"sem arquivo de licença: {key[0]}")
        if texts:
            out.append(section(f"{key[0]} {key[1]} ({package['license']})", "\n\n".join(t.strip() for t in texts)))

    permission = (ROOT / "LICENSE").read_text()
    permission = permission[permission.index("Permission is hereby granted") :]
    out.append(
        section(
            "Biblioteca padrão do Rust (MIT OR Apache-2.0)",
            "Copyright (c) The Rust Project Developers\n\n" + permission,
        )
    )
    (ROOT / "THIRD_PARTY_NOTICES.txt").write_text("".join(out))


main()

//! O lado Rust da comparação de `bench/`: o mesmo trabalho que o programa em Go
//! faz, chamando o core direto. A saída é um objeto JSON.
//!
//! Mudou o que se mede aqui, mude em `bench/measure.go`.

use std::collections::BTreeMap;
use std::error::Error;
use std::fs;
use std::hint::black_box;
use std::io::{BufRead, BufReader};
use std::path::Path;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::{Duration, Instant};

use fire_flower::{Config, Engine};
use serde::Deserialize;

/// Conjunto de consultas e o que se faz com cada uma.
const CASES: [(&str, &str); 10] = [
    ("t-mid", "top"),
    ("t-mid", "labels"),
    ("t-mid", "all"),
    ("t-miss", "top"),
    ("titles", "top"),
    ("rank-freq", "top"),
    ("phrase-freq", "top"),
    ("p-2", "top"),
    ("s-2", "suggest"),
    ("t-freq", "all"),
];
const K: usize = 10;
const PASSES: usize = 3;

type AnyResult<T = ()> = Result<T, Box<dyn Error>>;

#[derive(Deserialize)]
struct Doc {
    id: u64,
    title: String,
    text: String,
}

fn main() -> AnyResult {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let args: Vec<&str> = args.iter().map(String::as_str).collect();
    let out = match args[..] {
        ["load", db, corpus, take, batch] => load(db, corpus, take.parse()?, batch.parse()?)?,
        ["search", db, queries] => search(db, queries)?,
        ["threads", db, queries, seconds] => threads(db, queries, seconds.parse()?)?,
        _ => return Err("uso: load DB CORPUS N LOTE | search DB CONSULTAS | threads DB CONSULTAS SEGUNDOS".into()),
    };
    println!("{}", serde_json::to_string(&out)?);
    Ok(())
}

type Numbers = BTreeMap<String, f64>;

fn load(db: &str, corpus: &str, take: usize, batch: usize) -> AnyResult<Numbers> {
    // Tudo na memória antes: ler o JSON não é o que se compara.
    let docs: Vec<Doc> = BufReader::new(fs::File::open(corpus)?)
        .lines()
        .take(take)
        .map(|line| Ok(serde_json::from_str(&line?)?))
        .collect::<AnyResult<_>>()?;
    let engine = Engine::open(db, Config::default())?;
    let started = Instant::now();
    for chunk in docs.chunks(batch) {
        let mut b = engine.batch();
        for doc in chunk {
            b.add_titled(doc.id, &doc.title, &doc.text)?;
            b.set_label(doc.id, &doc.title);
        }
        b.commit()?;
    }
    let seconds = started.elapsed().as_secs_f64();
    engine.compact()?;
    Ok([("seconds".into(), seconds)].into())
}

fn read_queries(dir: &str, set: &str) -> AnyResult<Vec<String>> {
    let text = fs::read_to_string(Path::new(dir).join(format!("{set}.txt")))?;
    Ok(text.lines().map(str::to_string).collect())
}

fn run(engine: &Engine, mode: &str, query: &str) -> fire_flower::Result<()> {
    match mode {
        "top" => drop(black_box(engine.search_ranked(query, K)?)),
        "labels" => {
            let found = engine.search_ranked(query, K)?;
            let docs: Vec<u64> = found.hits.iter().map(|h| h.doc).collect();
            black_box(engine.labels(&docs)?);
        }
        "all" => drop(black_box(engine.search(query)?)),
        "suggest" => drop(black_box(engine.suggest(query, K)?)),
        _ => unreachable!(),
    }
    Ok(())
}

fn search(db: &str, queries: &str) -> AnyResult<Numbers> {
    let engine = Engine::open(db, Config::default())?;
    let mut out = Numbers::new();
    // Tudo uma vez antes, para o primeiro conjunto não pagar os caches frios.
    let mut sets = Vec::new();
    for (set, mode) in CASES {
        let queries = read_queries(queries, set)?;
        for query in &queries {
            run(&engine, mode, query)?;
        }
        sets.push(queries);
    }
    for ((set, mode), queries) in CASES.into_iter().zip(&sets) {
        let mut times = Vec::with_capacity(queries.len() * PASSES);
        for _ in 0..PASSES {
            for query in queries {
                let started = Instant::now();
                run(&engine, mode, query)?;
                times.push(started.elapsed().as_nanos() as f64 / 1000.0);
            }
        }
        times.sort_unstable_by(f64::total_cmp);
        out.insert(format!("{set} {mode} p50"), times[times.len() / 2]);
        out.insert(format!("{set} {mode} p99"), times[times.len() * 99 / 100]);
    }
    Ok(out)
}

fn threads(db: &str, queries: &str, seconds: f64) -> AnyResult<Numbers> {
    let engine = Engine::open(db, Config::default())?;
    let queries = read_queries(queries, "mixed")?;
    for query in &queries {
        run(&engine, "top", query)?;
    }
    let mut out = Numbers::new();
    for n in [1, 2, 4, 8] {
        let stop = AtomicBool::new(false);
        let started = Instant::now();
        let done: usize = std::thread::scope(|scope| {
            let workers: Vec<_> = (0..n)
                .map(|t| {
                    let (engine, queries, stop) = (&engine, &queries, &stop);
                    scope.spawn(move || {
                        let mut done = 0;
                        while !stop.load(Ordering::Relaxed) {
                            run(engine, "top", &queries[(t * 125 + done) % queries.len()]).unwrap();
                            done += 1;
                        }
                        done
                    })
                })
                .collect();
            std::thread::sleep(Duration::from_secs_f64(seconds));
            stop.store(true, Ordering::Relaxed);
            workers.into_iter().map(|w| w.join().unwrap()).sum()
        });
        out.insert(format!("{n} threads"), done as f64 / started.elapsed().as_secs_f64());
    }
    Ok(out)
}

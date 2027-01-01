// Gerado de ffi/src por ffi/tests/header.rs. Não edite.

#ifndef FIRE_FLOWER_H
#define FIRE_FLOWER_H

#include <stdarg.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>

#define FF_ABI_VERSION 2

#define FF_OK 0

#define FF_DB 1

#define FF_CORRUPT 2

#define FF_CONFIG 3

#define FF_OPEN 4

#define FF_READ_ONLY 5

#define FF_BUSY 6

#define FF_CLOSED 7

#define FF_DUPLICATE 8

#define FF_INVALID_ID 9

#define FF_ARGUMENT 10

#define FF_PANIC 11

#define FF_UNKNOWN 12

#define FF_WITH_LABELS 1

#define FF_WITH_EXTERNAL_IDS 2

typedef struct ff_batch ff_batch;

typedef struct ff_engine ff_engine;

typedef struct ff_buf {
  uint8_t *ptr;
  size_t len;
} ff_buf;

typedef struct ff_hit {
  uint64_t id;
  double score;
} ff_hit;

typedef struct ff_top {
  size_t len;
  uint64_t total;
} ff_top;

typedef struct ff_ids {
  uint64_t *ptr;
  size_t len;
} ff_ids;

typedef struct ff_index_stats {
  uint64_t doc_count;
  uint64_t total_len;
  uint64_t total_title_len;
} ff_index_stats;

typedef struct ff_compact_stats {
  uint64_t purged;
  uint64_t emptied_words;
} ff_compact_stats;

typedef struct ff_commit_stats {
  uint64_t docs;
  uint64_t replaced;
  uint64_t deleted;
  double seconds;
} ff_commit_stats;

uint32_t ff_abi_version(void);

uint64_t ff_format_version(void);

int32_t ff_open(const uint8_t *path,
                size_t path_len,
                const uint8_t *options,
                size_t options_len,
                struct ff_engine **engine,
                struct ff_buf *out);

void ff_close(struct ff_engine *engine);

int32_t ff_refresh(const struct ff_engine *engine, bool *changed, struct ff_buf *out);

int32_t ff_search_top(const struct ff_engine *engine,
                      const uint8_t *query,
                      size_t query_len,
                      size_t k,
                      uint32_t flags,
                      struct ff_hit *hits,
                      struct ff_top *top,
                      struct ff_buf *out);

int32_t ff_search(const struct ff_engine *engine,
                  const uint8_t *query,
                  size_t query_len,
                  struct ff_ids *ids,
                  struct ff_buf *out);

int32_t ff_suggest(const struct ff_engine *engine,
                   const uint8_t *prefix,
                   size_t prefix_len,
                   size_t limit,
                   struct ff_buf *out);

int32_t ff_labels(const struct ff_engine *engine,
                  const uint64_t *ids,
                  size_t n,
                  struct ff_buf *out);

int32_t ff_external_ids(const struct ff_engine *engine,
                        const uint64_t *ids,
                        size_t n,
                        struct ff_buf *out);

int32_t ff_doc_by_external_id(const struct ff_engine *engine,
                              const uint8_t *external_id,
                              size_t external_id_len,
                              uint64_t *id,
                              bool *found,
                              struct ff_buf *out);

int32_t ff_contains(const struct ff_engine *engine, uint64_t id, bool *found, struct ff_buf *out);

int32_t ff_stats(const struct ff_engine *engine, struct ff_index_stats *stats, struct ff_buf *out);

int32_t ff_compact(const struct ff_engine *engine,
                   struct ff_compact_stats *stats,
                   struct ff_buf *out);

int32_t ff_batch_begin(const struct ff_engine *engine,
                       bool wait,
                       struct ff_batch **batch,
                       struct ff_buf *out);

int32_t ff_batch_add(struct ff_batch *batch,
                     bool has_id,
                     uint64_t *id,
                     const uint8_t *title,
                     size_t title_len,
                     const uint8_t *body,
                     size_t body_len,
                     const uint8_t *label,
                     size_t label_len,
                     const uint8_t *external_id,
                     size_t external_id_len,
                     struct ff_buf *out);

int32_t ff_batch_delete(struct ff_batch *batch, uint64_t id, struct ff_buf *out);

int32_t ff_batch_delete_external(struct ff_batch *batch,
                                 const uint8_t *external_id,
                                 size_t external_id_len,
                                 bool *found,
                                 struct ff_buf *out);

int32_t ff_batch_commit(struct ff_batch *batch, struct ff_commit_stats *stats, struct ff_buf *out);

void ff_batch_free(struct ff_batch *batch);

void ff_buf_free(struct ff_buf buf);

void ff_ids_free(struct ff_ids ids);

void ff_buf_free(struct ff_buf buf);

void ff_ids_free(struct ff_ids ids);

#endif  /* FIRE_FLOWER_H */

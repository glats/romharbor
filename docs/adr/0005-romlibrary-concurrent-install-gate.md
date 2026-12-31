# ADR 0005: Replace the global installGate in romlibrary with bounded or per-destination concurrency

Status: ✅ APPROVED & IMPLEMENTED
Date: 2026-12-31

## Context

`internal/adapter/romlibrary.Library` currently serializes archive extraction and disk installation behind a single process-wide `installGate` channel (`cap = 1`). When the download runner is configured with multiple workers, concurrent installs on different platforms or games still queue behind one global lock.

## Decision (Proposed / Desirable Future Improvement)

Replace the single global `installGate` with per-destination locking (keyed by target library path/folder) plus a configurable concurrency semaphore so independent games can extract and install concurrently while conflicting writes to the same destination remain serialized.

## Consequences

This ADR is recorded as `PROPOSED`. Implementing it will unlock multi-worker throughput in `cmd/worker` without risking race conditions on shared multi-disc folders or `.m3u` playlist updates.

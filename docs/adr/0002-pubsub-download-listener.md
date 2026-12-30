# ADR 0002: Decouple download job execution with a pub/sub listener

Status: 📝 PROPOSED
Date: 2026-12-30

## Context

Download job queueing and status tracking currently share the web application boundary and SQLite database: `cmd/web` enqueues jobs and serves job status queries, while `cmd/worker` polls SQLite to claim and run queued downloads. Keeping background job orchestration coupled to the web application's database and lifecycle is an architectural compromise inherited from a single-store setup.

## Decision (Proposed / Desirable Future Improvement)

Move download execution behind an asynchronous pub/sub transport:

1. `StartDownload` (or an outbox/publisher behind `adapter.RomDownloads`) publishes a download-requested event rather than relying on the web process's store as a work queue.
2. A dedicated worker process consumes events through an adapter implementing `internal/port.Listener[M]` (already defined in `internal/port/port.go`), keeping job execution, retries, and progress updates decoupled from the web application.
3. Status reads in the web API continue to project read-only state through `internal/app/query`.

## Consequences

This ADR is recorded as `PROPOSED` as a desirable future evolution while keeping the current SQLite-backed worker operational during ongoing layer-boundary alignment. Implementing it later will require choosing a concrete pub/sub broker or embedded outbox dispatcher and updating deployment manifests for the worker transport.

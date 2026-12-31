# ADR 0004: Add graceful shutdown for background cover fetches in romcovers

Status: ✅ APPROVED & IMPLEMENTED
Date: 2026-12-31

## Context

`internal/adapter/romcovers.Store` deduplicates concurrent cover requests via `singleflight.Group.DoChan` and executes each upstream fetch with `context.WithTimeout(context.Background(), fetchTimeout)` so a cancelled HTTP request does not abort a shared fetch for other waiters. Currently `Store` does not expose a `Shutdown(ctx)` method to wait for or cancel in-flight cover downloads when the web server stops.

## Decision (Proposed / Desirable Future Improvement)

Add a lifecycle `ctx`/`Shutdown(ctx)` on `romcovers.Store` (parented to the server lifetime context) and wire it into `service.WebRuntime.Close(ctx)` so in-flight cover writes finish cleanly or abort on process shutdown.

## Consequences

This ADR is recorded as `PROPOSED`. Implementing it will prevent truncated temporary files or dangling cover goroutines during fast server restarts without changing the public `adapter.RomCovers` query interface.

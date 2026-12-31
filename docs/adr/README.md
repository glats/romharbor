# Architecture Decision Records (ADRs)

## Index

| ADR | Title | Status | Date |
|-----|-------|--------|------|
| [0001](0001-web-base-decisions.md) | Domain-focused Go web application | ✅ APPROVED & IMPLEMENTED | 2026-10-26 |
| [0002](0002-pubsub-download-listener.md) | Decouple download job execution with a pub/sub listener | 📝 PROPOSED | 2026-12-30 |
| [0003](0003-domain-rom-subpackages.md) | Split internal/domain/rom into cohesive subpackages | ✅ APPROVED & IMPLEMENTED | 2026-12-31 |
| [0004](0004-romcovers-graceful-shutdown.md) | Add graceful shutdown for background cover fetches in romcovers | ✅ APPROVED & IMPLEMENTED | 2026-12-31 |
| [0005](0005-romlibrary-concurrent-install-gate.md) | Replace the global installGate in romlibrary with bounded or per-destination concurrency | ✅ APPROVED & IMPLEMENTED | 2026-12-31 |

## Status Legend

| Status | Meaning |
|--------|---------|
| 📝 PROPOSED | Under review, not yet approved |
| ✅ APPROVED | Approved and ready for implementation |
| 🚧 IN PROGRESS | Currently being implemented |
| ✅ APPROVED & IMPLEMENTED | Approved and present in the codebase |
| ❌ REJECTED | Proposed but rejected |
| 🗄️ DEPRECATED | Previously approved but no longer relevant |

## Creating New ADRs

1. Use the next sequential four-digit number.
2. Name the file `NNNN-short-title.md`.
3. Start with status `📝 PROPOSED`.
4. Record the date, deciders, and decision scope.
5. Update this index when adding or changing an ADR.

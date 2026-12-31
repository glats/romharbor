# ADR 0003: Split internal/domain/rom into cohesive subpackages

Status: ✅ APPROVED & IMPLEMENTED
Date: 2026-12-31

## Context

`internal/domain/rom` currently houses catalog entities (`Game`, `File`, `Platform`, `Listing`, `GamePage`), download/install domain rules (`Job`, `InstallRequest`, `InstallPlan`, `LibraryPath`), and compatibility/readiness rules (`KnulliCompatibility`, `GameReadiness`, `DestinationCompatibility`) in a single package. Keeping one package avoided premature churn during domain encapsulation and hardening.

## Decision (Proposed / Desirable Future Improvement)

If the domain grows further, split `internal/domain/rom` into focused subpackages (for example `catalog`, `install`, and `compatibility`) with explicit dependencies flowing toward core catalog/platform value objects.

## Consequences

This ADR is recorded as `PROPOSED` as a desirable future evolution. Implementing it later will require updating imports across `app`, `adapter`, and `port/web`, and checking `ddd-linter` domain subpackage conventions.

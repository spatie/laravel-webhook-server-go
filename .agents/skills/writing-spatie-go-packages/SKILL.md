---
name: writing-spatie-go-packages
description: Implements and reviews Spatie Go modules and PHP package ports. Use when designing public APIs, preserving customization, writing package tests or adapting package documentation.
---

# Writing Spatie Go Packages

Read the PHP source, configuration, extension classes, tests and docs before choosing the Go API. Make a behavior and customization checklist. Read the Rust port afterward to reuse lessons and fixtures without inheriting missing features.

Keep models, jobs and profile behavior replaceable wherever PHP permits replacement. Go has no class inheritance. Expose narrow consumer-facing interfaces, function hooks, factories or generic model adapters at those actual extension points. Register the chosen job type with Laravel as well as dispatching it. Test a custom implementation through the public API so customization cannot be decorative. Do not add an interface for every concrete type.

Use package-qualified names without repeating the package name, `context.Context` first for I/O, explicit errors and `%w` wrapping, and standard `errors.Is` or `errors.As` contracts. Own mutable state per instance and make concurrency guarantees explicit. Framework-agnostic modules use standard Go interfaces and have no Laravel dependency. Read [Effective Go](https://go.dev/doc/effective_go) and [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) when a language-specific design decision is uncertain.

Tests live beside the code in external `*_test` packages and exercise exported behavior. Use executable `Example` functions for public usage. Use `httptest` or injected transports for plain Go HTTP clients. Verify failures, cancellation, boundaries and a real replacement implementation rather than asserting private helper calls.

For Laravel Go, first read the installed module's `docs/packages.md` using the `writing-laravel-go-apps` skill. Use native `Register(*laravel.Registrar) error`, environment settings followed by explicit configuration callbacks, and `laraveltest.New`. Do not emulate PHP facades, auto-discovery or a dynamic service container. Package tests do not have an application's `tests.New` helper. Registration may repeat, so rebuild state rather than append to it. In v0.1.0, `Options.Register` appends services while `ServicesOf` returns the first matching type. Supply replacement services through the package's configuration instead of relying on duplicate service registration.

Keep the PHP docs' structure and wording where behavior matches. State changed or unsupported behavior explicitly. Keep the support-us image and link. A `docs/_index.md` with `title: v1` describes the website alias, not a v1 Go release.

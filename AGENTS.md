# Spatie Go package

This repository is a reusable Go module, not an application. Keep the public API at the module root. Add `internal/` or domain subpackages only when the implementation needs them. Do not add a `src/` folder or an empty `cmd/` application.

Use `go.laravel.com v0.1.0`. Read version-matched docs with `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`, starting with `packages.md`. The seven upstream application skills are vendored with their license and source commit. Load the matching backend skills for models, queues, events, validation, auth and testing. The frontend skill is needed only if this package adds an Inertia interface.

Package-specific conventions take precedence over application layout examples in upstream skills. Implement `Register(*laravel.Registrar) error`, keep it repeatable, and expose configuration callbacks after environment defaults. Use native registrar methods instead of a package-tools wrapper. Tests use `laraveltest.New` with explicit options, not an application's `tests.New` helper. In v0.1.0, `Options.Register` appends services and `ServicesOf` returns the first matching type, so use explicit configuration injection rather than duplicate service registration for replacements.

Load `.agents/skills/writing-spatie-go-packages/SKILL.md` when implementing or reviewing this module. PHP behavior and customization points define a port's contract. Rust ports are implementation references, not proof of PHP parity.

Run `gofmt -w .`, `go vet ./...`, `go mod tidy -diff` and `go test -race ./...`. Keep `go.sum` when dependencies exist. Do not commit local workspace paths or credentials.

Preserve README headings and the support-us ad. Port the PHP docs hierarchy and wording, changing examples and language-specific details for Go. Docs use `main` as `v1`, independently of release versions. Use no semicolons in prose and do not post to social media.

First release is `v0.1.0`. Subsequent releases are consecutive patches only, even for breaking changes. Use the checked release workflow and never move or delete published tags. Merge only after CI is green and delete merged branches. GitHub Discussions must be on, Projects and Wiki off. GitHub admin scripts use the personal `GITHUB_ENVIRONMENTS_TOKEN` secret.

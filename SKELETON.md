# Laravel Go package template

Create a repository from this template, clone it, then run:

```sh
python3 configure.py --repository laravel-webhook-client-go --package-name webhookclient --env-prefix WEBHOOK_CLIENT --description "Receive webhooks in Laravel Go"
go mod tidy
gofmt -w .
go vet ./...
go test -race ./...
```

Requires Python 3.11+ and Go 1.27+. The configurator replaces module paths, package declarations, README links, docs metadata and environment prefixes, then removes itself and its template tests. It leaves upstream skills unchanged. It does not push or release anything. Add `--github` to configure Discussions, Projects, Wiki and branch deletion using the personal `GITHUB_ENVIRONMENTS_TOKEN` secret. No credential is stored in the repository.

This template uses `go.laravel.com v0.1.0` and its native `laravel.Package` registrar. There is no package-tools dependency. For framework-independent modules, use `spatie/package-skeleton-go` instead.

Replace the message service with the real package and preserve the README headings and support-us ad. For ports, replace the sample docs with the PHP docs' page hierarchy and wording adapted for Go. The `v1` docs alias is independent of the `v0.1.x` module version.

The example registers a service, reads namespaced environment settings, permits explicit config callbacks, and retrieves that service from request or job context. Host-route tests verify defaults, environment configuration, application config precedence, full service replacement and repeat registration across isolated applications. The seven upstream Laravel skills, their license and source revision ship under `.agents/skills/` alongside Spatie's package-port skill.

CI generates a sample module on Linux, macOS and Windows, then runs formatting, vet, module verification and race-enabled tests. The configurator suite also checks generation and patch-only release sequencing. Generated modules keep the CI and manual release workflows. The unconfigured template refuses releases.

The release workflow requires green CI for the exact main commit and permits `v0.1.0` followed only by consecutive patch versions. Go modules are distributed through Git tags, not a registry upload. See [releasing](docs/releasing.md).

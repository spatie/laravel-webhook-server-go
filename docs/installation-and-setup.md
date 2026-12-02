---
title: Installation and setup
weight: 2
---

Requires Go 1.27 or newer. After publication:

```sh
go get github.com/{{owner}}/{{repository}}@v0.1.0
```

During development, run `go work init . ../{{repository}}` from a neighboring application. Do not commit a local `replace` directive.

Requires Laravel Go `go.laravel.com v0.1.0`. Add `{{package_name}}.New()` to `Packages: []laravel.Package{...}` in `bootstrap/app.go`. Installing the Go module alone does not activate the package.

The package reads `{{env_prefix}}_MESSAGE` from the application's environment. Configuration callbacks passed to `New` override environment defaults. Registration uses Laravel's built-in registrar without another package-tools dependency.

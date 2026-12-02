# {{description}}

[![Latest version](https://img.shields.io/github/v/release/{{owner}}/{{repository}}?style=flat-square)](https://github.com/{{owner}}/{{repository}}/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/{{owner}}/{{repository}}/ci.yml?branch=main&style=flat-square)](https://github.com/{{owner}}/{{repository}}/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/{{owner}}/{{repository}}.svg)](https://pkg.go.dev/github.com/{{owner}}/{{repository}})

{{description}}

## Support us

[<img src="https://spatie.be/github-ad-image/{{repository}}.jpg" alt="Support Spatie's open source work" width="419px" />](https://spatie.be/github-ad-click/{{repository}})

We invest a lot of resources into creating [best in class open source packages](https://spatie.be/open-source). You can support us by [buying one of our paid products](https://spatie.be/open-source/support-us).

We highly appreciate you sending us a postcard from your hometown, mentioning which of our package(s) you are using. You'll find our address on [our contact page](https://spatie.be/about-us). We publish all received postcards on [our virtual postcard wall](https://spatie.be/open-source/postcards).

## Installation

Requires Go 1.27 or newer. After the first release:

```sh
go get github.com/{{owner}}/{{repository}}@v0.1.0
```

During development, use `go work init . ../{{repository}}` from a neighboring application instead of committing a local `replace` directive.

Install the package explicitly in `bootstrap/app.go`:

```go
import (
    "github.com/{{owner}}/{{repository}}"
    laravel "go.laravel.com"
)

func Options() laravel.Options {
    return laravel.Options{
        Packages: []laravel.Package{ {{package_name}}.New() },
    }
}
```

This package requires Laravel Go `go.laravel.com v0.1.0`.

## Usage

```go
message := {{package_name}}.From(r).Message
```

`r` is the handler's `*web.Request`. From a job or listener, pass its `context.Context` instead. The service defaults to `Hello from Spatie!`. Set `{{env_prefix}}_MESSAGE` or pass a callback to `New(func(cfg *{{package_name}}.Config) { cfg.Message = "Custom message" })`. Explicit callbacks run after environment defaults. Set `cfg.Service` to supply a service instance instead of creating one from `cfg.Message`.

See the [documentation](https://spatie.be/docs/{{repository}}/v1/introduction).

## Testing

```sh
go test -race ./...
```

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for more information on what has changed recently.

## Contributing

Please see [CONTRIBUTING](CONTRIBUTING.md) for details. Coding agents should read [AGENTS.md](AGENTS.md) and load the relevant skills in `.agents/skills/`.

## Security Vulnerabilities

Please review [our security policy](SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Freek Van der Herten](https://github.com/freekmurze)
- [All Contributors](https://github.com/{{owner}}/{{repository}}/graphs/contributors)

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.

// Package skeleton integrates a reusable service with Laravel Go.
package skeleton

import (
	"context"

	laravel "go.laravel.com"
)

// Config holds the package settings.
type Config struct {
	Message string
	Service *Service
}

// Package registers the service with an application.
type Package struct {
	configure []func(*Config)
}

// Service provides the configured message.
type Service struct {
	Message string
}

// New returns a package with changes applied after environment defaults.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register installs a fresh service each time the application is built.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := Config{Message: app.Env().String("SKELETON_MESSAGE", "Hello from Spatie!")}
	for _, change := range p.configure {
		change(&cfg)
	}
	service := cfg.Service
	if service == nil {
		service = &Service{Message: cfg.Message}
	}
	app.Services(service)

	return nil
}

// From returns the service installed in ctx's application.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

var _ laravel.Package = (*Package)(nil)

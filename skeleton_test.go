package skeleton_test

import (
	"testing"

	skeleton "github.com/spatie/package-template-laravel-go"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func newApp(t testing.TB, pkg laravel.Package, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/message", func(r *web.Request) *web.Response {
				return web.Text(skeleton.From(r).Message)
			})
		}},
	}, with...)
}

func TestServiceUsesEnvironmentDefaultsAndExplicitOverrides(t *testing.T) {
	for _, test := range []struct {
		name      string
		env       map[string]string
		configure []func(*skeleton.Config)
		want      string
	}{
		{name: "default", want: "Hello from Spatie!"},
		{name: "environment", env: map[string]string{"SKELETON_MESSAGE": "From the environment"}, want: "From the environment"},
		{
			name:      "application override",
			env:       map[string]string{"SKELETON_MESSAGE": "From the environment"},
			configure: []func(*skeleton.Config){func(cfg *skeleton.Config) { cfg.Message = "From the application" }},
			want:      "From the application",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			client := newApp(t, skeleton.New(test.configure...), laraveltest.Env(test.env))
			client.Get("/message").AssertOK().AssertSee(test.want)
		})
	}
}

func TestApplicationCanReplaceThePackageService(t *testing.T) {
	replacement := &skeleton.Service{Message: "Replacement service"}
	client := newApp(t, skeleton.New(func(cfg *skeleton.Config) {
		cfg.Service = replacement
	}))

	client.Get("/message").AssertOK().AssertSee("Replacement service")
}

func TestPackageCanBeReusedAcrossIsolatedApplications(t *testing.T) {
	pkg := skeleton.New()
	first := newApp(t, pkg, laraveltest.Env(map[string]string{"SKELETON_MESSAGE": "First application"}))
	second := newApp(t, pkg, laraveltest.Env(map[string]string{"SKELETON_MESSAGE": "Second application"}))

	first.Get("/message").AssertOK().AssertSee("First application")
	second.Get("/message").AssertOK().AssertSee("Second application")
}

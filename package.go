// Package transbank is a client for the Transbank Webpay Plus and Oneclick
// Mall APIs, built for go.laravel.com applications. List [New] in
// laravel.Options.Packages, then call the Webpay and Oneclick functions with a
// context that carries the application.
package transbank

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
)

// Package installs the Transbank settings in an application. List it in
// laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
}

// New returns the package. Each configure function changes the package
// defaults, after the environment is read.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register resolves the [Config]: the defaults, then the environment
// variables, then the configure functions, then the validation. It stores the
// result as the application's services, and returns an error that stops the
// application from starting when a setting is invalid.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := defaults()
	cfg.Environment = env.Value("TRANSBANK_ENV", cfg.Environment, parseEnvironment)
	cfg.Webpay.Key = env.String("WEBPAY_KEY", cfg.Webpay.Key)
	cfg.Webpay.Secret = env.String("WEBPAY_SECRET", cfg.Webpay.Secret)
	cfg.Oneclick.Key = env.String("ONECLICK_KEY", cfg.Oneclick.Key)
	cfg.Oneclick.Secret = env.String("ONECLICK_SECRET", cfg.Oneclick.Secret)
	cfg.Emulator.Enabled = env.Bool("TRANSBANK_EMULATOR", cfg.Emulator.Enabled)
	cfg.Protect.Store = env.String("TRANSBANK_PROTECT_CACHE", cfg.Protect.Store)
	for _, configure := range p.configure {
		configure(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return err
	}
	app.Services(&settings{cfg: cfg})
	registerProtect(app, cfg)
	registerRedirects(app, cfg)

	return registerEmulator(app, cfg)
}

// registerEmulator does nothing when the emulator is disabled. Otherwise it
// refuses production, registers the emulator views and mounts the page (GET)
// and its submit handler (POST) at Config.Emulator.Path.
func registerEmulator(app *laravel.Registrar, cfg Config) error {
	if !cfg.Emulator.Enabled {
		return nil
	}
	if app.Config().App.Env == config.Production {
		return errors.New("transbank: the emulator must be disabled on production")
	}
	files, err := fs.Sub(viewFiles, "views")
	if err != nil {
		return err
	}
	app.Views("transbank", files)
	path := "/" + strings.Trim(cfg.Emulator.Path, "/")
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Get(path, showEmulator).Name("transbank.emulator.show")
		route.Post(path, submitEmulator).Name("transbank.emulator.submit")
	})

	return nil
}

// From returns a copy of the resolved [Config] of the application that ctx
// carries. It panics when the package is not installed, like
// [laravel.ServicesOf].
func From(ctx context.Context) Config {
	cfg := laravel.ServicesOf[*settings](ctx).cfg
	cfg.FailureRedirects = slices.Clone(cfg.FailureRedirects)

	return cfg
}

// parseEnvironment reads TRANSBANK_ENV: empty, "integration" or "production",
// in any case. The error text completes the sentence the framework builds.
func parseEnvironment(value string) (Environment, error) {
	switch strings.ToLower(value) {
	case "", string(EnvironmentIntegration):
		return EnvironmentIntegration, nil
	case string(EnvironmentProduction):
		return EnvironmentProduction, nil
	}

	return "", errors.New(`isn't "integration" or "production"`)
}

// validate checks the resolved settings and returns the first mistake, naming
// the setting.
func (c Config) validate() error {
	switch {
	case c.Environment != EnvironmentIntegration && c.Environment != EnvironmentProduction:
		return fmt.Errorf("transbank: Config.Environment must be %q or %q, got %q", EnvironmentIntegration, EnvironmentProduction, c.Environment)
	case c.Timeout <= 0:
		return errors.New("transbank: Config.Timeout must be greater than zero")
	case c.Attempts < 1:
		return errors.New("transbank: Config.Attempts must be at least 1")
	case c.Webpay.Key == "":
		return errors.New("transbank: Config.Webpay.Key must not be empty")
	case c.Webpay.Secret == "":
		return errors.New("transbank: Config.Webpay.Secret must not be empty")
	case c.Oneclick.Key == "":
		return errors.New("transbank: Config.Oneclick.Key must not be empty")
	case c.Oneclick.Secret == "":
		return errors.New("transbank: Config.Oneclick.Secret must not be empty")
	case c.Protect.Prefix == "":
		return errors.New("transbank: Config.Protect.Prefix must not be empty")
	case strings.Trim(c.Emulator.Path, "/") == "":
		return errors.New("transbank: Config.Emulator.Path must not be empty")
	}

	return c.validateFailureRedirects()
}

// validateFailureRedirects checks each [FailureRedirect] and returns the first
// mistake, naming the entry. A path may be used by one entry only.
func (c Config) validateFailureRedirects() error {
	seen := map[string]bool{}
	for i, redirect := range c.FailureRedirects {
		switch {
		case seen[redirect.Path]:
			return fmt.Errorf("transbank: Config.FailureRedirects[%d].Path %q is already used by another entry", i, redirect.Path)
		case !strings.HasPrefix(redirect.Path, "/"):
			return fmt.Errorf("transbank: Config.FailureRedirects[%d].Path must start with \"/\"", i)
		case redirect.Destination == "":
			return fmt.Errorf("transbank: Config.FailureRedirects[%d].Destination must not be empty", i)
		case redirect.Status != 0 && (redirect.Status < 300 || redirect.Status > 399):
			return fmt.Errorf("transbank: Config.FailureRedirects[%d].Status must be 0 or a %d-%d redirect code", i, http.StatusMultipleChoices, 399)
		}
		seen[redirect.Path] = true
	}

	return nil
}

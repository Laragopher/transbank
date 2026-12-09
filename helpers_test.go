package transbank_test

import (
	"maps"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/laragopher/transbank"
)

// noEnv blanks the seven variables the package reads, so a variable of the
// machine running the tests never changes a result.
var noEnv = map[string]string{
	"TRANSBANK_ENV": "", "WEBPAY_KEY": "", "WEBPAY_SECRET": "", "ONECLICK_KEY": "",
	"ONECLICK_SECRET": "", "TRANSBANK_EMULATOR": "", "TRANSBANK_PROTECT_CACHE": "",
}

func newApp(t testing.TB, configure ...func(*transbank.Config)) *laraveltest.Client {
	t.Helper()

	return newAppEnv(t, nil, configure...)
}

func newAppEnv(t testing.TB, env map[string]string, configure ...func(*transbank.Config)) *laraveltest.Client {
	t.Helper()
	vars := maps.Clone(noEnv)
	maps.Copy(vars, env)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{transbank.New(configure...)},
	}, laraveltest.Env(vars))
}

// start boots an application without the test client, so a startup error comes
// back instead of failing the test.
func start(t testing.TB, env map[string]string, configure ...func(*transbank.Config)) error {
	t.Helper()
	vars := maps.Clone(noEnv)
	maps.Copy(vars, env)
	vars["APP_ENV"] = string(config.Testing)
	vars["APP_KEY"] = crypt.GenerateKey(crypt.AES256CBC)

	app, err := laravel.New(laravel.Options{
		Env:      config.NewEnv(vars),
		Packages: []laravel.Package{transbank.New(configure...)},
	})
	if err == nil {
		t.Cleanup(func() { _ = app.Close() })
	}

	return err
}

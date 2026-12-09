package transbank_test

import (
	"strings"
	"testing"
	"time"

	"github.com/laragopher/transbank"
)

func TestDefaultsMatchPHP(t *testing.T) {
	cfg := transbank.From(newApp(t).Context())

	want := transbank.Config{
		Environment: transbank.EnvironmentIntegration,
		Timeout:     10 * time.Second,
		Attempts:    3,
		Webpay:      transbank.Credentials{Key: "597055555532", Secret: transbank.IntegrationSecret},
		Oneclick:    transbank.Credentials{Key: "597055555541", Secret: transbank.IntegrationSecret},
		Emulator:    transbank.EmulatorConfig{Enabled: false, Path: "transbank/emulator"},
		Protect:     transbank.ProtectConfig{Enabled: false, Store: "", Prefix: "transbank|token"},
	}
	if cfg.Environment != want.Environment || cfg.Timeout != want.Timeout || cfg.Attempts != want.Attempts ||
		cfg.Webpay != want.Webpay || cfg.Oneclick != want.Oneclick || cfg.Emulator != want.Emulator ||
		cfg.Protect != want.Protect || len(cfg.FailureRedirects) != 0 {
		t.Fatalf("defaults = %+v, want %+v", cfg, want)
	}
	if transbank.IntegrationSecret != "579B532A7440BB0C9079DED94D31EA1615BACEB56610332264630D42D0A36B1C" {
		t.Fatal("IntegrationSecret differs from the PHP package")
	}
}

func TestEnvironmentVariablesOverrideDefaults(t *testing.T) {
	cfg := transbank.From(newAppEnv(t, map[string]string{
		"TRANSBANK_ENV":           "PRODUCTION",
		"WEBPAY_KEY":              "wk",
		"WEBPAY_SECRET":           "ws",
		"ONECLICK_KEY":            "ok",
		"ONECLICK_SECRET":         "os",
		"TRANSBANK_EMULATOR":      "true",
		"TRANSBANK_PROTECT_CACHE": "redis",
	}).Context())

	if cfg.Environment != transbank.EnvironmentProduction {
		t.Errorf("Environment = %q", cfg.Environment)
	}
	if cfg.Webpay != (transbank.Credentials{Key: "wk", Secret: "ws"}) {
		t.Errorf("Webpay = %+v", cfg.Webpay)
	}
	if cfg.Oneclick != (transbank.Credentials{Key: "ok", Secret: "os"}) {
		t.Errorf("Oneclick = %+v", cfg.Oneclick)
	}
	if !cfg.Emulator.Enabled {
		t.Error("Emulator.Enabled is false")
	}
	if cfg.Protect.Store != "redis" {
		t.Errorf("Protect.Store = %q", cfg.Protect.Store)
	}
}

func TestConfigureFuncsRunAfterEnv(t *testing.T) {
	cfg := transbank.From(newAppEnv(t, map[string]string{"WEBPAY_KEY": "from-env", "TRANSBANK_ENV": "production"},
		func(c *transbank.Config) { c.Webpay.Key = "from-code" },
		func(c *transbank.Config) { c.Environment = transbank.EnvironmentIntegration },
	).Context())

	if cfg.Webpay.Key != "from-code" || cfg.Environment != transbank.EnvironmentIntegration {
		t.Fatalf("configure funcs did not win: %+v", cfg)
	}
}

func TestInvalidEnvironmentAbortsStartup(t *testing.T) {
	err := start(t, map[string]string{"TRANSBANK_ENV": "prod"})
	if err == nil || !strings.Contains(err.Error(), "TRANSBANK_ENV") {
		t.Fatalf("err = %v, want one naming TRANSBANK_ENV", err)
	}
}

func TestInvalidConfigAbortsStartup(t *testing.T) {
	tests := map[string]struct {
		change func(*transbank.Config)
		names  string
	}{
		"environment":     {func(c *transbank.Config) { c.Environment = "staging" }, "Environment"},
		"timeout":         {func(c *transbank.Config) { c.Timeout = 0 }, "Timeout"},
		"attempts":        {func(c *transbank.Config) { c.Attempts = 0 }, "Attempts"},
		"webpay key":      {func(c *transbank.Config) { c.Webpay.Key = "" }, "Webpay.Key"},
		"webpay secret":   {func(c *transbank.Config) { c.Webpay.Secret = "" }, "Webpay.Secret"},
		"oneclick key":    {func(c *transbank.Config) { c.Oneclick.Key = "" }, "Oneclick.Key"},
		"oneclick secret": {func(c *transbank.Config) { c.Oneclick.Secret = "" }, "Oneclick.Secret"},
		"protect prefix":  {func(c *transbank.Config) { c.Protect.Prefix = "" }, "Protect.Prefix"},
		"emulator path":   {func(c *transbank.Config) { c.Emulator.Path = "//" }, "Emulator.Path"},
		"redirect path": {func(c *transbank.Config) {
			c.FailureRedirects = []transbank.FailureRedirect{{Path: "x", Destination: "/"}}
		}, "FailureRedirects[0].Path"},
		"redirect destination": {func(c *transbank.Config) { c.FailureRedirects = []transbank.FailureRedirect{{Path: "/x"}} }, "FailureRedirects[0].Destination"},
		"redirect status": {func(c *transbank.Config) {
			c.FailureRedirects = []transbank.FailureRedirect{{Path: "/x", Destination: "/", Status: 200}}
		}, "FailureRedirects[0].Status"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := start(t, nil, tc.change)
			if err == nil || !strings.Contains(err.Error(), "transbank:") || !strings.Contains(err.Error(), tc.names) {
				t.Fatalf("err = %v, want a transbank error naming %s", err, tc.names)
			}
		})
	}
}

func TestValidRedirectStatusesStartUp(t *testing.T) {
	err := start(t, nil, func(c *transbank.Config) {
		c.FailureRedirects = []transbank.FailureRedirect{{Path: "/a", Destination: "/"}, {Path: "/b", Destination: "/", Status: 302}}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFromReturnsACopy(t *testing.T) {
	ctx := newApp(t, func(c *transbank.Config) {
		c.FailureRedirects = []transbank.FailureRedirect{{Path: "/a", Destination: "/"}}
	}).Context()

	first := transbank.From(ctx)
	first.Webpay.Key = "changed"
	first.FailureRedirects[0].Path = "/changed"

	second := transbank.From(ctx)
	if second.Webpay.Key != "597055555532" || second.FailureRedirects[0].Path != "/a" {
		t.Fatalf("From shares state: %+v", second)
	}
}

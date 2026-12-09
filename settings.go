package transbank

import "time"

// Environment selects which Transbank API the package calls.
type Environment string

const (
	// EnvironmentIntegration is the Transbank sandbox. It is the default.
	EnvironmentIntegration Environment = "integration"
	// EnvironmentProduction is the real Transbank API.
	EnvironmentProduction Environment = "production"
)

// Service names a Transbank product.
type Service string

const (
	// ServiceWebpay is Webpay Plus.
	ServiceWebpay Service = "webpay"
	// ServiceOneclick is Oneclick Mall.
	ServiceOneclick Service = "oneclick"
)

// The public sandbox credentials and names the package uses. The sandbox
// values are published by Transbank, so they are not secrets.
const (
	// Version is the version of this package, sent in the User-Agent header.
	Version = "0.1.0"
	// APIVersion is the version of the Transbank API the package calls.
	APIVersion = "v1.3"
	// IntegrationSecret is the public sandbox API secret of every service.
	IntegrationSecret = "579B532A7440BB0C9079DED94D31EA1615BACEB56610332264630D42D0A36B1C"
	// WebpayIntegrationKey is the sandbox commerce code of Webpay Plus.
	WebpayIntegrationKey = "597055555532"
	// OneclickIntegrationKey is the sandbox commerce code of Oneclick Mall.
	OneclickIntegrationKey = "597055555541"
	// OneclickIntegrationChildKey is a sandbox child commerce code of Oneclick Mall.
	OneclickIntegrationChildKey = "597055555542"
	// OneclickIntegrationChildKeyAlternative is another sandbox child commerce code of Oneclick Mall.
	OneclickIntegrationChildKeyAlternative = "597055555543"
	// WebpayTokenName is the query or form key that carries a Webpay Plus token.
	WebpayTokenName = "token_ws"
	// OneclickTokenName is the query or form key that carries a Oneclick token.
	OneclickTokenName = "TBK_TOKEN"
)

// Config holds every setting of the package. Each application changes the
// defaults with the functions it gives to [New]. Only the environment-specific
// settings read the environment: TRANSBANK_ENV, WEBPAY_KEY, WEBPAY_SECRET,
// ONECLICK_KEY, ONECLICK_SECRET, TRANSBANK_EMULATOR and
// TRANSBANK_PROTECT_CACHE.
type Config struct {
	// Environment is the Transbank API to call. It is [EnvironmentIntegration]
	// by default; TRANSBANK_ENV sets it to "integration" or "production" in any
	// case, and any other text stops the application from starting.
	Environment Environment
	// Timeout is how long a request to Transbank may take. It is 10 seconds by
	// default.
	Timeout time.Duration
	// Attempts is the total number of attempts of a retried request, like
	// Laravel's retry(3). It is 3 by default.
	Attempts int
	// Webpay holds the Webpay Plus credentials. They are the sandbox ones by
	// default; WEBPAY_KEY and WEBPAY_SECRET set them.
	Webpay Credentials
	// Oneclick holds the Oneclick Mall credentials. They are the sandbox ones
	// by default; ONECLICK_KEY and ONECLICK_SECRET set them.
	Oneclick Credentials
	// Emulator configures the local Webpay emulator.
	Emulator EmulatorConfig
	// Protect configures the one-shot token protection of return routes.
	Protect ProtectConfig
	// FailureRedirects lists the routes that redirect a failed Transbank
	// return. There are none by default.
	FailureRedirects []FailureRedirect
}

// Credentials is the pair of values that identify a commerce in a service.
type Credentials struct {
	// Key is the commerce code, sent as Tbk-Api-Key-Id.
	Key string
	// Secret is the API secret, sent as Tbk-Api-Key-Secret.
	Secret string
}

// EmulatorConfig configures the local Webpay emulator.
type EmulatorConfig struct {
	// Enabled turns the emulator on. It is off by default; TRANSBANK_EMULATOR
	// sets it.
	Enabled bool
	// Path is the URL path of the emulator page. It is "transbank/emulator" by
	// default.
	Path string
}

// ProtectConfig configures the one-shot token protection of return routes.
type ProtectConfig struct {
	// Enabled makes the protection consume a token stored when a transaction
	// is created. It is off by default.
	Enabled bool
	// Store is the cache store that holds the tokens. It is empty by default,
	// which means the default cache; TRANSBANK_PROTECT_CACHE sets it.
	Store string
	// Prefix starts the cache key of each token. It is "transbank|token" by
	// default.
	Prefix string
}

// FailureRedirect describes a route that redirects a failed Transbank return.
type FailureRedirect struct {
	// Path is the POST path of the route, for example "/webpay/failure".
	Path string
	// Destination is the path or absolute URL the browser is sent to.
	Destination string
	// Status is the redirect status code. Zero means [http.StatusSeeOther].
	Status int
}

// settings is the services value of the package: the resolved [Config]. It is
// never changed after [Package.Register] stores it.
type settings struct {
	cfg Config
}

// defaults returns the package defaults, the one place they are written. The
// environment and the application's functions change them in [Package.Register].
func defaults() Config {
	return Config{
		Environment: EnvironmentIntegration,
		Timeout:     10 * time.Second,
		Attempts:    3,
		Webpay:      Credentials{Key: WebpayIntegrationKey, Secret: IntegrationSecret},
		Oneclick:    Credentials{Key: OneclickIntegrationKey, Secret: IntegrationSecret},
		Emulator:    EmulatorConfig{Path: "transbank/emulator"},
		Protect:     ProtectConfig{Prefix: "transbank|token"},
	}
}

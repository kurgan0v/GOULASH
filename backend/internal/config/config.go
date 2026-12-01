// Package config reads the service configuration from environment variables and validates it.
//
// Load returns every problem at once, each naming the variable and never its value, so that a
// service with a broken configuration refuses to start with an error the operator can act on.
// Keys and the database URL are held as Secret, which is masked on every print path.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Names of the environment variables.
const (
	EnvHTTPAddr          = "HTTP_ADDR"
	EnvDatabaseURL       = "DATABASE_URL"
	EnvOpenRouterKey     = "OPENROUTER_API_KEY"
	EnvOpenRouterModel   = "OPENROUTER_MODEL"
	EnvYandexKey         = "YANDEX_SEARCH_API_KEY"
	EnvYandexFolder      = "YANDEX_FOLDER_ID"
	EnvRubPerUSD         = "RUB_PER_USD"
	EnvApifyToken        = "APIFY_TOKEN"
	EnvDaDataKey         = "DADATA_API_KEY"
	EnvTrustedProxies    = "TRUSTED_PROXIES"
	EnvCookieSecure      = "COOKIE_SECURE"
	EnvDailySearchBudget = "DAILY_SEARCH_BUDGET"
	EnvParallelSearches  = "PARALLEL_SEARCHES"
	EnvStaticDir         = "STATIC_DIR"
)

// Defaults of the optional variables.
const (
	DefaultHTTPAddr          = ":8080"
	DefaultModel             = "anthropic/claude-haiku-5.5"
	DefaultDailySearchBudget = 100
	DefaultParallelSearches  = 3
	// DefaultRubPerUSD converts the price of the search engine into dollars; set the current rate in RUB_PER_USD.
	DefaultRubPerUSD = 80
)

// Config is the validated configuration of the server.
type Config struct {
	HTTPAddr    string
	DatabaseURL Secret

	OpenRouterKey Secret
	// Model is the OpenRouter model ID, like "anthropic/claude-haiku-5.5".
	Model     string
	YandexKey Secret
	// YandexFolder is the Yandex Cloud folder the search engine bills.
	YandexFolder string
	ApifyKey     Secret
	DaDataKey    Secret

	// TrustedProxies are the networks of the reverse proxies whose X-Forwarded-For names the
	// client. Empty means the direct peer is always the client.
	TrustedProxies []netip.Prefix
	// CookieSecure marks the visitor cookie Secure; off only for plain-http local development.
	CookieSecure bool
	// DailySearchBudget is how many new, paid searches all visitors together may start a day.
	DailySearchBudget int
	// ParallelSearches is how many searches run at once; the rest wait for their turn.
	ParallelSearches int
	// StaticDir, when set, is the built web interface the server also serves.
	StaticDir string
	// RubPerUSD is the exchange rate the costs are shown with.
	RubPerUSD float64
}

// LookupFunc reads one environment variable; os.LookupEnv is the production one.
type LookupFunc func(name string) (string, bool)

// Load reads and validates the configuration.
func Load(lookup LookupFunc) (Config, error) {
	var errs []error
	get := func(name string) string {
		v, _ := lookup(name)
		return strings.TrimSpace(v)
	}
	secret := func(name string) Secret {
		v := get(name)
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
		return NewSecret(v)
	}
	number := func(name string, def, lo, hi int) int {
		v := get(name)
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || n > hi {
			errs = append(errs, fmt.Errorf("%s must be a whole number from %d to %d", name, lo, hi))
			return def
		}
		return n
	}

	cfg := Config{
		HTTPAddr:          cmpOr(get(EnvHTTPAddr), DefaultHTTPAddr),
		DatabaseURL:       secret(EnvDatabaseURL),
		OpenRouterKey:     secret(EnvOpenRouterKey),
		Model:             cmpOr(get(EnvOpenRouterModel), DefaultModel),
		YandexKey:         secret(EnvYandexKey),
		YandexFolder:      get(EnvYandexFolder),
		ApifyKey:          secret(EnvApifyToken),
		DaDataKey:         secret(EnvDaDataKey),
		CookieSecure:      true,
		DailySearchBudget: number(EnvDailySearchBudget, DefaultDailySearchBudget, 1, 100000),
		ParallelSearches:  number(EnvParallelSearches, DefaultParallelSearches, 1, 32),
		StaticDir:         get(EnvStaticDir),
	}
	if cfg.YandexFolder == "" {
		errs = append(errs, fmt.Errorf("%s is required", EnvYandexFolder))
	}
	cfg.RubPerUSD = float64(number(EnvRubPerUSD, DefaultRubPerUSD, 1, 1000))
	if _, _, err := net.SplitHostPort(cfg.HTTPAddr); err != nil {
		errs = append(errs, fmt.Errorf("%s must be host:port, like :8080", EnvHTTPAddr))
	}
	if !strings.Contains(cfg.Model, "/") {
		errs = append(errs, fmt.Errorf("%s must be an OpenRouter model ID like %s", EnvOpenRouterModel, DefaultModel))
	}
	if v := get(EnvCookieSecure); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s must be true or false", EnvCookieSecure))
		}
		cfg.CookieSecure = b || err != nil
	}
	for item := range strings.SplitSeq(get(EnvTrustedProxies), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		p, err := netip.ParsePrefix(item)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s must be a comma-separated list of networks like 172.16.0.0/12", EnvTrustedProxies))
			break
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, p.Masked())
	}
	return cfg, errors.Join(errs...)
}

func cmpOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

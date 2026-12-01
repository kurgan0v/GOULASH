package config

import (
	"strings"
	"testing"
)

func env(vars map[string]string) LookupFunc {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func complete() map[string]string {
	return map[string]string{
		EnvDatabaseURL:   "postgres://u:db-password@localhost/goulash",
		EnvOpenRouterKey: "sk-or-key",
		EnvYandexKey:     "yandex-key",
		EnvYandexFolder:  "b1gfolder",
		EnvApifyToken:    "apify-key",
		EnvDaDataKey:     "dadata-key",
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	cfg, err := Load(env(complete()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != DefaultHTTPAddr || cfg.Model != DefaultModel || !cfg.CookieSecure ||
		cfg.DailySearchBudget != DefaultDailySearchBudget || cfg.ParallelSearches != DefaultParallelSearches {
		t.Errorf("config %+v", cfg)
	}
	if cfg.YandexKey.Reveal() != "yandex-key" || cfg.YandexFolder != "b1gfolder" || cfg.RubPerUSD != DefaultRubPerUSD {
		t.Error("a key was not read")
	}
}

func TestLoadReportsEveryProblemWithoutValues(t *testing.T) {
	vars := complete()
	delete(vars, EnvApifyToken)
	vars[EnvOpenRouterKey] = ""
	vars[EnvDailySearchBudget] = "lots"
	vars[EnvTrustedProxies] = "10.0.0.0/8, not-a-network"
	vars[EnvCookieSecure] = "maybe"
	vars[EnvHTTPAddr] = "8080"
	_, err := Load(env(vars))
	if err == nil {
		t.Fatal("no error")
	}
	for _, name := range []string{EnvApifyToken, EnvOpenRouterKey, EnvDailySearchBudget, EnvTrustedProxies, EnvCookieSecure, EnvHTTPAddr} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the error does not name %s: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), "db-password") || strings.Contains(err.Error(), "not-a-network") {
		t.Errorf("the error quotes a value: %v", err)
	}
}

func TestLoadKeepsCookiesSecureUnlessTurnedOffExplicitly(t *testing.T) {
	vars := complete()
	vars[EnvCookieSecure] = "false"
	if cfg, err := Load(env(vars)); err != nil || cfg.CookieSecure {
		t.Errorf("false: secure %v, %v", cfg.CookieSecure, err)
	}
	vars[EnvCookieSecure] = "nope"
	if cfg, _ := Load(env(vars)); !cfg.CookieSecure {
		t.Error("an unreadable value turned Secure off")
	}
}

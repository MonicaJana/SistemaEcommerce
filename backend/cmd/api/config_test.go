package main

import "testing"

func TestLoadConfigUsesDevelopmentDefaults(t *testing.T) {
	cfg, err := loadConfig(func(string) string { return "" })
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}

	if cfg.appEnv != "development" || cfg.httpAddr != ":8080" || cfg.dbPath != "./data/ecommerce.db" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.sessionCookieSecure {
		t.Fatal("development cookie should not require Secure")
	}
}

func TestLoadConfigRequiresSecureCookieInProduction(t *testing.T) {
	env := map[string]string{
		"APP_ENV":               "production",
		"SESSION_COOKIE_SECURE": "false",
	}

	if _, err := loadConfig(func(key string) string { return env[key] }); err == nil {
		t.Fatal("loadConfig() accepted an insecure production cookie")
	}
}

func TestLoadConfigRejectsInvalidCORSOrigin(t *testing.T) {
	env := map[string]string{"CORS_ALLOWED_ORIGINS": "ftp://localhost:5173"}
	if _, err := loadConfig(func(key string) string { return env[key] }); err == nil {
		t.Fatal("loadConfig() accepted a non-HTTP CORS origin")
	}
}

package main

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type config struct {
	appEnv              string
	httpAddr            string
	dbPath              string
	corsAllowedOrigins  []string
	sessionCookieSecure bool
	logLevel            string
}

func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{
		appEnv:             valueOrDefault(getenv("APP_ENV"), "development"),
		httpAddr:           valueOrDefault(getenv("HTTP_ADDR"), ":8080"),
		dbPath:             valueOrDefault(getenv("DB_PATH"), "./data/ecommerce.db"),
		corsAllowedOrigins: splitNonEmpty(valueOrDefault(getenv("CORS_ALLOWED_ORIGINS"), "http://localhost:5173")),
		logLevel:           strings.ToLower(valueOrDefault(getenv("LOG_LEVEL"), "info")),
	}

	switch cfg.appEnv {
	case "development", "production":
	default:
		return config{}, fmt.Errorf("APP_ENV debe ser development o production")
	}

	if _, port, err := net.SplitHostPort(cfg.httpAddr); err != nil {
		return config{}, fmt.Errorf("HTTP_ADDR inválido: %w", err)
	} else if number, err := strconv.Atoi(port); err != nil || number < 0 || number > 65535 {
		return config{}, fmt.Errorf("HTTP_ADDR debe incluir un puerto entre 0 y 65535")
	}
	if strings.TrimSpace(cfg.dbPath) == "" {
		return config{}, fmt.Errorf("DB_PATH no puede estar vacío")
	}
	if len(cfg.corsAllowedOrigins) == 0 {
		return config{}, fmt.Errorf("CORS_ALLOWED_ORIGINS debe incluir al menos un origen")
	}
	for _, origin := range cfg.corsAllowedOrigins {
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
			return config{}, fmt.Errorf("origen CORS inválido: %q", origin)
		}
	}

	secureValue := strings.ToLower(valueOrDefault(getenv("SESSION_COOKIE_SECURE"), strconvBool(cfg.appEnv == "production")))
	if secureValue != "true" && secureValue != "false" {
		return config{}, fmt.Errorf("SESSION_COOKIE_SECURE debe ser true o false")
	}
	cfg.sessionCookieSecure = secureValue == "true"
	if cfg.appEnv == "production" && !cfg.sessionCookieSecure {
		return config{}, fmt.Errorf("SESSION_COOKIE_SECURE debe ser true en production")
	}

	switch cfg.logLevel {
	case "debug", "info", "warn", "error":
	default:
		return config{}, fmt.Errorf("LOG_LEVEL debe ser debug, info, warn o error")
	}

	return cfg, nil
}

func loadProcessConfig() (config, error) {
	return loadConfig(os.Getenv)
}

func valueOrDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func splitNonEmpty(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if origin := strings.TrimSpace(part); origin != "" {
			result = append(result, origin)
		}
	}
	return result
}

func strconvBool(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

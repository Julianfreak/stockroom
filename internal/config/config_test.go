package config

import (
	"strings"
	"testing"
)

func validEnv() map[string]string {
	return map[string]string{
		"JWT_USERNAME":         "operator",
		"JWT_PASSWORD":         "strong-password",
		"JWT_SECRET":           "0123456789abcdef0123456789abcdef",
		"GOOGLE_CLIENT_ID":     "client-id",
		"GOOGLE_CLIENT_SECRET": "client-secret",
		"GOOGLE_REDIRECT_URL":  "http://localhost:8082/auth/google/callback",
	}
}

func envLookup(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadFromAppliesDefaults(t *testing.T) {
	cfg, err := LoadFrom(envLookup(validEnv()))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.Port != defaultPort {
		t.Errorf("Port = %d, want %d", cfg.Port, defaultPort)
	}
	if cfg.DatabaseURL != defaultDatabaseURL {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, defaultDatabaseURL)
	}
	if cfg.CookieSecure {
		t.Error("CookieSecure = true, want false")
	}
	if cfg.JWT.Username != "operator" || cfg.JWT.Password != "strong-password" ||
		cfg.JWT.Secret != "0123456789abcdef0123456789abcdef" {
		t.Errorf("JWT config not loaded as expected: %+v", cfg.JWT)
	}
	if cfg.Google.ClientID != "client-id" || cfg.Google.ClientSecret != "client-secret" ||
		cfg.Google.RedirectURL != "http://localhost:8082/auth/google/callback" {
		t.Errorf("Google config not loaded as expected: %+v", cfg.Google)
	}
}

func TestLoadFromAcceptsExplicitValues(t *testing.T) {
	values := validEnv()
	values["PORT"] = "9090"
	values["DATABASE_URL"] = "postgres://user:pass@db:5432/stockroom?sslmode=require"
	values["COOKIE_SECURE"] = "true"

	cfg, err := LoadFrom(envLookup(values))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.Port != 9090 {
		t.Errorf("Port = %d, want 9090", cfg.Port)
	}
	if cfg.DatabaseURL != "postgres://user:pass@db:5432/stockroom?sslmode=require" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if !cfg.CookieSecure {
		t.Error("CookieSecure = false, want true")
	}
}

func TestLoadFromRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(map[string]string)
		wantErr string
	}{
		{
			name:    "non-numeric port",
			mutate:  func(v map[string]string) { v["PORT"] = "not-a-number" },
			wantErr: "PORT must be an integer between 1 and 65535",
		},
		{
			name:    "port zero",
			mutate:  func(v map[string]string) { v["PORT"] = "0" },
			wantErr: "PORT must be an integer between 1 and 65535",
		},
		{
			name:    "port above range",
			mutate:  func(v map[string]string) { v["PORT"] = "65536" },
			wantErr: "PORT must be an integer between 1 and 65535",
		},
		{
			name:    "invalid cookie secure",
			mutate:  func(v map[string]string) { v["COOKIE_SECURE"] = "sometimes" },
			wantErr: "COOKIE_SECURE must be a boolean",
		},
		{
			name:    "missing jwt username",
			mutate:  func(v map[string]string) { delete(v, "JWT_USERNAME") },
			wantErr: "JWT_USERNAME must not be empty",
		},
		{
			name:    "missing jwt password",
			mutate:  func(v map[string]string) { delete(v, "JWT_PASSWORD") },
			wantErr: "JWT_PASSWORD must not be empty",
		},
		{
			name:    "missing jwt secret",
			mutate:  func(v map[string]string) { delete(v, "JWT_SECRET") },
			wantErr: "JWT_SECRET must not be empty",
		},
		{
			name:    "short jwt secret",
			mutate:  func(v map[string]string) { v["JWT_SECRET"] = strings.Repeat("a", 31) },
			wantErr: "JWT_SECRET must be at least 32 bytes",
		},
		{
			name:    "missing google client id",
			mutate:  func(v map[string]string) { delete(v, "GOOGLE_CLIENT_ID") },
			wantErr: "GOOGLE_CLIENT_ID must not be empty",
		},
		{
			name:    "missing google client secret",
			mutate:  func(v map[string]string) { delete(v, "GOOGLE_CLIENT_SECRET") },
			wantErr: "GOOGLE_CLIENT_SECRET must not be empty",
		},
		{
			name:    "missing google redirect url",
			mutate:  func(v map[string]string) { delete(v, "GOOGLE_REDIRECT_URL") },
			wantErr: "GOOGLE_REDIRECT_URL must not be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := validEnv()
			tt.mutate(values)
			_, err := LoadFrom(envLookup(values))
			if err == nil {
				t.Fatal("LoadFrom() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("LoadFrom() error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadFromAggregatesMultipleErrors(t *testing.T) {
	values := validEnv()
	values["PORT"] = "invalid"
	values["COOKIE_SECURE"] = "invalid"
	delete(values, "JWT_USERNAME")
	delete(values, "GOOGLE_CLIENT_ID")

	_, err := LoadFrom(envLookup(values))
	if err == nil {
		t.Fatal("LoadFrom() error = nil, want error")
	}
	for _, want := range []string{
		"PORT must be an integer between 1 and 65535",
		"COOKIE_SECURE must be a boolean",
		"JWT_USERNAME must not be empty",
		"GOOGLE_CLIENT_ID must not be empty",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("LoadFrom() error = %q, want substring %q", err, want)
		}
	}
}

func TestLoadFromDoesNotApplyDefaultsWhenLoadFails(t *testing.T) {
	cfg, err := LoadFrom(envLookup(map[string]string{}))
	if err == nil {
		t.Fatal("LoadFrom() error = nil, want error")
	}
	if cfg != (Config{}) {
		t.Errorf("LoadFrom() config = %+v, want zero Config on error", cfg)
	}
}

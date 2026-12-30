package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

const (
	defaultPort        = 8089
	defaultDatabaseURL = "postgres://stockroom:stockroom@localhost:5432/stockroom?sslmode=disable" //nolint:gosec // Credenciales locales de desarrollo documentadas en README.
	minJWTSecretBytes  = 32
)

// Config contains the validated runtime configuration of the API.
type Config struct {
	Port         int
	DatabaseURL  string
	CookieSecure bool
	JWT          JWTConfig
	Google       GoogleConfig
}

type JWTConfig struct {
	Username string
	Password string
	Secret   string
}

type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// Load reads and validates the configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads and validates the configuration from a custom environment
// lookup function, which makes configuration handling testable.
func LoadFrom(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:        defaultPort,
		DatabaseURL: defaultDatabaseURL,
		JWT: JWTConfig{
			Username: getenv("JWT_USERNAME"),
			Password: getenv("JWT_PASSWORD"),
			Secret:   getenv("JWT_SECRET"),
		},
		Google: GoogleConfig{
			ClientID:     getenv("GOOGLE_CLIENT_ID"),
			ClientSecret: getenv("GOOGLE_CLIENT_SECRET"),
			RedirectURL:  getenv("GOOGLE_REDIRECT_URL"),
		},
	}

	var errs []error

	if rawPort := getenv("PORT"); rawPort != "" {
		port, err := strconv.Atoi(rawPort)
		if err != nil || port < 1 || port > 65535 {
			errs = append(errs, errors.New("PORT must be an integer between 1 and 65535"))
		} else {
			cfg.Port = port
		}
	}

	if rawSecure := getenv("COOKIE_SECURE"); rawSecure != "" {
		secure, err := strconv.ParseBool(rawSecure)
		if err != nil {
			errs = append(errs, errors.New("COOKIE_SECURE must be a boolean"))
		} else {
			cfg.CookieSecure = secure
		}
	}

	if rawDatabaseURL := getenv("DATABASE_URL"); rawDatabaseURL != "" {
		cfg.DatabaseURL = rawDatabaseURL
	}

	if cfg.JWT.Username == "" {
		errs = append(errs, errors.New("JWT_USERNAME must not be empty"))
	}
	if cfg.JWT.Password == "" {
		errs = append(errs, errors.New("JWT_PASSWORD must not be empty"))
	}
	if cfg.JWT.Secret == "" {
		errs = append(errs, errors.New("JWT_SECRET must not be empty"))
	} else if len([]byte(cfg.JWT.Secret)) < minJWTSecretBytes {
		errs = append(errs, fmt.Errorf("JWT_SECRET must be at least %d bytes", minJWTSecretBytes))
	}

	if cfg.Google.ClientID == "" {
		errs = append(errs, errors.New("GOOGLE_CLIENT_ID must not be empty"))
	}
	if cfg.Google.ClientSecret == "" {
		errs = append(errs, errors.New("GOOGLE_CLIENT_SECRET must not be empty"))
	}
	if cfg.Google.RedirectURL == "" {
		errs = append(errs, errors.New("GOOGLE_REDIRECT_URL must not be empty"))
	}

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

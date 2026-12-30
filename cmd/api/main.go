package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	httpSwagger "github.com/swaggo/http-swagger"

	_ "github.com/Julianfreak/stockroom/docs"
	"github.com/Julianfreak/stockroom/internal/auth"
	"github.com/Julianfreak/stockroom/internal/config"
	"github.com/Julianfreak/stockroom/internal/httpapi"
	"github.com/Julianfreak/stockroom/internal/inventory"
	"github.com/Julianfreak/stockroom/internal/maintenance"
	"github.com/Julianfreak/stockroom/internal/postgres"
)

// @title           Stockroom Inventory API
// @version         1.0
// @description     API de gestión de existencias para un servicio de referencia en Go.
// @termsOfService  http://swagger.io/terms/
// @contact.name   Soporte Técnico
// @contact.email  support@swagger.io
// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html
// @host      localhost:8089
// @schemes   http
// @BasePath  /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter "Bearer" followed by a space and a valid JWT.
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (runErr error) {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serve(ctx, cfg)
}

func serve(ctx context.Context, cfg config.Config) (runErr error) {
	tokenManager, err := auth.NewManager(cfg.JWT.Username, cfg.JWT.Password, cfg.JWT.Secret)
	if err != nil {
		return fmt.Errorf("configure JWT authentication: %w", err)
	}
	googleAuth, err := auth.NewGoogleOIDCAuthenticator(
		cfg.Google.ClientID,
		cfg.Google.ClientSecret,
		cfg.Google.RedirectURL,
	)
	if err != nil {
		return fmt.Errorf("configure Google OpenID Connect: %w", err)
	}

	dbCtx, cancelDB := context.WithTimeout(ctx, 10*time.Second)
	defer cancelDB()
	store, err := postgres.Open(dbCtx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("initialize PostgreSQL: %w", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close PostgreSQL connection: %w", err))
		}
	}()

	cleanupCtx, cancelCleanup := context.WithCancel(ctx)
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		maintenance.NewIdempotencyCleanupWorker(
			store,
			maintenance.DefaultIdempotencyCleanupInterval,
			maintenance.DefaultIdempotencyCleanupBatchSize,
			slog.Default(),
		).Run(cleanupCtx)
	}()
	defer func() {
		cancelCleanup()
		<-cleanupDone
	}()

	service := inventory.NewService(store)
	mux := httpapi.NewHandler(service, store).Routes()
	imageHandler := httpapi.NewItemImageHandler(store)
	mux.Handle("POST /items/{sku}/images", http.HandlerFunc(imageHandler.Upload))
	mux.Handle("GET /items/{sku}/images", http.HandlerFunc(imageHandler.List))
	mux.Handle("GET /items/{sku}/images/{imageID}", http.HandlerFunc(imageHandler.Get))
	mux.Handle("POST /auth/token", httpapi.NewTokenHandler(tokenManager))
	mux.Handle("POST /auth/login", httpapi.NewCredentialLoginHandler(tokenManager, cfg.CookieSecure))
	mux.Handle("GET /auth/session", httpapi.NewSessionHandler())
	mux.Handle("POST /auth/logout", httpapi.NewLogoutHandler(cfg.CookieSecure))
	mux.Handle("GET /auth/google/login", httpapi.NewGoogleLoginHandler(googleAuth, cfg.CookieSecure))
	mux.Handle("GET /auth/google/callback", httpapi.NewGoogleCallbackHandler(googleAuth, tokenManager, cfg.CookieSecure))
	mux.Handle("/swagger/", httpSwagger.WrapHandler)

	server := newHTTPServer(cfg.Port, httpapi.NewAuthMiddleware(tokenManager)(mux))
	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("starting inventory API", "address", server.Addr)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server: %w", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("gracefully shut down HTTP server: %w", err)
		}
		if err := <-serverErrors; !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server: %w", err)
		}
	}
	return nil
}

func newHTTPServer(port int, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + strconv.Itoa(port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

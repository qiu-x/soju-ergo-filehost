package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stando/internal/auth"
	"stando/internal/fileupload"
	"stando/internal/log"

	"github.com/lmittmann/tint"
)

type Config struct {
	Host        string
	Port        string
	StoragePath string
	ErgoAPI     string
	ErgoBearer  string
}

func newConfig(args []string) (Config, error) {
	var cfg Config
	flags := flag.NewFlagSet(args[0], flag.ExitOnError)
	flags.StringVar(&cfg.Host, "host", "0.0.0.0", "Application Host IP")
	flags.StringVar(&cfg.Port, "port", "8080", "Application Port")
	flags.StringVar(&cfg.StoragePath, "storage-path", "./uploads", "Storage Path")
	flags.StringVar(&cfg.ErgoAPI, "ergo-api", "http://127.0.0.1:8089", "Ergo API host")
	flags.StringVar(&cfg.ErgoBearer, "ergo-bearer", "mysecret", "Ergo API bearer")
	err := flags.Parse(args[1:])
	if err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func NewServer(
	logger *slog.Logger,
	fileUploadHandler http.Handler,
) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/uploads", fileUploadHandler)
	mux.Handle("/uploads/", fileUploadHandler)

	var handler http.Handler = mux
	handler = log.LoggerMiddleware(logger, handler)
	return handler
}

func run(ctx context.Context, w io.Writer, e io.Writer, args []string) error {
	ctx, cancel := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	cfg, err := newConfig(args)
	if err != nil {
		return fmt.Errorf("error parsing cmd args: %v\n", err)
	}

	fileHandler, err := fileupload.New(cfg.StoragePath)
	if err != nil {
		return fmt.Errorf("failed to create file uploader: %v\n", err)
	}

	ergoAuth, err := auth.New(cfg.ErgoAPI)
	if err != nil {
		return fmt.Errorf("failed to create authenticator: %v\n", err)
	}

	fileUploadHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := fileupload.Handler{
			Uploader: fileHandler,
			Auth:     *ergoAuth,
			Bearer:   cfg.ErgoBearer,
		}
		h.ServeHTTP(w, r)
	})

	logger := slog.New(tint.NewHandler(w, nil))

	srv := NewServer(
		logger,
		fileUploadHandler,
	)
	httpServer := &http.Server{
		Addr:           net.JoinHostPort(cfg.Host, cfg.Port),
		Handler:        srv,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   30 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	var errChan chan (error)
	go func() {
		logger.Info("Listening on",
			slog.String("host", cfg.Host),
			slog.String("port", cfg.Port),
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errChan <- fmt.Errorf("error listening and serving: %s\n", err)
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutting down gracefully...")
		shutdownCtx, timeoutCancel := context.WithTimeout(ctx, 10*time.Second)
		defer timeoutCancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			_, _ = fmt.Fprintf(e, "error shutting down http server: %s\n", err)
			return err
		}
		return nil
	case <-errChan:
		return err
	}
}

func main() {
	ctx := context.Background()
	if err := run(ctx, os.Stdout, os.Stderr, os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}

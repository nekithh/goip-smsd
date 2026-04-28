package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sms-server/goip-sms/internal/config"
	"github.com/sms-server/goip-sms/internal/httpserver"
	"github.com/sms-server/goip-sms/internal/sender"
	"github.com/sms-server/goip-sms/internal/storage"
	"github.com/sms-server/goip-sms/internal/udp"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := newLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.PG.PGDSN())
	if err != nil {
		log.Error("pg connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := storage.ApplyMigrations(ctx, pool); err != nil {
		log.Error("migrations", "err", err)
		os.Exit(1)
	}

	st := &storage.Store{Pool: pool, Spool: cfg.SpoolDir}

	var snd *sender.Client
	if cfg.Outbound.Enabled && strings.TrimSpace(cfg.Outbound.Host) != "" {
		addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", cfg.Outbound.Host, cfg.Outbound.Port))
		if err != nil {
			log.Error("outbound addr", "err", err)
			os.Exit(1)
		}
		snd = &sender.Client{Addr: addr, Pass: cfg.Outbound.Password, Timeout: cfg.Outbound.Timeout}
	} else if cfg.Outbound.Enabled {
		log.Warn("outbound enabled but OUTBOUND_HOST is empty")
	}

	udpAddr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", cfg.BindHost, cfg.BindPort))
	if err != nil {
		log.Error("udp bind addr", "err", err)
		os.Exit(1)
	}
	udpsrv := &udp.Server{
		Addr:  udpAddr,
		Store: st,
		Cfg:   &cfg,
		Log:   log,
	}

	errCh := make(chan error, 2)
	go func() {
		err := udpsrv.ListenAndServe(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			errCh <- err
		}
	}()

	mux := httpserver.NewMux(log, st, &cfg, udpsrv, snd)
	srv := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      mux,
		ReadTimeout:  60 * time.Second,
		WriteTimeout: 120 * time.Second,
	}
	go func() {
		log.Info("http listening", "addr", cfg.HTTPAddr)
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Error("http shutdown", "err", err)
		}
	case err := <-errCh:
		if err != nil {
			log.Error("serve", "err", err)
			stop()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutdownCtx)
			os.Exit(1)
		}
	}
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})
	return slog.New(h)
}

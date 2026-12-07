package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"trunadarmadr/internal/config"
	"trunadarmadr/internal/crypto"
	"trunadarmadr/internal/peerapi"
	"trunadarmadr/internal/store"
	"trunadarmadr/internal/userapi"
)

// newNode loads (or creates) the node keys and builds a peer node whose
// outgoing HTTPS client trusts the system roots plus the optional dev CA.
func newNode(ctx context.Context, cfg config.Config, st *store.Store) (*peerapi.Node, error) {
	keys, _, err := st.LoadOrCreateNodeKeys(ctx, cfg.KeyPassphrase)
	if err != nil {
		return nil, err
	}
	node, err := peerapi.New(cfg.NodeHostname, keys, st)
	if err != nil {
		return nil, err
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if cfg.PeerCAFile != "" {
		pem, err := os.ReadFile(cfg.PeerCAFile)
		if err != nil {
			return nil, err
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("no certificates found in %s", cfg.PeerCAFile)
		}
	}
	node.HTTP = peerapi.NewHTTPClient(pool)
	return node, nil
}

func serve(parent context.Context, cfg config.Config, st *store.Store) error {
	if cfg.TLSCertFile == "" || cfg.TLSKeyFile == "" {
		return errors.New("TRUNA_TLS_CERT and TRUNA_TLS_KEY must be set")
	}
	node, err := newNode(parent, cfg, st)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	api := userapi.New(st, node, cfg.SessionSecret, cfg.CookieSecure)
	if err := api.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return err
	}
	api.SetSendLimit(cfg.SendLimitPerHour)
	newSrv := func(addr string, h http.Handler) *http.Server {
		return &http.Server{
			Addr: addr, Handler: h,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
	}
	peerSrv := newSrv(cfg.PeerAddr, node.Handler())
	peerSrv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS13}
	userSrv := newSrv(cfg.UserAddr, api.Handler())

	go node.RunOutbox(ctx, 5*time.Second)
	api.AuditRetention = time.Duration(cfg.AuditRetentionDays) * 24 * time.Hour
	go api.RunMaintenance(ctx.Done(), time.Hour)

	errCh := make(chan error, 2)
	go func() {
		errCh <- fmt.Errorf("peer listener: %w", peerSrv.ListenAndServeTLS(cfg.TLSCertFile, cfg.TLSKeyFile))
	}()
	go func() {
		errCh <- fmt.Errorf("user listener: %w", userSrv.ListenAndServe())
	}()

	fmt.Println("node:        ", node.Host)
	fmt.Println("fingerprint: ", crypto.Fingerprint(node.Keys.SignPub, node.Keys.EncPub))
	fmt.Println("peer API:    ", "https://"+node.Host, "(listening on", cfg.PeerAddr+")")
	fmt.Println("user API:    ", "http://"+cfg.UserAddr, "(put a TLS reverse proxy in front in production)")

	var runErr error
	select {
	case <-ctx.Done():
		fmt.Println("shutting down...")
	case runErr = <-errCh:
	}
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = peerSrv.Shutdown(shutdownCtx)
	_ = userSrv.Shutdown(shutdownCtx)

	if runErr != nil && !errors.Is(runErr, http.ErrServerClosed) {
		return runErr
	}
	return nil
}

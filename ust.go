// Package buyer exposes the embeddable Go SDK. It is a thin public facade over
// the same application services used by the CLI and protocol-neutral tool handler.
package ust

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/mcqwyhud/unified-service-tool/internal/catalog"
	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
	"github.com/mcqwyhud/unified-service-tool/internal/providerhttp"
	"github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
	"github.com/mcqwyhud/unified-service-tool/internal/purchase"
	"github.com/mcqwyhud/unified-service-tool/internal/runtimeconfig"
	"github.com/mcqwyhud/unified-service-tool/internal/toolhandler"
)

var (
	ErrProviderRejected = purchase.ErrProviderRejected
	ErrPurchaseOutcomeUnknown = purchase.ErrPurchaseOutcomeUnknown
	ErrPurchaseInProgress = purchase.ErrPurchaseInProgress
	ErrIdempotencyConflict = purchase.ErrIdempotencyConflict
)

type Options struct {
	ConfigPath string
	ConfigDir string
	DatabasePath string
	CacheDir string
	HTTPClient *http.Client
}

type Client struct {
	service *purchase.Service
	handler *toolhandler.Handler
	store *purchase.SQLiteStore
}

func New(options Options) (*Client, error) {
	configDir := strings.TrimSpace(options.ConfigDir)
	dbPath := strings.TrimSpace(options.DatabasePath)
	configPath := strings.TrimSpace(options.ConfigPath)
	if configPath != "" {
		cfg, paths, err := runtimeconfig.LoadResolved(configPath)
		if err != nil { return nil, err }
		if configDir == "" { configDir = paths.ProviderConfigDir }
		if dbPath == "" { dbPath = paths.Database }
		_ = cfg
	} else if configDir == "" {
		defaultPath, err := runtimeconfig.DefaultPath()
		if err != nil { return nil, err }
		if _, err := os.Stat(defaultPath); err != nil {
			if os.IsNotExist(err) { return nil, errors.New("UST config file not found; create ust.yaml with 'ust init' or set Options.ConfigDir") }
			return nil, err
		}
		_, paths, err := runtimeconfig.LoadResolved(defaultPath)
		if err != nil { return nil, err }
		configDir = paths.ProviderConfigDir
		if dbPath == "" { dbPath = paths.Database }
	}
	if configDir == "" { return nil, errors.New("provider configuration directory is required") }
	configs, err := providerconfig.LoadDirectory(configDir)
	if err != nil { return nil, err }
	if len(configs) == 0 { return nil, errors.New("no provider configurations are installed") }
	registry, err := catalog.LoadRegistry(filepath.Join(configDir, "capabilities"))
	if err != nil { return nil, err }
	if strings.TrimSpace(options.CacheDir) == "" { options.CacheDir = filepath.Join(filepath.Dir(configDir), "data", "cache") }
	providers := make([]purchase.Provider, 0, len(configs))
	for _, cfg := range configs {
		provider, createErr := providerhttp.New(cfg, providerruntime.New(options.HTTPClient), providerhttp.Options{Registry:registry, CacheDir:options.CacheDir})
		if createErr != nil { return nil, createErr }
		providers = append(providers, provider)
	}
	if dbPath == "" {
		defaultConfig := runtimeconfig.Default()
		defaultPath, err := runtimeconfig.DefaultPath()
		if err != nil { return nil, err }
		resolved, err := runtimeconfig.Resolve(defaultPath, defaultConfig)
		if err != nil { return nil, err }
		dbPath = resolved.Database
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil { return nil, err }
	store, err := purchase.OpenSQLiteStore(dbPath)
	if err != nil { return nil, err }
	service, err := purchase.NewServiceWithStore(store, providers...)
	if err != nil { _ = store.Close(); return nil, err }
	handler, err := toolhandler.New(service)
	if err != nil { _ = store.Close(); return nil, err }
	return &Client{service:service, handler:handler, store:store}, nil
}

// Call dispatches a protocol-neutral tool by its stable tool ID.
func (c *Client) Call(ctx context.Context, toolID string, input json.RawMessage) (any, error) {
	return c.handler.Call(ctx, toolID, input)
}

func (c *Client) Close() error {
	if c == nil || c.store == nil { return nil }
	return c.store.Close()
}

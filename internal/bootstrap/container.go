// Package bootstrap is the composition root. It is the only package that knows
// every concrete adapter: it reads configuration, chooses implementations for
// each port, builds the application services and starts the processes.
//
// Dependencies are wired explicitly (no DI framework) so the full object graph
// can be read top to bottom in this package.
package bootstrap

import (
	"context"
	"errors"
	"log/slog"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/application/provider"
	"ape-control-plane/internal/application/tenant"
	"ape-control-plane/internal/application/user"
	"ape-control-plane/internal/domain/identity"
	cacheredis "ape-control-plane/internal/infrastructure/cache/redis"
	"ape-control-plane/internal/infrastructure/config"
	"ape-control-plane/internal/infrastructure/notification"
	"ape-control-plane/internal/infrastructure/openwifi"
	"ape-control-plane/internal/infrastructure/persistence/postgres"
	"ape-control-plane/internal/infrastructure/security"
	"ape-control-plane/migrations"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
)

// Repositories groups the persistence adapters.
type Repositories struct {
	Users     port.UserRepository
	Providers port.ProviderRepository
	Tenants   port.TenantRepository
}

// Services groups the application use cases.
type Services struct {
	User     *user.Service
	Provider *provider.Service
	Tenant   *tenant.Service
}

// Container holds the wired object graph of a process and its resources.
type Container struct {
	Config            config.Config
	Log               *slog.Logger
	Tx                port.Transactor
	Repos             Repositories
	DependencyChecker *postgres.DependencyChecker
	MetricsReader     *postgres.MetricsReader
	UserProvisioner   *postgres.UserProvisioner
	Mailer            port.InvitationMailer
	Services          Services
	Tokens            *security.JWTService

	// OpenWiFi core APIs.
	Gateway   port.DeviceGateway
	Firmwares port.FirmwareCatalog

	db      *pgxpool.Pool
	redis   *goredis.Client
	closers []func() error
}

// NewContainer connects to the configured infrastructure and wires every service.
func NewContainer(ctx context.Context, cfg config.Config, log *slog.Logger) (*Container, error) {
	c := &Container{Config: cfg, Log: log}
	if err := c.connect(ctx); err != nil {
		_ = c.Close()
		return nil, err
	}
	c.wire()
	return c, nil
}

func (c *Container) connect(ctx context.Context) error {
	cfg := c.Config
	if cfg.Database.URL == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := postgres.Open(ctx, cfg.Database.URL, cfg.Database.MaxConns)
	if err != nil {
		return err
	}
	c.db = pool
	c.closers = append(c.closers, func() error { pool.Close(); return nil })
	if cfg.Database.AutoMigrate {
		if err := postgres.Migrate(ctx, pool, migrations.FS, c.Log); err != nil {
			return err
		}
	}

	if cfg.Redis.Addr != "" {
		client, err := cacheredis.NewClient(ctx, cfg.Redis.Addr, cfg.Redis.Password)
		if err != nil {
			return err
		}
		c.redis = client
		c.closers = append(c.closers, client.Close)
	} else {
		c.Log.Warn("REDIS_ADDR not set: running without a cache")
	}
	return nil
}

func (c *Container) wire() {
	auth := c.Config.Auth
	c.Tokens = security.NewJWTService(auth.JWTSecret, auth.JWTIssuer, auth.TokenTTL, identity.DefaultRolePolicy())
	ow := c.Config.OpenWiFi
	client := openwifi.NewClient(openwifi.Config{
		SecURL:          ow.SecURL,
		GatewayURL:      ow.GatewayURL,
		FirmwareURL:     ow.FirmwareURL,
		ServiceUser:     ow.ServiceUser,
		ServicePassword: ow.ServicePassword,
		Timeout:         ow.RequestTimeout,
	})
	c.Gateway, c.Firmwares = client, client
	c.Tx = postgres.NewTransactor(c.db)
	c.DependencyChecker = postgres.NewDependencyChecker(c.db)
	c.MetricsReader = postgres.NewMetricsReader(c.db)
	c.UserProvisioner = postgres.NewUserProvisioner(c.db)
	c.Mailer = notification.NewNoopMailer(c.Log)
	c.Repos = Repositories{
		Users:     postgres.NewUserRepository(c.db),
		Providers: postgres.NewProviderRepository(c.db),
		Tenants:   postgres.NewTenantRepository(c.db),
	}
	c.Services = Services{
		User: user.NewService(c.Repos.Users),
		Provider: provider.NewService(
			c.Tx,
			c.Repos.Providers,
			c.MetricsReader,
			c.DependencyChecker,
			c.UserProvisioner,
			c.UserProvisioner,
			c.Mailer,
		),
		Tenant: tenant.NewService(
			c.Tx,
			c.Repos.Providers,
			c.Repos.Tenants,
			c.MetricsReader,
			c.DependencyChecker,
			c.UserProvisioner,
			c.UserProvisioner,
			c.Mailer,
		),
	}
}

// PingDatabase checks the database (used by /readyz).
func (c *Container) PingDatabase(ctx context.Context) error {
	return c.db.Ping(ctx)
}

// PingCache checks Redis (used by /readyz). Without Redis it always succeeds.
func (c *Container) PingCache(ctx context.Context) error {
	if c.redis == nil {
		return nil
	}
	return c.redis.Ping(ctx).Err()
}

// Close releases every resource in reverse order of acquisition.
func (c *Container) Close() error {
	var errs []error
	for i := len(c.closers) - 1; i >= 0; i-- {
		errs = append(errs, c.closers[i]())
	}
	c.closers = nil
	return errors.Join(errs...)
}

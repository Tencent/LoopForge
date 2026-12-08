package repo

import (
	"fmt"
	"net/url"
	"strings"

	gomysql "github.com/go-sql-driver/mysql"
)

// DatabaseIdentity names the database a DSN points at, without credentials,
// so installations sharing a workspace path and Docker daemon but using
// different databases keep separate sandbox image caches. It resolves an
// empty DSN the way Open does. MySQL keeps upstream's "net\x00addr\x00db"
// form; PostgreSQL URLs use "postgres\x00host:port\x00db".
func DatabaseIdentity(dsn string) (string, error) {
	dsn = resolveDSN(dsn)
	if isPostgresDSN(dsn) {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", fmt.Errorf("postgres dsn: %w", err)
		}
		host := u.Host
		if host == "" {
			host = u.Query().Get("host")
		}
		return "postgres\x00" + host + "\x00" + strings.TrimPrefix(u.Path, "/"), nil
	}
	cfg, err := gomysql.ParseDSN(dsn)
	if err != nil {
		return "", fmt.Errorf("mysql dsn: %w", err)
	}
	return cfg.Net + "\x00" + cfg.Addr + "\x00" + cfg.DBName, nil
}

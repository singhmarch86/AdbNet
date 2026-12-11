// Package store holds helpers shared by the PostgreSQL-backed stores.
package store

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// NoRows is pgx's sentinel for an empty result; re-exported so service stores
// don't each import pgx just for this.
var NoRows = pgx.ErrNoRows

// IsUniqueViolation reports whether err is a Postgres unique-constraint error
// (SQLSTATE 23505).
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/renthub/backend/pkg/store"
)

// ErrNotFound is returned when a user does not exist.
var ErrNotFound = errors.New("user not found")

// ErrEmailTaken is returned when registering a duplicate email.
var ErrEmailTaken = errors.New("email already registered")

// User is a marketplace account. Anyone can act as both host and renter, so
// there is no role column — role is contextual (you host the listings you own,
// you rent the bookings you make).
type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Phone        string    `json:"phone,omitempty"`
	// AccountType is "individual" or "agency". Both can post listings; an
	// agency simply carries a business profile. There is no separate renter
	// role — any account can also book.
	AccountType  string    `json:"accountType"`
	BusinessName string    `json:"businessName,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Store is the persistence contract for users. The Postgres implementation is
// used in production (unique-email integrity + credential consistency); the
// in-memory implementation keeps the demo runnable with zero setup.
type Store interface {
	Create(ctx context.Context, u *User) error
	ByEmail(ctx context.Context, email string) (*User, error)
	ByID(ctx context.Context, id string) (*User, error)
}

// ---------- In-memory implementation (default) ----------

type memStore struct {
	mu    sync.RWMutex
	byID  map[string]*User
	email map[string]string // email -> id
}

// NewMemStore returns an in-memory user store.
func NewMemStore() *memStore {
	return &memStore{byID: map[string]*User{}, email: map[string]string{}}
}

func (m *memStore) Create(_ context.Context, u *User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.email[u.Email]; ok {
		return ErrEmailTaken
	}
	cp := *u
	m.byID[u.ID] = &cp
	m.email[u.Email] = u.ID
	return nil
}

func (m *memStore) ByEmail(_ context.Context, email string) (*User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.email[email]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *m.byID[id]
	return &cp, nil
}

func (m *memStore) ByID(_ context.Context, id string) (*User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.byID[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *u
	return &cp, nil
}

// ---------- PostgreSQL implementation ----------

type pgStore struct {
	pool *pgxpool.Pool
}

// NewPGStore connects to Postgres and ensures the schema exists.
func NewPGStore(ctx context.Context, url string) (*pgStore, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, err
	}
	s := &pgStore{pool: pool}
	return s, s.migrate(ctx)
}

func (s *pgStore) migrate(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS users (
			id            TEXT PRIMARY KEY,
			name          TEXT NOT NULL,
			email         TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			phone         TEXT NOT NULL DEFAULT '',
			account_type  TEXT NOT NULL DEFAULT 'individual',
			business_name TEXT NOT NULL DEFAULT '',
			created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
		);`)
	return err
}

func (s *pgStore) Create(ctx context.Context, u *User) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO users (id, name, email, password_hash, phone, account_type, business_name, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		u.ID, u.Name, u.Email, u.PasswordHash, u.Phone, u.AccountType, u.BusinessName, u.CreatedAt)
	if err != nil {
		// 23505 = unique_violation
		if store.IsUniqueViolation(err) {
			return ErrEmailTaken
		}
		return err
	}
	return nil
}

func (s *pgStore) ByEmail(ctx context.Context, email string) (*User, error) {
	return s.scanOne(ctx, `WHERE email=$1`, email)
}

func (s *pgStore) ByID(ctx context.Context, id string) (*User, error) {
	return s.scanOne(ctx, `WHERE id=$1`, id)
}

func (s *pgStore) scanOne(ctx context.Context, where string, arg any) (*User, error) {
	u := &User{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, email, password_hash, phone, account_type, business_name, created_at FROM users `+where, arg).
		Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Phone, &u.AccountType, &u.BusinessName, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, store.NoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return u, nil
}

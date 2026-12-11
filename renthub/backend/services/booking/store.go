package main

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/renthub/backend/pkg/store"
)

// ErrNotFound is returned when a booking does not exist.
var ErrNotFound = errors.New("booking not found")

// ErrUnavailable means the listing is already booked for the requested dates.
// This is the invariant the PostgreSQL transaction protects: two renters must
// never confirm overlapping bookings for the same listing.
var ErrUnavailable = errors.New("listing is not available for the selected dates")

// Booking status values.
const (
	StatusConfirmed = "confirmed"
	StatusCancelled = "cancelled"
	StatusCompleted = "completed"
)

// Booking is a reservation of a listing for a date range. Bookings live in
// PostgreSQL because creating one must be transactional — the availability
// check and the insert happen under a per-listing lock so overlapping
// reservations can never both succeed, and earnings stay consistent.
type Booking struct {
	ID           string    `json:"id"`
	ListingID    string    `json:"listingId"`
	ListingTitle string    `json:"listingTitle"`
	HostID       string    `json:"hostId"`
	RenterID     string    `json:"renterId"`
	RenterName   string    `json:"renterName"`

	StartDate time.Time `json:"startDate"`
	EndDate   time.Time `json:"endDate"`
	Days      int       `json:"days"`

	UnitPrice   float64 `json:"unitPrice"`   // price per day snapshot
	TotalPrice  float64 `json:"totalPrice"`  // unitPrice * days
	ServiceFee  float64 `json:"serviceFee"`  // platform fee
	HostPayout  float64 `json:"hostPayout"`  // total - fee
	Currency    string  `json:"currency"`

	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// Earnings summarises confirmed/completed payouts for a host.
type Earnings struct {
	Currency       string  `json:"currency"`
	TotalBookings  int     `json:"totalBookings"`
	GrossRevenue   float64 `json:"grossRevenue"`
	ServiceFees    float64 `json:"serviceFees"`
	NetPayout      float64 `json:"netPayout"`
}

// Store is the persistence contract for bookings.
type Store interface {
	// Create reserves the dates atomically, rejecting overlaps with ErrUnavailable.
	Create(ctx context.Context, b *Booking) error
	ByRenter(ctx context.Context, renterID string) ([]*Booking, error)
	ByHost(ctx context.Context, hostID string) ([]*Booking, error)
	ByListing(ctx context.Context, listingID string) ([]*Booking, error)
	Cancel(ctx context.Context, id, renterID string) error
	EarningsByHost(ctx context.Context, hostID string) (*Earnings, error)
}

func overlaps(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && bStart.Before(aEnd)
}

// ---------- In-memory implementation (default) ----------

type memStore struct {
	mu   sync.Mutex
	data map[string]*Booking
}

// NewMemStore returns an in-memory booking store. The single mutex stands in
// for the per-listing lock the Postgres store uses, keeping the no-double-book
// invariant in the demo.
func NewMemStore() *memStore { return &memStore{data: map[string]*Booking{}} }

func (m *memStore) Create(_ context.Context, b *Booking) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.data {
		if e.ListingID == b.ListingID && e.Status == StatusConfirmed &&
			overlaps(b.StartDate, b.EndDate, e.StartDate, e.EndDate) {
			return ErrUnavailable
		}
	}
	cp := *b
	m.data[b.ID] = &cp
	return nil
}

func (m *memStore) filter(pred func(*Booking) bool) []*Booking {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Booking
	for _, b := range m.data {
		if pred(b) {
			cp := *b
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (m *memStore) ByRenter(_ context.Context, id string) ([]*Booking, error) {
	return m.filter(func(b *Booking) bool { return b.RenterID == id }), nil
}

func (m *memStore) ByHost(_ context.Context, id string) ([]*Booking, error) {
	return m.filter(func(b *Booking) bool { return b.HostID == id }), nil
}

func (m *memStore) ByListing(_ context.Context, id string) ([]*Booking, error) {
	return m.filter(func(b *Booking) bool { return b.ListingID == id && b.Status == StatusConfirmed }), nil
}

func (m *memStore) Cancel(_ context.Context, id, renterID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.data[id]
	if !ok || b.RenterID != renterID {
		return ErrNotFound
	}
	b.Status = StatusCancelled
	return nil
}

func (m *memStore) EarningsByHost(_ context.Context, hostID string) (*Earnings, error) {
	e := &Earnings{Currency: "INR"}
	bs := m.filter(func(b *Booking) bool {
		return b.HostID == hostID && (b.Status == StatusConfirmed || b.Status == StatusCompleted)
	})
	for _, b := range bs {
		e.TotalBookings++
		e.GrossRevenue += b.TotalPrice
		e.ServiceFees += b.ServiceFee
		e.NetPayout += b.HostPayout
		e.Currency = b.Currency
	}
	return e, nil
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
		CREATE TABLE IF NOT EXISTS bookings (
			id            TEXT PRIMARY KEY,
			listing_id    TEXT NOT NULL,
			listing_title TEXT NOT NULL DEFAULT '',
			host_id       TEXT NOT NULL,
			renter_id     TEXT NOT NULL,
			renter_name   TEXT NOT NULL DEFAULT '',
			start_date    DATE NOT NULL,
			end_date      DATE NOT NULL,
			days          INT NOT NULL,
			unit_price    NUMERIC NOT NULL,
			total_price   NUMERIC NOT NULL,
			service_fee   NUMERIC NOT NULL,
			host_payout   NUMERIC NOT NULL,
			currency      TEXT NOT NULL DEFAULT 'INR',
			status        TEXT NOT NULL,
			created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX IF NOT EXISTS idx_bookings_renter  ON bookings(renter_id);
		CREATE INDEX IF NOT EXISTS idx_bookings_host    ON bookings(host_id);
		CREATE INDEX IF NOT EXISTS idx_bookings_listing ON bookings(listing_id);`)
	return err
}

// Create runs the availability check and insert inside a single transaction.
// A transaction-level advisory lock keyed on the listing id serialises
// concurrent bookings of the same listing, so the overlap check cannot race.
func (s *pgStore) Create(ctx context.Context, b *Booking) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, b.ListingID); err != nil {
			return err
		}
		var n int
		err := tx.QueryRow(ctx, `
			SELECT count(*) FROM bookings
			WHERE listing_id = $1 AND status = $2
			  AND start_date < $4 AND $3 < end_date`,
			b.ListingID, StatusConfirmed, b.StartDate, b.EndDate).Scan(&n)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrUnavailable
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO bookings (id, listing_id, listing_title, host_id, renter_id, renter_name,
				start_date, end_date, days, unit_price, total_price, service_fee, host_payout, currency, status, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
			b.ID, b.ListingID, b.ListingTitle, b.HostID, b.RenterID, b.RenterName,
			b.StartDate, b.EndDate, b.Days, b.UnitPrice, b.TotalPrice, b.ServiceFee, b.HostPayout,
			b.Currency, b.Status, b.CreatedAt)
		return err
	})
}

func (s *pgStore) query(ctx context.Context, where string, args ...any) ([]*Booking, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, listing_id, listing_title, host_id, renter_id, renter_name,
			start_date, end_date, days, unit_price, total_price, service_fee, host_payout, currency, status, created_at
		FROM bookings `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Booking
	for rows.Next() {
		b := &Booking{}
		if err := rows.Scan(&b.ID, &b.ListingID, &b.ListingTitle, &b.HostID, &b.RenterID, &b.RenterName,
			&b.StartDate, &b.EndDate, &b.Days, &b.UnitPrice, &b.TotalPrice, &b.ServiceFee, &b.HostPayout,
			&b.Currency, &b.Status, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *pgStore) ByRenter(ctx context.Context, id string) ([]*Booking, error) {
	return s.query(ctx, `WHERE renter_id=$1 ORDER BY created_at DESC`, id)
}

func (s *pgStore) ByHost(ctx context.Context, id string) ([]*Booking, error) {
	return s.query(ctx, `WHERE host_id=$1 ORDER BY created_at DESC`, id)
}

func (s *pgStore) ByListing(ctx context.Context, id string) ([]*Booking, error) {
	return s.query(ctx, `WHERE listing_id=$1 AND status=$2 ORDER BY start_date`, id, StatusConfirmed)
}

func (s *pgStore) Cancel(ctx context.Context, id, renterID string) error {
	ct, err := s.pool.Exec(ctx,
		`UPDATE bookings SET status=$1 WHERE id=$2 AND renter_id=$3 AND status=$4`,
		StatusCancelled, id, renterID, StatusConfirmed)
	if err != nil {
		if errors.Is(err, store.NoRows) {
			return ErrNotFound
		}
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *pgStore) EarningsByHost(ctx context.Context, hostID string) (*Earnings, error) {
	e := &Earnings{Currency: "INR"}
	err := s.pool.QueryRow(ctx, `
		SELECT count(*), COALESCE(sum(total_price),0), COALESCE(sum(service_fee),0), COALESCE(sum(host_payout),0),
		       COALESCE(max(currency),'INR')
		FROM bookings WHERE host_id=$1 AND status IN ($2,$3)`,
		hostID, StatusConfirmed, StatusCompleted).
		Scan(&e.TotalBookings, &e.GrossRevenue, &e.ServiceFees, &e.NetPayout, &e.Currency)
	return e, err
}

// Command booking is the reservations microservice. Creating a booking is
// transactional (PostgreSQL) so overlapping reservations of the same listing
// can never both succeed and host earnings stay consistent. An in-memory store
// keeps the demo runnable with zero setup.
package main

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"time"

	"github.com/renthub/backend/pkg/authn"
	"github.com/renthub/backend/pkg/config"
	"github.com/renthub/backend/pkg/httpx"
	"github.com/renthub/backend/pkg/id"
)

// serviceFeeRate is the platform's commission on each booking.
const serviceFeeRate = 0.10

type server struct {
	store      Store
	listingURL string
	http       *http.Client
}

func main() {
	cfg := config.Load(":8003")
	ctx := context.Background()

	var st Store
	if cfg.DatabaseURL != "" {
		pg, err := NewPGStore(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Fatalf("booking: postgres connect: %v", err)
		}
		st = pg
		log.Printf("booking: using PostgreSQL store")
	} else {
		st = NewMemStore()
		log.Printf("booking: using in-memory store (set DATABASE_URL for PostgreSQL)")
	}

	s := &server{
		store:      st,
		listingURL: cfg.ListingURL,
		http:       &http.Client{Timeout: 5 * time.Second},
	}

	auth := authn.Middleware(cfg.JWTSecret)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })

	// Availability is public so the listing page can show booked dates.
	mux.HandleFunc("GET /listings/{id}/availability", s.availability)

	mux.Handle("POST /bookings", auth(http.HandlerFunc(s.create)))
	mux.Handle("GET /bookings/mine", auth(http.HandlerFunc(s.mine)))
	mux.Handle("GET /bookings/host", auth(http.HandlerFunc(s.hostBookings)))
	mux.Handle("GET /bookings/earnings", auth(http.HandlerFunc(s.earnings)))
	mux.Handle("POST /bookings/{id}/cancel", auth(http.HandlerFunc(s.cancel)))

	h := httpx.Chain(mux, httpx.Recover, httpx.Logger, httpx.CORS)
	log.Printf("booking listening on %s", cfg.Addr)
	log.Fatal(http.ListenAndServe(cfg.Addr, h))
}

// listingInfo is the subset of a listing the booking service needs.
type listingInfo struct {
	ID          string  `json:"id"`
	HostID      string  `json:"hostId"`
	Title       string  `json:"title"`
	PricePerDay float64 `json:"pricePerDay"`
	Currency    string  `json:"currency"`
}

func (s *server) fetchListing(ctx context.Context, listingID string) (*listingInfo, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.listingURL+"/listings/"+listingID, nil)
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ErrNotFound
	}
	var li listingInfo
	if err := json.NewDecoder(resp.Body).Decode(&li); err != nil {
		return nil, err
	}
	return &li, nil
}

type bookingInput struct {
	ListingID string `json:"listingId"`
	StartDate string `json:"startDate"` // YYYY-MM-DD
	EndDate   string `json:"endDate"`   // YYYY-MM-DD (exclusive checkout day)
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	claims, _ := authn.From(r.Context())
	var in bookingInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	start, err1 := time.Parse("2006-01-02", in.StartDate)
	end, err2 := time.Parse("2006-01-02", in.EndDate)
	if err1 != nil || err2 != nil {
		httpx.Fail(w, http.StatusBadRequest, "startDate and endDate must be YYYY-MM-DD")
		return
	}
	days := int(math.Round(end.Sub(start).Hours() / 24))
	if days < 1 {
		httpx.Fail(w, http.StatusBadRequest, "endDate must be at least one day after startDate")
		return
	}

	li, err := s.fetchListing(r.Context(), in.ListingID)
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, "listing not found")
		return
	}
	if li.HostID == claims.UserID {
		httpx.Fail(w, http.StatusBadRequest, "you cannot book your own listing")
		return
	}

	total := li.PricePerDay * float64(days)
	fee := math.Round(total*serviceFeeRate*100) / 100
	b := &Booking{
		ID:           id.New("bkg"),
		ListingID:    li.ID,
		ListingTitle: li.Title,
		HostID:       li.HostID,
		RenterID:     claims.UserID,
		RenterName:   claims.Name,
		StartDate:    start,
		EndDate:      end,
		Days:         days,
		UnitPrice:    li.PricePerDay,
		TotalPrice:   total,
		ServiceFee:   fee,
		HostPayout:   total - fee,
		Currency:     li.Currency,
		Status:       StatusConfirmed,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.store.Create(r.Context(), b); err != nil {
		if err == ErrUnavailable {
			httpx.Fail(w, http.StatusConflict, "those dates are already booked")
			return
		}
		httpx.Fail(w, http.StatusInternalServerError, "could not create booking")
		return
	}
	httpx.JSON(w, http.StatusCreated, b)
}

func (s *server) mine(w http.ResponseWriter, r *http.Request) {
	claims, _ := authn.From(r.Context())
	bs, err := s.store.ByRenter(r.Context(), claims.UserID)
	if err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not load bookings")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"bookings": nonNil(bs)})
}

func (s *server) hostBookings(w http.ResponseWriter, r *http.Request) {
	claims, _ := authn.From(r.Context())
	bs, err := s.store.ByHost(r.Context(), claims.UserID)
	if err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not load bookings")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"bookings": nonNil(bs)})
}

func (s *server) earnings(w http.ResponseWriter, r *http.Request) {
	claims, _ := authn.From(r.Context())
	e, err := s.store.EarningsByHost(r.Context(), claims.UserID)
	if err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not compute earnings")
		return
	}
	httpx.JSON(w, http.StatusOK, e)
}

func (s *server) cancel(w http.ResponseWriter, r *http.Request) {
	claims, _ := authn.From(r.Context())
	if err := s.store.Cancel(r.Context(), r.PathValue("id"), claims.UserID); err != nil {
		httpx.Fail(w, http.StatusNotFound, "booking not found or not yours")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

// availability returns the confirmed date ranges for a listing so the UI can
// disable them in the date picker.
func (s *server) availability(w http.ResponseWriter, r *http.Request) {
	bs, err := s.store.ByListing(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not load availability")
		return
	}
	ranges := make([]map[string]string, 0, len(bs))
	for _, b := range bs {
		ranges = append(ranges, map[string]string{
			"startDate": b.StartDate.Format("2006-01-02"),
			"endDate":   b.EndDate.Format("2006-01-02"),
		})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"booked": ranges})
}

func nonNil(bs []*Booking) []*Booking {
	if bs == nil {
		return []*Booking{}
	}
	return bs
}

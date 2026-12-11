// Command listing is the catalog microservice. It owns rentable listings
// (cars, scooters, equipment, services — anything) and is backed by MongoDB
// (flexible per-category documents, read-heavy, no transactions) with an
// in-memory fallback for the zero-setup demo.
package main

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/renthub/backend/pkg/authn"
	"github.com/renthub/backend/pkg/config"
	"github.com/renthub/backend/pkg/httpx"
	"github.com/renthub/backend/pkg/id"
)

type server struct {
	store  Store
	secret string
}

func main() {
	cfg := config.Load(":8002")
	ctx := context.Background()

	var st Store
	if uri := config.Get("MONGO_URL", ""); uri != "" {
		ms, err := NewMongoStore(ctx, uri)
		if err != nil {
			log.Fatalf("listing: mongo connect: %v", err)
		}
		st = ms
		log.Printf("listing: using MongoDB store")
	} else {
		st = NewMemStore()
		log.Printf("listing: using in-memory store (set MONGO_URL for MongoDB)")
	}

	s := &server{store: st, secret: cfg.JWTSecret}
	if cfg.Env == "dev" {
		s.seed(ctx)
	}

	auth := authn.Middleware(cfg.JWTSecret)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })

	// Public catalog.
	mux.HandleFunc("GET /listings", s.search)
	mux.HandleFunc("GET /listings/{id}", s.get)
	mux.HandleFunc("GET /categories", s.categories)

	// Host-owned mutations (require auth).
	mux.Handle("POST /listings", auth(http.HandlerFunc(s.create)))
	mux.Handle("PUT /listings/{id}", auth(http.HandlerFunc(s.update)))
	mux.Handle("DELETE /listings/{id}", auth(http.HandlerFunc(s.delete)))

	h := httpx.Chain(mux, httpx.Recover, httpx.Logger, httpx.CORS)
	log.Printf("listing listening on %s", cfg.Addr)
	log.Fatal(http.ListenAndServe(cfg.Addr, h))
}

// categories returns the supported top-level categories for filter chips.
func (s *server) categories(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, 200, []map[string]string{
		{"id": "car", "label": "Cars", "icon": "🚗"},
		{"id": "scooter", "label": "Scooters", "icon": "🛵"},
		{"id": "bike", "label": "Bikes", "icon": "🏍️"},
		{"id": "bicycle", "label": "Bicycles", "icon": "🚲"},
		{"id": "property", "label": "Properties", "icon": "🏠"},
		{"id": "equipment", "label": "Equipment", "icon": "🛠️"},
		{"id": "service", "label": "Services", "icon": "🧰"},
		{"id": "other", "label": "Other", "icon": "📦"},
	})
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	maxPrice, _ := strconv.ParseFloat(q.Get("maxPrice"), 64)
	f := Filter{
		Category: q.Get("category"),
		City:     q.Get("city"),
		Query:    q.Get("q"),
		MaxPrice: maxPrice,
		HostID:   q.Get("hostId"),
	}
	items, err := s.store.Search(r.Context(), f)
	if err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not search listings")
		return
	}
	if items == nil {
		items = []*Listing{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"listings": items, "count": len(items)})
}

func (s *server) get(w http.ResponseWriter, r *http.Request) {
	l, err := s.store.ByID(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, "listing not found")
		return
	}
	httpx.JSON(w, http.StatusOK, l)
}

type listingInput struct {
	Title        string         `json:"title"`
	Category     string         `json:"category"`
	Description  string         `json:"description"`
	PricePerDay  float64        `json:"pricePerDay"`
	PricePerHour float64        `json:"pricePerHour"`
	Currency     string         `json:"currency"`
	City         string         `json:"city"`
	Images       []string       `json:"images"`
	Attributes   map[string]any `json:"attributes"`
	Active       *bool          `json:"active"`
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	claims, _ := authn.From(r.Context())
	var in listingInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Title) == "" || in.PricePerDay <= 0 || strings.TrimSpace(in.City) == "" {
		httpx.Fail(w, http.StatusBadRequest, "title, city and a positive pricePerDay are required")
		return
	}
	now := time.Now().UTC()
	l := &Listing{
		ID:           id.New("lst"),
		HostID:       claims.UserID,
		HostName:     claims.Name,
		Title:        strings.TrimSpace(in.Title),
		Category:     defaultStr(in.Category, "other"),
		Description:  in.Description,
		PricePerDay:  in.PricePerDay,
		PricePerHour: in.PricePerHour,
		Currency:     defaultStr(in.Currency, "INR"),
		City:         strings.TrimSpace(in.City),
		Images:       in.Images,
		Attributes:   in.Attributes,
		Active:       true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if in.Active != nil {
		l.Active = *in.Active
	}
	if err := s.store.Create(r.Context(), l); err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not create listing")
		return
	}
	httpx.JSON(w, http.StatusCreated, l)
}

func (s *server) update(w http.ResponseWriter, r *http.Request) {
	claims, _ := authn.From(r.Context())
	existing, err := s.store.ByID(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, "listing not found")
		return
	}
	if existing.HostID != claims.UserID {
		httpx.Fail(w, http.StatusForbidden, "you can only edit your own listings")
		return
	}
	var in listingInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Title != "" {
		existing.Title = strings.TrimSpace(in.Title)
	}
	if in.Category != "" {
		existing.Category = in.Category
	}
	existing.Description = in.Description
	if in.PricePerDay > 0 {
		existing.PricePerDay = in.PricePerDay
	}
	existing.PricePerHour = in.PricePerHour
	if in.City != "" {
		existing.City = strings.TrimSpace(in.City)
	}
	if in.Images != nil {
		existing.Images = in.Images
	}
	if in.Attributes != nil {
		existing.Attributes = in.Attributes
	}
	if in.Active != nil {
		existing.Active = *in.Active
	}
	existing.UpdatedAt = time.Now().UTC()
	if err := s.store.Update(r.Context(), existing); err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not update listing")
		return
	}
	httpx.JSON(w, http.StatusOK, existing)
}

func (s *server) delete(w http.ResponseWriter, r *http.Request) {
	claims, _ := authn.From(r.Context())
	if err := s.store.Delete(r.Context(), r.PathValue("id"), claims.UserID); err != nil {
		httpx.Fail(w, http.StatusNotFound, "listing not found or not yours")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func defaultStr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// seed populates a few Zoomcar-style listings owned by the demo host so the
// catalog is not empty on first run.
func (s *server) seed(ctx context.Context) {
	if items, _ := s.store.Search(ctx, Filter{}); len(items) > 0 {
		return
	}
	now := time.Now().UTC()
	demo := []*Listing{
		{
			Title: "Hyundai i20 (2022)", Category: "car", City: "Bengaluru",
			Description: "Peppy hatchback, perfect for city drives and weekend getaways.",
			PricePerDay: 1899, PricePerHour: 149, Currency: "INR", Rating: 4.7,
			Images:     []string{"https://images.unsplash.com/photo-1549317661-bd32c8ce0db2?w=900"},
			Attributes: map[string]any{"fuel": "petrol", "transmission": "manual", "seats": 5},
		},
		{
			Title: "Mahindra Thar (Convertible)", Category: "car", City: "Bengaluru",
			Description: "4x4 SUV for the adventurer. Soft-top convertible.",
			PricePerDay: 4499, PricePerHour: 349, Currency: "INR", Rating: 4.9,
			Images:     []string{"https://images.unsplash.com/photo-1533473359331-0135ef1b58bf?w=900"},
			Attributes: map[string]any{"fuel": "diesel", "transmission": "automatic", "seats": 4},
		},
		{
			Title: "Ather 450X Electric Scooter", Category: "scooter", City: "Bengaluru",
			Description: "Zippy electric scooter, 100km range. Great for the daily commute.",
			PricePerDay: 599, PricePerHour: 79, Currency: "INR", Rating: 4.6,
			Images:     []string{"https://images.unsplash.com/photo-1558981403-c5f9899a28bc?w=900"},
			Attributes: map[string]any{"fuel": "electric", "range": "100km"},
		},
		{
			Title: "Royal Enfield Classic 350", Category: "bike", City: "Goa",
			Description: "Cruise the Goa coastline in style on this iconic motorcycle.",
			PricePerDay: 999, PricePerHour: 129, Currency: "INR", Rating: 4.8,
			Images:     []string{"https://images.unsplash.com/photo-1558981806-ec527fa84c39?w=900"},
			Attributes: map[string]any{"fuel": "petrol", "engine": "349cc"},
		},
		{
			Title: "Sea-View 2BHK Apartment", Category: "property", City: "Goa",
			Description: "Fully-furnished 2BHK with a balcony overlooking the beach. Weekly and monthly rentals welcome.",
			PricePerDay: 3499, Currency: "INR", Rating: 4.8,
			Images:     []string{"https://images.unsplash.com/photo-1502672260266-1c1ef2d93688?w=900"},
			Attributes: map[string]any{"bedrooms": 2, "bathrooms": 2, "furnished": true, "maxGuests": 4},
		},
		{
			Title: "DJI Mavic 3 Drone + Operator", Category: "service", City: "Mumbai",
			Description: "Professional aerial photography service with a certified pilot.",
			PricePerDay: 7999, Currency: "INR", Rating: 5.0,
			Images:     []string{"https://images.unsplash.com/photo-1473968512647-3e447244af8f?w=900"},
			Attributes: map[string]any{"flightTime": "45min", "operatorIncluded": true},
		},
	}
	for _, l := range demo {
		l.ID = id.New("lst")
		l.HostID = "usr_demo"
		l.HostName = "Demo Host"
		l.Active = true
		l.CreatedAt = now
		l.UpdatedAt = now
		if err := s.store.Create(ctx, l); err != nil {
			log.Printf("listing: seed error: %v", err)
		}
	}
	log.Printf("listing: seeded %d demo listings", len(demo))
}

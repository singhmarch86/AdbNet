package main

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ErrNotFound is returned when a listing does not exist.
var ErrNotFound = errors.New("listing not found")

// Listing is a rentable item or service. It lives in MongoDB because the
// catalog is read-heavy and every category carries different attributes
// (a car has transmission/fuel; a drone has flight-time) — a flexible
// document schema fits far better than rigid SQL columns, and no listing
// write needs a multi-document transaction.
type Listing struct {
	ID       string `json:"id" bson:"_id"`
	HostID   string `json:"hostId" bson:"hostId"`
	HostName string `json:"hostName" bson:"hostName"`

	Title       string `json:"title" bson:"title"`
	Category    string `json:"category" bson:"category"`    // car, scooter, bike, equipment, service, ...
	Description string `json:"description" bson:"description"`

	// PricePerDay / PricePerHour in minor currency-neutral units (e.g. rupees).
	PricePerDay  float64 `json:"pricePerDay" bson:"pricePerDay"`
	PricePerHour float64 `json:"pricePerHour,omitempty" bson:"pricePerHour,omitempty"`
	Currency     string  `json:"currency" bson:"currency"`

	City     string   `json:"city" bson:"city"`
	Images   []string `json:"images" bson:"images"`
	// Attributes holds category-specific fields, e.g. {"fuel":"petrol",
	// "transmission":"manual","seats":5}. This is why MongoDB earns its place.
	Attributes map[string]any `json:"attributes" bson:"attributes"`

	Active    bool      `json:"active" bson:"active"`
	Rating    float64   `json:"rating" bson:"rating"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

// Filter narrows a catalog query. Zero values mean "no constraint".
type Filter struct {
	Category string
	City     string
	Query    string // free text over title/description
	MaxPrice float64
	HostID   string
}

// Store is the persistence contract for listings.
type Store interface {
	Create(ctx context.Context, l *Listing) error
	Update(ctx context.Context, l *Listing) error
	Delete(ctx context.Context, id, hostID string) error
	ByID(ctx context.Context, id string) (*Listing, error)
	Search(ctx context.Context, f Filter) ([]*Listing, error)
}

// ---------- In-memory implementation (default) ----------

type memStore struct {
	mu   sync.RWMutex
	data map[string]*Listing
}

// NewMemStore returns an in-memory listing store.
func NewMemStore() *memStore { return &memStore{data: map[string]*Listing{}} }

func (m *memStore) Create(_ context.Context, l *Listing) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *l
	m.data[l.ID] = &cp
	return nil
}

func (m *memStore) Update(_ context.Context, l *Listing) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.data[l.ID]
	if !ok || existing.HostID != l.HostID {
		return ErrNotFound
	}
	cp := *l
	m.data[l.ID] = &cp
	return nil
}

func (m *memStore) Delete(_ context.Context, id, hostID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.data[id]
	if !ok || l.HostID != hostID {
		return ErrNotFound
	}
	delete(m.data, id)
	return nil
}

func (m *memStore) ByID(_ context.Context, id string) (*Listing, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, ok := m.data[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *l
	return &cp, nil
}

func (m *memStore) Search(_ context.Context, f Filter) ([]*Listing, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []*Listing
	for _, l := range m.data {
		if !matches(l, f) {
			continue
		}
		cp := *l
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func matches(l *Listing, f Filter) bool {
	if f.HostID == "" && !l.Active {
		return false
	}
	if f.HostID != "" && l.HostID != f.HostID {
		return false
	}
	if f.Category != "" && !strings.EqualFold(l.Category, f.Category) {
		return false
	}
	if f.City != "" && !strings.EqualFold(l.City, f.City) {
		return false
	}
	if f.MaxPrice > 0 && l.PricePerDay > f.MaxPrice {
		return false
	}
	if f.Query != "" {
		q := strings.ToLower(f.Query)
		if !strings.Contains(strings.ToLower(l.Title), q) &&
			!strings.Contains(strings.ToLower(l.Description), q) {
			return false
		}
	}
	return true
}

// ---------- MongoDB implementation ----------

type mongoStore struct {
	col *mongo.Collection
}

// NewMongoStore connects to MongoDB and returns a listing store.
func NewMongoStore(ctx context.Context, uri string) (*mongoStore, error) {
	cli, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}
	if err := cli.Ping(ctx, nil); err != nil {
		return nil, err
	}
	col := cli.Database("renthub").Collection("listings")
	// Helpful indexes for the common catalog queries.
	_, _ = col.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "category", Value: 1}}},
		{Keys: bson.D{{Key: "city", Value: 1}}},
		{Keys: bson.D{{Key: "hostId", Value: 1}}},
	})
	return &mongoStore{col: col}, nil
}

func (s *mongoStore) Create(ctx context.Context, l *Listing) error {
	_, err := s.col.InsertOne(ctx, l)
	return err
}

func (s *mongoStore) Update(ctx context.Context, l *Listing) error {
	res, err := s.col.ReplaceOne(ctx, bson.M{"_id": l.ID, "hostId": l.HostID}, l)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *mongoStore) Delete(ctx context.Context, id, hostID string) error {
	res, err := s.col.DeleteOne(ctx, bson.M{"_id": id, "hostId": hostID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *mongoStore) ByID(ctx context.Context, id string) (*Listing, error) {
	var l Listing
	err := s.col.FindOne(ctx, bson.M{"_id": id}).Decode(&l)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &l, nil
}

func (s *mongoStore) Search(ctx context.Context, f Filter) ([]*Listing, error) {
	q := bson.M{}
	if f.HostID != "" {
		q["hostId"] = f.HostID
	} else {
		q["active"] = true
	}
	if f.Category != "" {
		q["category"] = bson.M{"$regex": "^" + f.Category + "$", "$options": "i"}
	}
	if f.City != "" {
		q["city"] = bson.M{"$regex": "^" + f.City + "$", "$options": "i"}
	}
	if f.MaxPrice > 0 {
		q["pricePerDay"] = bson.M{"$lte": f.MaxPrice}
	}
	if f.Query != "" {
		q["$or"] = bson.A{
			bson.M{"title": bson.M{"$regex": f.Query, "$options": "i"}},
			bson.M{"description": bson.M{"$regex": f.Query, "$options": "i"}},
		}
	}
	cur, err := s.col.Find(ctx, q, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []*Listing
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

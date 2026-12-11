// Command auth is the authentication microservice. It owns user accounts and
// issues JWT access tokens. It is backed by PostgreSQL in production (unique
// email + credential consistency) and by an in-memory store for the zero-setup
// demo.
package main

import (
	"context"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/renthub/backend/pkg/authn"
	"github.com/renthub/backend/pkg/config"
	"github.com/renthub/backend/pkg/httpx"
	"github.com/renthub/backend/pkg/id"
	"golang.org/x/crypto/bcrypt"
)

const tokenTTL = 24 * time.Hour

type server struct {
	store  Store
	secret string
}

func main() {
	cfg := config.Load(":8001")
	ctx := context.Background()

	var st Store
	if cfg.DatabaseURL != "" {
		pg, err := NewPGStore(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Fatalf("auth: postgres connect: %v", err)
		}
		st = pg
		log.Printf("auth: using PostgreSQL store")
	} else {
		st = NewMemStore()
		log.Printf("auth: using in-memory store (set DATABASE_URL for PostgreSQL)")
	}

	s := &server{store: st, secret: cfg.JWTSecret}
	if cfg.Env == "dev" {
		s.seed(ctx)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("POST /auth/register", s.register)
	mux.HandleFunc("POST /auth/login", s.login)
	mux.HandleFunc("GET /auth/me", s.me)
	mux.HandleFunc("GET /auth/users/{id}", s.publicUser) // used by other services to enrich

	h := httpx.Chain(mux, httpx.Recover, httpx.Logger, httpx.CORS)
	log.Printf("auth listening on %s", cfg.Addr)
	log.Fatal(http.ListenAndServe(cfg.Addr, h))
}

type credentials struct {
	Name         string `json:"name"`
	Email        string `json:"email"`
	Password     string `json:"password"`
	Phone        string `json:"phone"`
	AccountType  string `json:"accountType"`
	BusinessName string `json:"businessName"`
}

type authResponse struct {
	Token string `json:"token"`
	User  *User  `json:"user"`
}

func (s *server) register(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Password) < 6 {
		httpx.Fail(w, http.StatusBadRequest, "name required and password must be at least 6 characters")
		return
	}
	if _, err := mail.ParseAddress(in.Email); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "valid email required")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not hash password")
		return
	}
	acctType := strings.ToLower(strings.TrimSpace(in.AccountType))
	if acctType != "agency" {
		acctType = "individual"
	}
	u := &User{
		ID: id.New("usr"), Name: in.Name, Email: in.Email,
		PasswordHash: string(hash), Phone: in.Phone,
		AccountType: acctType, BusinessName: strings.TrimSpace(in.BusinessName),
		CreatedAt: time.Now().UTC(),
	}
	if err := s.store.Create(r.Context(), u); err != nil {
		if err == ErrEmailTaken {
			httpx.Fail(w, http.StatusConflict, "email already registered")
			return
		}
		httpx.Fail(w, http.StatusInternalServerError, "could not create account")
		return
	}
	s.issue(w, u)
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	u, err := s.store.ByEmail(r.Context(), in.Email)
	if err != nil {
		httpx.Fail(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		httpx.Fail(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	s.issue(w, u)
}

func (s *server) issue(w http.ResponseWriter, u *User) {
	tok, err := authn.Issue(s.secret, u.ID, u.Email, u.Name, tokenTTL)
	if err != nil {
		httpx.Fail(w, http.StatusInternalServerError, "could not issue token")
		return
	}
	httpx.JSON(w, http.StatusOK, authResponse{Token: tok, User: u})
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	c, err := authn.Parse(s.secret, bearer(r))
	if err != nil {
		httpx.Fail(w, http.StatusUnauthorized, "authentication required")
		return
	}
	u, err := s.store.ByID(r.Context(), c.UserID)
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, "user not found")
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

// publicUser returns non-sensitive fields for a user, for service-to-service
// enrichment (e.g. showing a host's name on a listing).
func (s *server) publicUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.store.ByID(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, "user not found")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id": u.ID, "name": u.Name, "phone": u.Phone,
		"accountType": u.AccountType, "businessName": u.BusinessName,
		"createdAt": u.CreatedAt,
	})
}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// seed inserts a demo host so the catalog has an owner on first run.
func (s *server) seed(ctx context.Context) {
	if _, err := s.store.ByEmail(ctx, "demo@renthub.dev"); err == nil {
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	_ = s.store.Create(ctx, &User{
		ID: "usr_demo", Name: "Demo Host", Email: "demo@renthub.dev",
		PasswordHash: string(hash), Phone: "+1 555 0100", CreatedAt: time.Now().UTC(),
	})
	log.Printf("auth: seeded demo account demo@renthub.dev / password123")
}

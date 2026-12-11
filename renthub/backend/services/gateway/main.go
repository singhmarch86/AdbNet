// Command gateway is the API gateway. It is the single origin the web and
// mobile clients talk to, forwarding each request to the right microservice
// and handling CORS centrally.
package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/renthub/backend/pkg/config"
	"github.com/renthub/backend/pkg/httpx"
)

func mustProxy(raw string) *httputil.ReverseProxy {
	u, err := url.Parse(raw)
	if err != nil {
		log.Fatalf("gateway: bad upstream %q: %v", raw, err)
	}
	return httputil.NewSingleHostReverseProxy(u)
}

func main() {
	cfg := config.Load(":8080")

	auth := mustProxy(cfg.AuthURL)
	listing := mustProxy(cfg.ListingURL)
	booking := mustProxy(cfg.BookingURL)

	route := func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == "/healthz":
			httpx.JSON(w, 200, map[string]string{"status": "ok", "service": "gateway"})
		case strings.HasPrefix(p, "/auth/"):
			auth.ServeHTTP(w, r)
		case strings.HasPrefix(p, "/bookings"):
			booking.ServeHTTP(w, r)
		// Availability lives in the booking service even though it hangs off
		// a /listings path.
		case strings.HasPrefix(p, "/listings/") && strings.HasSuffix(p, "/availability"):
			booking.ServeHTTP(w, r)
		case p == "/listings" || strings.HasPrefix(p, "/listings/") || p == "/categories":
			listing.ServeHTTP(w, r)
		default:
			httpx.Fail(w, http.StatusNotFound, "no route for "+p)
		}
	}

	h := httpx.Chain(http.HandlerFunc(route), httpx.Recover, httpx.Logger, httpx.CORS)
	log.Printf("gateway listening on %s  ->  auth=%s listing=%s booking=%s",
		cfg.Addr, cfg.AuthURL, cfg.ListingURL, cfg.BookingURL)
	log.Fatal(http.ListenAndServe(cfg.Addr, h))
}

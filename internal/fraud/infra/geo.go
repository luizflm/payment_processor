package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/luizflm/payment-processor/pkg/memcache"
)

// GeoResolver maps a client IP to a country code.
type GeoResolver interface {
	CountryCode(ctx context.Context, ip string) (string, error)
}

// StaticGeoResolver answers from a fixed table. It is the offline
// default and it also serves the local demo, where documentation
// range IPs simulate foreign traffic.
type StaticGeoResolver struct{}

// NewStaticGeoResolver builds the offline resolver.
func NewStaticGeoResolver() *StaticGeoResolver {
	return &StaticGeoResolver{}
}

// CountryCode resolves documentation ranges to fixed countries so
// demos can trigger the impossible travel signal deterministically.
func (r *StaticGeoResolver) CountryCode(_ context.Context, ip string) (string, error) {
	switch {
	case strings.HasPrefix(ip, "203.0.113."):
		return "US", nil
	case strings.HasPrefix(ip, "198.51.100."):
		return "AR", nil
	default:
		return "BR", nil
	}
}

// HTTPGeoResolver calls the ipapi.co free endpoint with an in process
// cache in front of it, because the free tier is heavily rate limited
// and the same IPs repeat constantly.
type HTTPGeoResolver struct {
	client *http.Client
	cache  *memcache.Cache[string]
}

// NewHTTPGeoResolver builds the online resolver.
func NewHTTPGeoResolver() *HTTPGeoResolver {
	return &HTTPGeoResolver{
		client: &http.Client{Timeout: 3 * time.Second},
		cache:  memcache.New[string](6*time.Hour, time.Hour),
	}
}

// CountryCode resolves through the API with caching.
func (r *HTTPGeoResolver) CountryCode(ctx context.Context, ip string) (string, error) {
	if code, ok := r.cache.Get(ip); ok {
		return code, nil
	}

	url := fmt.Sprintf("https://ipapi.co/%s/json/", ip)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("geo: build request: %w", err)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("geo: request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("geo: status %d", resp.StatusCode)
	}

	var body struct {
		CountryCode string `json:"country_code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("geo: decode: %w", err)
	}

	r.cache.Set(ip, body.CountryCode)
	return body.CountryCode, nil
}

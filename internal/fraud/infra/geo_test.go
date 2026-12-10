package infra

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStaticGeoResolver(t *testing.T) {
	resolver := NewStaticGeoResolver()
	ctx := context.Background()

	tests := []struct {
		ip       string
		expected string
	}{
		{"203.0.113.195", "US"},
		{"198.51.100.42", "AR"},
		{"192.168.1.1", "BR"},
		{"", "BR"},
	}

	for _, tt := range tests {
		code, err := resolver.CountryCode(ctx, tt.ip)
		assert.NoError(t, err)
		assert.Equal(t, tt.expected, code)
	}
}

func TestHTTPGeoResolver(t *testing.T) {
	ctx := context.Background()

	t.Run("cached hit", func(t *testing.T) {
		resolver := NewHTTPGeoResolver()
		resolver.cache.Set("1.2.3.4", "FR")

		code, err := resolver.CountryCode(ctx, "1.2.3.4")
		require.NoError(t, err)
		assert.Equal(t, "FR", code)
	})

	t.Run("invalid request URL", func(t *testing.T) {
		resolver := NewHTTPGeoResolver()

		code, err := resolver.CountryCode(ctx, "%")

		require.Error(t, err)
		assert.Empty(t, code)
		assert.Contains(t, err.Error(), "geo: build request")
	})

	t.Run("successful HTTP lookup and cache population", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/5.6.7.8/json/", r.URL.Path)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"country_code":"DE"}`))
		}))
		defer ts.Close()

		resolver := NewHTTPGeoResolver()
		resolver.client = ts.Client()

		// Override url in resolver by testing through a round tripper redirecting ipapi.co to ts.URL
		resolver.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			req.URL.Scheme = "http"
			req.URL.Host = ts.Listener.Addr().String()
			return http.DefaultTransport.RoundTrip(req)
		})

		code, err := resolver.CountryCode(ctx, "5.6.7.8")
		require.NoError(t, err)
		assert.Equal(t, "DE", code)

		// Check cached value
		cached, ok := resolver.cache.Get("5.6.7.8")
		assert.True(t, ok)
		assert.Equal(t, "DE", cached)
	})

	t.Run("HTTP non-200 status", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer ts.Close()

		resolver := NewHTTPGeoResolver()
		resolver.client = ts.Client()
		resolver.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			req.URL.Scheme = "http"
			req.URL.Host = ts.Listener.Addr().String()
			return http.DefaultTransport.RoundTrip(req)
		})

		_, err := resolver.CountryCode(ctx, "9.9.9.9")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "geo: status 429")
	})

	t.Run("HTTP malformed JSON response", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`invalid json`))
		}))
		defer ts.Close()

		resolver := NewHTTPGeoResolver()
		resolver.client = ts.Client()
		resolver.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			req.URL.Scheme = "http"
			req.URL.Host = ts.Listener.Addr().String()
			return http.DefaultTransport.RoundTrip(req)
		})

		_, err := resolver.CountryCode(ctx, "8.8.8.8")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "geo: decode")
	})

	t.Run("HTTP request connection error", func(t *testing.T) {
		resolver := NewHTTPGeoResolver()
		resolver.client = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return nil, http.ErrHandlerTimeout
			}),
		}

		_, err := resolver.CountryCode(ctx, "7.7.7.7")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "geo: request")
	})
}

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

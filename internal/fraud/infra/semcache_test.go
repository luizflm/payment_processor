package infra

import (
	"testing"
	"time"

	"github.com/luizflm/payment-processor/internal/fraud/domain"
	"github.com/stretchr/testify/assert"
)

func TestSemanticCache(t *testing.T) {
	currentTime := time.Now()
	cache := NewSemanticCache(3, 10*time.Minute, 0.8)
	cache.now = func() time.Time {
		return currentTime
	}

	t.Run("empty cache returns no match", func(t *testing.T) {
		assert.Equal(t, 0, cache.Len())
		_, _, ok := cache.Lookup([]float64{1.0, 0.0})
		assert.False(t, ok)
	})

	t.Run("stores and hits similar vector", func(t *testing.T) {
		cache.Store([]float64{1.0, 0.0}, domain.VerdictApprove)
		assert.Equal(t, 1, cache.Len())

		verdict, sim, ok := cache.Lookup([]float64{0.95, 0.05})
		assert.True(t, ok)
		assert.Equal(t, domain.VerdictApprove, verdict)
		assert.GreaterOrEqual(t, sim, 0.8)
	})

	t.Run("misses when similarity is below threshold", func(t *testing.T) {
		_, _, ok := cache.Lookup([]float64{0.0, 1.0})
		assert.False(t, ok)
	})

	t.Run("ignores expired entries", func(t *testing.T) {
		// Advance time past TTL
		currentTime = currentTime.Add(15 * time.Minute)
		_, _, ok := cache.Lookup([]float64{1.0, 0.0})
		assert.False(t, ok)
	})

	t.Run("evicts oldest entry when capacity exceeded (FIFO)", func(t *testing.T) {
		c := NewSemanticCache(2, 10*time.Minute, 0.8)
		c.now = func() time.Time { return currentTime }

		c.Store([]float64{1.0, 0.0}, domain.VerdictApprove)
		c.Store([]float64{0.0, 1.0}, domain.VerdictDeny)
		assert.Equal(t, 2, c.Len())

		// Add 3rd entry - should evict 1st entry
		c.Store([]float64{0.5, 0.5}, domain.VerdictManualReview)
		assert.Equal(t, 2, c.Len())

		// 1st entry should no longer be found
		_, _, ok := c.Lookup([]float64{1.0, 0.0})
		assert.False(t, ok)

		// 3rd entry should be found
		verdict, _, ok := c.Lookup([]float64{0.5, 0.5})
		assert.True(t, ok)
		assert.Equal(t, domain.VerdictManualReview, verdict)
	})

	t.Run("skips vector with dimension mismatch in lookup", func(t *testing.T) {
		c := NewSemanticCache(2, 10*time.Minute, 0.8)
		c.now = func() time.Time { return currentTime }
		c.Store([]float64{1.0, 0.0}, domain.VerdictApprove)

		// Lookup with different dimension
		_, _, ok := c.Lookup([]float64{1.0, 0.0, 0.0})
		assert.False(t, ok)
	})
}

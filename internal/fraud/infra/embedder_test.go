package infra

import (
	"math"
	"testing"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashingEmbedder_Embed(t *testing.T) {
	embedder := NewHashingEmbedder()

	t.Run("generates vector with correct dimension", func(t *testing.T) {
		vec := embedder.Embed("sample payment attempt text")
		assert.Len(t, vec, EmbeddingDim)

		// Check normalized length is approximately 1.0
		var sum float64
		for _, v := range vec {
			sum += v * v
		}
		assert.InDelta(t, 1.0, math.Sqrt(sum), 1e-5)
	})

	t.Run("deterministic embedding", func(t *testing.T) {
		vec1 := embedder.Embed("transaction from BR with high velocity")
		vec2 := embedder.Embed("transaction from BR with high velocity")
		assert.Equal(t, vec1, vec2)
	})

	t.Run("different texts produce different embeddings", func(t *testing.T) {
		vec1 := embedder.Embed("transaction from BR")
		vec2 := embedder.Embed("transaction from US")
		assert.NotEqual(t, vec1, vec2)
	})

	t.Run("empty text produces zero vector", func(t *testing.T) {
		vec := embedder.Embed("")
		assert.Len(t, vec, EmbeddingDim)
		for _, v := range vec {
			assert.Equal(t, 0.0, v)
		}
	})
}

func TestCosine(t *testing.T) {
	t.Run("identical vectors return 1.0", func(t *testing.T) {
		v := []float64{1.0, 2.0, 3.0}
		sim, err := Cosine(v, v)
		require.NoError(t, err)
		assert.InDelta(t, 1.0, sim, 1e-5)
	})

	t.Run("orthogonal vectors return 0.0", func(t *testing.T) {
		v1 := []float64{1.0, 0.0}
		v2 := []float64{0.0, 1.0}
		sim, err := Cosine(v1, v2)
		require.NoError(t, err)
		assert.InDelta(t, 0.0, sim, 1e-5)
	})

	t.Run("dimension mismatch returns error", func(t *testing.T) {
		v1 := []float64{1.0, 2.0}
		v2 := []float64{1.0, 2.0, 3.0}
		_, err := Cosine(v1, v2)
		assert.Error(t, err)
	})

	t.Run("zero vectors return 0.0 without error", func(t *testing.T) {
		v1 := []float64{0.0, 0.0}
		v2 := []float64{0.0, 0.0}
		sim, err := Cosine(v1, v2)
		require.NoError(t, err)
		assert.Equal(t, 0.0, sim)
	})
}

func TestHashingEmbedder_DefineEmbedder(t *testing.T) {
	ctx := t.Context()
	g := genkit.Init(ctx)
	embedder := NewHashingEmbedder()

	aiEmbedder := embedder.DefineEmbedder(g)
	require.NotNil(t, aiEmbedder)

	doc1 := ai.DocumentFromText("payment authorization test", nil)
	doc2 := ai.DocumentFromText("refund request test", nil)

	resp, err := aiEmbedder.Embed(ctx, &ai.EmbedRequest{Input: []*ai.Document{doc1, doc2}})
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Len(t, resp.Embeddings, 2)
	assert.Len(t, resp.Embeddings[0].Embedding, EmbeddingDim)
	assert.Len(t, resp.Embeddings[1].Embedding, EmbeddingDim)
}

package infra

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadModel(t *testing.T) {
	t.Run("loads default embedded model when path is empty", func(t *testing.T) {
		model, err := LoadModel("")
		require.NoError(t, err)
		assert.NotNil(t, model)
		assert.NotEmpty(t, model.Trees)
	})

	t.Run("loads model from valid file path", func(t *testing.T) {
		tmpDir := t.TempDir()
		modelPath := filepath.Join(tmpDir, "model.json")
		err := os.WriteFile(modelPath, defaultModel, 0644)
		require.NoError(t, err)

		model, err := LoadModel(modelPath)
		require.NoError(t, err)
		assert.NotNil(t, model)
		assert.Equal(t, len(model.Trees), len(model.Trees))
	})

	t.Run("returns error when file does not exist", func(t *testing.T) {
		model, err := LoadModel("/non/existing/model.json")
		assert.Error(t, err)
		assert.Nil(t, model)
		assert.Contains(t, err.Error(), "model: failed to load model")
	})

	t.Run("returns error when file content is invalid JSON", func(t *testing.T) {
		tmpDir := t.TempDir()
		modelPath := filepath.Join(tmpDir, "invalid_model.json")
		err := os.WriteFile(modelPath, []byte(`invalid json`), 0644)
		require.NoError(t, err)

		model, err := LoadModel(modelPath)
		assert.Error(t, err)
		assert.Nil(t, model)
	})
}

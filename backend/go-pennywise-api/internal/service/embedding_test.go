package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/stretchr/testify/assert"
)

func TestEmbeddingService_GetAndCreate(t *testing.T) {
	svc := NewEmbeddingService(nil)
	assert.NotNil(t, svc)
	docs, err := svc.Get(context.Background(), "journal_bullet", "query", 5)
	assert.NoError(t, err)
	assert.Nil(t, docs)
	err = svc.Create(context.Background(), model.Embedding{})
	assert.NoError(t, err)
}

func TestNewCipherClient(t *testing.T) {
	assert.NotNil(t, NewCipherClient(nil))
}

package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var keyIDPattern = regexp.MustCompile(`^k_[0-9a-f]{12}$`)

func TestAPIKeyService_GenerateReturnsAPublicKeyID(t *testing.T) {
	svc := NewApiKeyService(nil)
	seen, seenKeys := map[string]bool{}, map[string]bool{}
	for i := 0; i < 1000; i++ {
		fullKey, keyID, err := svc.Generate()
		require.NoError(t, err)
		require.Regexp(t, keyIDPattern, keyID)
		require.False(t, seen[keyID], "key ids are unique")
		seen[keyID] = true
		require.False(t, seenKeys[fullKey], "keys are unique")
		seenKeys[fullKey] = true

		require.True(t, model.ValidAPIKeyFormat(fullKey))
		_, _, secret, _ := model.ParseAPIKey(fullKey)
		assert.NotContains(t, secret, strings.TrimPrefix(keyID, "k_"), "the id is not a piece of the secret")
	}
}

// Every key used to be stored with key_id = "", so the second key ever created
// violated UNIQUE (key_id).
func TestAPIKeyService_CreateStoresDistinctKeyIDs(t *testing.T) {
	repo := &mockAPIKeyRepo{}
	svc := NewApiKeyService(repo)
	ctx := utils.WithUserID(context.Background(), uuid.New())
	var stored []*model.APIKey
	repo.On("Create", mock.Anything, mock.Anything).Return(nil).Run(func(args mock.Arguments) {
		stored = append(stored, args.Get(1).(*model.APIKey))
	})

	key1, err := svc.Create(ctx, &model.APIKey{Name: "insomnia-local"})
	require.NoError(t, err)
	key2, err := svc.Create(ctx, &model.APIKey{Name: "insomnia-local"})
	require.NoError(t, err)

	require.Len(t, stored, 2)
	assert.Regexp(t, keyIDPattern, stored[0].KeyID)
	assert.Regexp(t, keyIDPattern, stored[1].KeyID)
	assert.NotEqual(t, stored[0].KeyID, stored[1].KeyID)
	assert.Equal(t, utils.Hash(key1), stored[0].HashedKey)
	assert.Equal(t, utils.Hash(key2), stored[1].HashedKey)
}

// The random part of a key is the secret; it must not reach the logs, at any level.
func TestAPIKeyService_NeverLogsTheSecret(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))

	repo := &mockAPIKeyRepo{}
	svc := NewApiKeyService(repo)
	repo.On("GetByHash", mock.Anything, mock.Anything).Return(&model.APIKey{}, nil)
	fullKey, _, err := svc.Generate()
	require.NoError(t, err)
	_, _, secret, _ := model.ParseAPIKey(fullKey)

	_, err = svc.GetByHash(context.Background(), fullKey)
	require.NoError(t, err)

	assert.NotContains(t, buf.String(), secret)
	assert.NotContains(t, buf.String(), fullKey)
}

func TestAPIKeyFormat(t *testing.T) {
	random := strings.Repeat("A", base64.RawURLEncoding.EncodedLen(KeyLength))
	prefix, version, secret, ok := model.ParseAPIKey("pwk_v1_" + random)
	assert.True(t, ok)
	assert.Equal(t, []string{"pwk", "v1", random}, []string{prefix, version, secret})

	for key, want := range map[string]bool{
		"pwk_v1_" + random: true,
		"bad_v1_" + random: false,
		"bad_v1_abcdefg":   false,
		"pwk_v2_" + random: false,
		"pwk_v2_abcdefg":   false,
		"pwk_v1_short":     false,
		"pwk_v1_abc_def":   false,
		"onlyone_segment":  false,
		"badkey":           false,
	} {
		assert.Equal(t, want, model.ValidAPIKeyFormat(key), key)
	}
}

func TestAPIKeyService(t *testing.T) {
	userID, id := uuid.New(), uuid.New()
	ctx := utils.WithUserID(context.Background(), userID)
	runRepoCalls(t, ctx, []repoCall[*mockAPIKeyRepo]{
		{
			method: "GetByKeyID",
			args:   []any{userID, "kid123"},
			answer: &model.APIKey{Name: "key"},
			call: func(ctx context.Context, repo *mockAPIKeyRepo) (any, error) {
				return NewApiKeyService(repo).GetByKeyID(ctx, "kid123")
			},
		},
		{
			method: "GetByHash",
			args:   []any{utils.Hash("pwk_v1_key")},
			answer: &model.APIKey{Name: "hashed-key"},
			call: func(ctx context.Context, repo *mockAPIKeyRepo) (any, error) {
				return NewApiKeyService(repo).GetByHash(ctx, "pwk_v1_key")
			},
		},
		{
			method: "UpdateLastUsed",
			args:   []any{id},
			call: func(ctx context.Context, repo *mockAPIKeyRepo) (any, error) {
				return nil, NewApiKeyService(repo).UpdateLastUsed(ctx, id)
			},
		},
	})
}

func TestAPIKeyService_CreateErrors(t *testing.T) {
	repo := &mockAPIKeyRepo{}
	svc := NewApiKeyService(repo)
	ctx := utils.WithUserID(context.Background(), uuid.New())
	_, err := svc.Create(ctx, &model.APIKey{})
	assert.Error(t, err, "a name is required")

	repo.On("Create", mock.Anything, mock.Anything).Return(assert.AnError)
	_, err = svc.Create(ctx, &model.APIKey{Name: "mykey"})
	assert.ErrorIs(t, err, assert.AnError)
	repo.AssertExpectations(t)
}

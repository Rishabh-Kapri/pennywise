package model

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCategoryPartsSplit(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	// 0.1+0.2 isn't 0.3 in floating point; the paise are.
	parts, main, err := CategoryParts{{a, -0.1}, {b, -0.2000000001}}.Split(-0.3)
	require.NoError(t, err)
	require.Equal(t, b, main)
	require.Equal(t, CategoryParts{{a, -0.1}, {b, -0.2}}, parts)
	_, _, err = CategoryParts{{a, 40}, {b, 60}}.Split(100)
	require.NoError(t, err, "a refund splits too")

	for name, bad := range map[string]CategoryParts{
		"one part":         {{a, -100}},
		"short by a paisa": {{a, -40}, {b, -59.99}},
		"mixed signs":      {{a, -140}, {b, 40}},
		"zero part":        {{a, -100}, {b, 0}},
		"same category":    {{a, -40}, {a, -60}},
		"no category":      {{a, -40}, {uuid.Nil, -60}},
		"over":             {{a, -40}, {b, -40}, {c, -40}},
	} {
		_, _, err := bad.Split(-100)
		require.Error(t, err, name)
	}
}

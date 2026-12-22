package service

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSuggestCovers(t *testing.T) {
	dining, travel, fun := uuid.New(), uuid.New(), uuid.New()
	line := func(id uuid.UUID, name string, closing, free float64) model.MonthLine {
		return model.MonthLine{ID: id, Name: name, Closing: closing, Free: free}
	}
	review := model.MonthReview{Lines: []model.MonthLine{
		line(uuid.New(), "Groceries", -500, -500), line(uuid.New(), "Fuel", -800, -800),
		line(dining, "Dining", 900, 900), line(travel, "Travel", 5000, 5000), line(fun, "Fun", 3000, 100),
	}}
	review.Lines[0].Sources = map[uuid.UUID]int{dining: 3, travel: 1}
	suggestCovers(&review)
	require.NotNil(t, review.Lines[0].Cover)
	assert.Equal(t, model.CoverSuggestion{From: &dining, Name: "Dining", Amount: 500, Leaves: 400}, *review.Lines[0].Cover, "it usually comes from Dining")
	assert.Equal(t, "Travel", review.Lines[1].Cover.Name, "Dining has too little left and Fun's money is promised to bills")
	assert.Nil(t, review.Lines[2].Cover)

	review.Lines[0].Cover, review.Lines[1].Cover, review.ReadyToAssign = nil, nil, 600
	suggestCovers(&review)
	assert.Nil(t, review.Lines[0].Cover.From)
	assert.Equal(t, 100., review.Lines[0].Cover.Leaves)
	assert.Equal(t, "Travel", review.Lines[1].Cover.Name, "what's left to assign is spent once")
}

package memory

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// A new repository method has to be put on one side or the other here.
func TestReadOnlyRefusesEveryChange(t *testing.T) {
	reads := []string{"Alike", "EpisodeFeedback", "Episodes", "EpisodesOf", "FeedbackAbout", "Knew", "Note", "Notes",
		"Past", "PaymentFeedback", "Payments", "Place", "Search", "Things", "Unembedded"}
	store := reflect.ValueOf(ReadOnly(nil))
	methods := reflect.TypeFor[repository.MemoryRepository]()
	for i := range methods.NumMethod() {
		name := methods.Method(i).Name
		if slices.Contains(reads, name) {
			continue
		}
		method := store.MethodByName(name)
		args := []reflect.Value{reflect.ValueOf(context.Background())}
		for a := 1; a < method.Type().NumIn(); a++ {
			args = append(args, reflect.Zero(method.Type().In(a)))
		}
		out := method.Call(args)
		require.False(t, out[len(out)-1].IsNil(), "%s must be refused", name)
	}
}

func TestAlikeSaysHowAlike(t *testing.T) {
	h := newHome(t)
	bought := h.episode(t, h.me, "Shop: treadmill")
	h.answer(t, h.me, bought, Answer{Thing: "treadmill", Suggested: &h.purchases, Chosen: h.health}, Answer{Thing: "lamp", Chosen: h.homeware})
	h.episode(t, h.partner, "Shop: walking pad")

	ask := func(user uuid.UUID, v *model.MemoryVector) []model.MemoryAlike {
		got, err := ReadOnly(h.Store).Alike(context.Background(), model.MemorySearch{BudgetID: h.budget, UserID: user, Text: "yoga mat", Vector: v, Limit: 10})
		require.NoError(t, err)
		return got
	}
	vector, err := h.embedder.Embed(context.Background(), h.budget, "yoga mat")
	require.NoError(t, err)
	got := ask(h.me, vector)
	require.Len(t, got, 3, "a partner's purchase isn't shown")
	require.Equal(t, "lamp", got[2].Text)
	require.Greater(t, got[0].Score, 0.9)
	require.Less(t, got[2].Score, 0.5)
	for _, a := range got {
		require.True(t, a.ByMeaning)
		switch a.Layer {
		case model.MemoryLayerFeedback:
			require.Equal(t, map[string]string{"treadmill": "Health", "lamp": "Home Purchases"}[a.Text], a.CategoryName)
		case model.MemoryLayerEpisodes:
			require.Contains(t, a.Embedded, ". Shop: treadmill")
		}
	}
	require.Len(t, ask(uuid.Nil, vector), 2, "without a person there are no episodes")
	for _, a := range ask(h.me, nil) {
		require.False(t, a.ByMeaning)
	}
	other := *vector
	other.Model = "another"
	require.False(t, ask(h.me, &other)[0].ByMeaning, "vectors of two models aren't compared")
}

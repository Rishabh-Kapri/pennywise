package memory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	sharedsql "github.com/Rishabh-Kapri/pennywise/backend/shared/migrations/sql"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

// The service's rules and its queries only mean something together, so these run
// on a real, throwaway database. See shared/adapters/postgres/integration_test.go.

// meanings stands in for an embedding model: things about the same topic point
// the same way, whatever their words.
type meanings struct {
	model string
	err   error
}

var topics = [][]string{
	{"treadmill", "yoga mat", "walking pad"},
	{"lamp", "laundry basket", "wall hook", "wall hooks", "home order"},
	{"charger", "usb hub", "gadget order"},
}

func (m *meanings) Embed(_ context.Context, _ uuid.UUID, text string) (*model.MemoryVector, error) {
	if m.err != nil || m.model == "" {
		return nil, m.err
	}
	v := make([]float64, client.EmbeddingDimensions)
	v[len(topics)] = 0.1
	for i, words := range topics {
		for _, w := range words {
			if strings.Contains(strings.ToLower(text), w) {
				v[i] = 1
			}
		}
	}
	return &model.MemoryVector{Model: m.model, Values: v}, nil
}

type home struct {
	Service
	embedder                    *meanings
	conn                        *pgx.Conn
	budget, me, partner         uuid.UUID
	purchases, homeware, health uuid.UUID
}

func newHome(t *testing.T) home {
	t.Helper()
	admin := os.Getenv("PENNYWISE_TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("PENNYWISE_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	root, err := pgx.Connect(ctx, admin)
	require.NoError(t, err)
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	name := "pw_test_" + hex.EncodeToString(suffix)
	_, err = root.Exec(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = root.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = root.Close(ctx)
	})
	u, err := url.Parse(admin)
	require.NoError(t, err)
	u.Path = "/" + name
	conn, err := pgx.Connect(ctx, u.String())
	require.NoError(t, err)
	entries, err := fs.ReadDir(sharedsql.Migrations, sharedsql.MigrationsDir)
	require.NoError(t, err)
	for _, e := range entries {
		body, err := fs.ReadFile(sharedsql.Migrations, path.Join(sharedsql.MigrationsDir, e.Name()))
		require.NoError(t, err)
		up, _, _ := strings.Cut(string(body), "-- +goose Down")
		_, err = conn.Exec(ctx, up)
		require.NoError(t, err, e.Name())
	}
	db, err := factory.ConnectDB(ctx, factory.Config{URL: u.String()})
	require.NoError(t, err)
	t.Cleanup(db.Close)

	h := home{embedder: &meanings{model: "test"}, conn: conn}
	h.Service = Service{Store: db.Memory, Txn: db.DBTxn, Embedder: h.embedder}
	group := uuid.New()
	for _, id := range []*uuid.UUID{&h.budget, &h.me, &h.partner, &h.purchases, &h.homeware, &h.health} {
		*id = uuid.New()
	}
	h.exec(t, `INSERT INTO auth_users(id) VALUES($1),($2)`, h.me, h.partner)
	h.exec(t, `INSERT INTO budgets(id,name,user_id) VALUES($1,'Home',$2)`, h.budget, h.me)
	h.exec(t, `INSERT INTO budget_members(budget_id,user_id,role) VALUES($1,$2,'owner'),($1,$3,'editor') ON CONFLICT DO NOTHING`, h.budget, h.me, h.partner)
	h.exec(t, `INSERT INTO category_groups(id,name,budget_id) VALUES($1,'All',$2)`, group, h.budget)
	h.exec(t, `INSERT INTO categories(id,name,budget_id,category_group_id) VALUES($1,'Purchases',$4,$5),($2,'Home Purchases',$4,$5),($3,'Health',$4,$5)`,
		h.purchases, h.homeware, h.health, h.budget, group)
	return h
}

func (h home) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := h.conn.Exec(context.Background(), sql, args...)
	require.NoError(t, err)
}

func (h home) episode(t *testing.T, who uuid.UUID, summary string, facts ...model.MemoryFact) uuid.UUID {
	t.Helper()
	e, err := h.SaveEpisode(context.Background(), model.MemoryEpisode{
		BudgetID: h.budget, UserID: who, Kind: model.MemoryEpisodePurchase, Key: summary, Summary: summary, HappenedOn: time.Now(), DatedBy: model.MemoryDatedByPayment, Facts: facts,
	})
	require.NoError(t, err)
	return e.ID
}

func (h home) answer(t *testing.T, who, episode uuid.UUID, answers ...Answer) {
	t.Helper()
	for i := range answers {
		answers[i].By = who
	}
	require.NoError(t, h.RecordAnswers(context.Background(), h.budget, episode, answers))
}

// learned is each note as "thing > category", with "?" when it's disputed.
func (h home) learned(t *testing.T, who uuid.UUID) []string {
	t.Helper()
	notes, err := h.Notes(context.Background(), h.budget, who)
	require.NoError(t, err)
	names := map[uuid.UUID]string{h.purchases: "Purchases", h.homeware: "Home", h.health: "Health"}
	out := []string{}
	for _, n := range notes {
		s := n.Body
		if n.CategoryID != nil {
			s += " > " + names[*n.CategoryID]
		}
		if n.Disputed {
			s += "?"
		}
		out = append(out, s)
	}
	return out
}

func TestACorrectionIsRecalledByMeaning(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	h.answer(t, h.me, h.episode(t, h.me, "A treadmill and a charger"),
		Answer{uuid.Nil, "treadmill", &h.purchases, h.health}, Answer{uuid.Nil, "charger", &h.purchases, h.purchases})
	h.answer(t, h.me, h.episode(t, h.me, "Home order: lamp"), Answer{uuid.Nil, "lamp", &h.purchases, h.homeware})

	got, err := h.Recall(ctx, h.budget, h.me, "yoga mat", 1)
	require.NoError(t, err)
	require.Len(t, got.Answers, 1)
	require.Equal(t, "treadmill", got.Answers[0].Subject)
	require.Equal(t, model.MemoryCorrected, got.Answers[0].Verdict)
	require.Equal(t, h.purchases, *got.Answers[0].SuggestedCategoryID)
	require.Equal(t, h.health, *got.Answers[0].CategoryID)
	require.Equal(t, "treadmill", got.Notes[0].Body)
	require.Equal(t, "A treadmill and a charger", got.Episodes[0].Summary, "episodes are searched by meaning too")
}

func TestWithoutAModelItGoesByWordsAndCatchesUp(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	h.embedder.err = errors.New("off")
	h.answer(t, h.me, h.episode(t, h.me, "Order: treadmill"), Answer{uuid.Nil, "treadmill", &h.purchases, h.health})
	h.answer(t, h.me, h.episode(t, h.me, "Order: wall hooks"), Answer{uuid.Nil, "wall hooks", &h.purchases, h.homeware})
	got, err := h.Recall(ctx, h.budget, h.me, "hooks", 1)
	require.NoError(t, err)
	require.Equal(t, "wall hooks", got.Answers[0].Subject)
	require.Equal(t, "Order: wall hooks", got.Episodes[0].Summary)

	h.embedder.err = nil
	n, err := h.FillVectors(ctx, h.budget, 100)
	require.NoError(t, err)
	require.Equal(t, 6, n, "two episodes, answers and notes")
	got, err = h.Recall(ctx, h.budget, h.me, "yoga mat", 1)
	require.NoError(t, err)
	require.Equal(t, "treadmill", got.Answers[0].Subject)
	require.Equal(t, "Order: treadmill", got.Episodes[0].Summary)

	n, err = h.FillVectors(ctx, h.budget, 100)
	require.NoError(t, err)
	require.Zero(t, n)
	h.embedder.model = "another"
	n, err = h.FillVectors(ctx, h.budget, 100)
	require.NoError(t, err)
	require.Equal(t, 6, n, "vectors from another model can't be compared")
}

func TestAnsweringAgainReplaces(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	e := h.episode(t, h.me, "Home order")
	h.answer(t, h.me, e, Answer{uuid.Nil, "Wall Hooks", &h.purchases, h.homeware}, Answer{uuid.Nil, "wall hook", &h.purchases, h.homeware})
	require.Equal(t, []string{"Wall Hooks > Home"}, h.learned(t, h.me), "the same thing twice counts once")

	// The agent now suggests it, and the split is saved again unchanged.
	h.answer(t, h.me, e, Answer{uuid.Nil, "wall hooks", &h.homeware, h.homeware})
	got, err := h.Recall(ctx, h.budget, h.me, "wall hooks", 5)
	require.NoError(t, err)
	require.Len(t, got.Answers, 1)
	require.Equal(t, model.MemoryCorrected, got.Answers[0].Verdict, "it is still a correction")

	h.answer(t, h.me, e, Answer{uuid.Nil, "wall hooks", &h.homeware, h.purchases})
	require.Equal(t, []string{"wall hooks > Purchases"}, h.learned(t, h.me))
	h.answer(t, h.me, e)
	require.Empty(t, h.learned(t, h.me))
}

func TestChoosingBeatsAccepting(t *testing.T) {
	h := newHome(t)
	h.answer(t, h.me, h.episode(t, h.me, "one"), Answer{uuid.Nil, "lamp", &h.purchases, h.homeware})
	h.answer(t, h.me, h.episode(t, h.me, "two"), Answer{uuid.Nil, "lamp", &h.purchases, h.purchases})
	require.Equal(t, []string{"lamp > Home"}, h.learned(t, h.me))
	h.answer(t, h.me, h.episode(t, h.me, "three"), Answer{uuid.Nil, "lamp", &h.homeware, h.health})
	require.Equal(t, []string{"lamp > Health"}, h.learned(t, h.me), "the latest choice counts")
	notes, err := h.Notes(context.Background(), h.budget, h.me)
	require.NoError(t, err)
	require.Len(t, notes[0].For, 1)
	require.Len(t, notes[0].Against, 2)
}

func TestDisagreementIsKept(t *testing.T) {
	h := newHome(t)
	h.answer(t, h.me, h.episode(t, h.me, "mine"), Answer{uuid.Nil, "lamp", &h.purchases, h.homeware})
	h.answer(t, h.partner, h.episode(t, h.partner, "theirs"), Answer{uuid.Nil, "lamp", &h.homeware, h.purchases})
	require.ElementsMatch(t, []string{"lamp > Home?", "lamp > Purchases?"}, h.learned(t, h.me))
	h.answer(t, h.partner, h.episode(t, h.partner, "later"), Answer{uuid.Nil, "lamp", &h.purchases, h.homeware})
	require.Equal(t, []string{"lamp > Home"}, h.learned(t, h.me))
}

func TestWhatIsPrivate(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	h.answer(t, h.me, h.episode(t, h.me, "Home order: Acme lamp"), Answer{uuid.Nil, "lamp", &h.purchases, h.homeware})
	require.NoError(t, h.Tell(ctx, h.budget, h.me, Statement{Kind: model.MemoryPreference, Text: "Keep answers short"}))
	require.NoError(t, h.Tell(ctx, h.budget, h.me, Statement{Kind: model.MemoryMeaning, Text: "Pathology Lab counts as medical"}))

	mine, err := h.Recall(ctx, h.budget, h.me, "lamp", 5)
	require.NoError(t, err)
	require.Len(t, mine.Episodes, 1)
	require.Len(t, mine.Preferences, 1)
	theirs, err := h.Recall(ctx, h.budget, h.partner, "lamp", 5)
	require.NoError(t, err)
	require.Empty(t, theirs.Episodes)
	require.Empty(t, theirs.Preferences)
	require.Len(t, theirs.Notes, 2, "what is about the budget is shared")
	require.Len(t, theirs.Answers, 1)

	require.ElementsMatch(t, []string{"Pathology Lab counts as medical", "lamp > Home"}, h.learned(t, h.partner))
	require.ErrorIs(t, h.Forget(ctx, h.budget, h.partner, mine.Preferences[0].ID), repository.ErrNotFound)
	other, err := h.Recall(ctx, uuid.New(), h.me, "lamp", 5)
	require.NoError(t, err)
	require.Equal(t, model.MemoryRecall{Answers: other.Answers, Notes: other.Notes, Episodes: other.Episodes, Preferences: other.Preferences}, other)
	require.Empty(t, other.Answers)
	require.Empty(t, other.Notes)
	require.Empty(t, other.Preferences)
}

func TestForgettingStaysForgotten(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	h.answer(t, h.me, h.episode(t, h.me, "one"), Answer{uuid.Nil, "lamp", &h.homeware, h.purchases})
	h.answer(t, h.me, h.episode(t, h.me, "two"), Answer{uuid.Nil, "lamp", &h.purchases, h.homeware})
	notes, err := h.Notes(ctx, h.budget, h.me)
	require.NoError(t, err)
	require.NoError(t, h.Forget(ctx, h.budget, h.me, notes[0].ID))
	require.Empty(t, h.learned(t, h.me), "the earlier answer doesn't come back in its place")
	require.NoError(t, h.Tell(ctx, h.budget, h.me, Statement{Kind: model.MemoryCategory, Text: "Lamps", CategoryID: &h.homeware}))
	require.Equal(t, []string{"Lamps > Home"}, h.learned(t, h.me), "it can be learned again")
}

func TestRemovingAFactRechecks(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	fact := model.MemoryFact{Kind: model.MemoryFactTransaction, ID: uuid.New()}
	h.answer(t, h.me, h.episode(t, h.me, "one"), Answer{uuid.Nil, "lamp", &h.purchases, h.homeware})
	h.answer(t, h.me, h.episode(t, h.me, "two", fact), Answer{uuid.Nil, "lamp", &h.homeware, h.health}, Answer{uuid.Nil, "treadmill", &h.purchases, h.health})
	require.ElementsMatch(t, []string{"lamp > Health", "treadmill > Health"}, h.learned(t, h.me))
	require.NoError(t, h.RemoveFact(ctx, h.budget, fact))
	require.Equal(t, []string{"lamp > Home"}, h.learned(t, h.me), "what it had replaced counts again")
	require.NoError(t, h.RemoveFact(ctx, h.budget, fact))
}

func TestCategoriesMustBeTheBudgets(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	e := h.episode(t, h.me, "one")
	h.answer(t, h.me, e, Answer{uuid.Nil, "lamp", nil, h.homeware})
	stranger := uuid.New()
	require.ErrorIs(t, h.RecordAnswers(ctx, h.budget, e, []Answer{{h.me, "lamp", nil, stranger}}), repository.ErrNotFound)
	require.Equal(t, []string{"lamp > Home"}, h.learned(t, h.me), "a failed change changes nothing")

	h.exec(t, `UPDATE categories SET deleted=true WHERE id=$1`, h.homeware)
	require.Empty(t, h.learned(t, h.me))
	got, err := h.Recall(ctx, h.budget, h.me, "lamp", 5)
	require.NoError(t, err)
	require.Empty(t, got.Answers)
}

func TestSavingAnEpisodeAgainUpdatesIt(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	fact := model.MemoryFact{Kind: model.MemoryFactTransaction, ID: uuid.New()}
	e := model.MemoryEpisode{BudgetID: h.budget, UserID: h.me, Kind: model.MemoryEpisodePurchase, Key: "k", Summary: "Order: lamp", HappenedOn: time.Now(), DatedBy: model.MemoryDatedByPayment, Facts: []model.MemoryFact{fact}}
	first, err := h.SaveEpisode(ctx, e)
	require.NoError(t, err)
	h.embedder.err = errors.New("off")
	e.UserID, e.Facts = h.partner, []model.MemoryFact{{Kind: model.MemoryFactDocument, ID: uuid.New()}}
	again, err := h.SaveEpisode(ctx, e)
	require.NoError(t, err)
	require.Equal(t, first.ID, again.ID)
	require.Equal(t, h.me, again.UserID)
	missing, err := h.Store.Unembedded(ctx, h.budget, "test", 10)
	require.NoError(t, err)
	require.Empty(t, missing, "the vector still fits the text")
	e.Summary = "Order: treadmill"
	_, err = h.SaveEpisode(ctx, e)
	require.NoError(t, err)
	missing, err = h.Store.Unembedded(ctx, h.budget, "test", 10)
	require.NoError(t, err)
	require.Len(t, missing, 1)

	got, err := h.Recall(ctx, h.budget, h.me, "treadmill", 5)
	require.NoError(t, err)
	require.Len(t, got.Episodes, 1)
	require.Len(t, got.Episodes[0].Facts, 2)
}

func TestBadInputIsRefused(t *testing.T) {
	ctx, id := context.Background(), uuid.New()
	s := Service{Embedder: &meanings{}}
	for _, said := range []Statement{
		{Kind: model.MemoryPreference, Text: "  "},
		{Kind: model.MemoryPreference, Text: strings.Repeat("a", maxText+1)},
		{Kind: model.MemoryPreference, Text: "x", CategoryID: &id},
		{Kind: model.MemoryCategory, Text: "lamp"},
		{Kind: "belief", Text: "x"},
	} {
		require.Error(t, s.Tell(ctx, id, id, said))
	}
	require.Error(t, s.RecordAnswers(ctx, id, id, []Answer{{Thing: " "}}))
}

func TestSubjectKey(t *testing.T) {
	require.Equal(t, subjectKey("Wall  Hooks"), subjectKey("wall hook"))
	require.NotEqual(t, subjectKey("lamp"), subjectKey("lamp shade"))
	require.Equal(t, "s", subjectKey("S"))
}

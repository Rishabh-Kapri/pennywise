package memory

import (
	"context"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func date(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestPeriod(t *testing.T) {
	for _, c := range []struct{ today, name, from, to string }{
		{"2026-12-27", "today", "2026-12-27", "2026-12-27"},
		{"2026-12-27", "yesterday", "2026-12-26", "2026-12-26"},
		{"2026-12-27", "last_7_days", "2026-12-21", "2026-12-27"},
		{"2026-12-27", "last_30_days", "2026-11-28", "2026-12-27"},
		{"2026-12-27", "this_week", "2026-12-21", "2026-12-27"}, // a Sunday
		{"2026-12-27", "last_week", "2026-12-14", "2026-12-20"},
		{"2026-12-28", "last_week", "2026-12-21", "2026-12-27"}, // a Monday
		{"2026-12-28", "this_week", "2026-12-28", "2026-12-28"},
		{"2026-03-31", "last_month", "2026-02-01", "2026-02-28"},
		{"2026-01-05", "last_month", "2025-12-01", "2025-12-31"},
		{"2026-01-05", "this_year", "2026-01-01", "2026-01-05"},
		{"2026-01-05", "last_year", "2025-01-01", "2025-12-31"},
	} {
		from, to, ok := Period(c.name, date(c.today))
		require.True(t, ok)
		require.Equal(t, []string{c.from, c.to}, []string{from.Format(time.DateOnly), to.Format(time.DateOnly)}, "%s on %s", c.name, c.today)
	}
	for _, name := range PeriodNames {
		_, _, ok := Period(name, date("2026-12-27"))
		require.True(t, ok, name)
	}
	_, _, ok := Period("last_fortnight", date("2026-12-27"))
	require.False(t, ok)
	india := time.FixedZone("IST", 5*3600+1800)
	require.Equal(t, date("2026-12-28"), Day(time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC), india), "already tomorrow there")
}

func TestEpisodesAreFoundByDate(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	save := func(who uuid.UUID, key, day, summary string) {
		_, err := h.SaveEpisode(ctx, model.MemoryEpisode{BudgetID: h.budget, UserID: who, Kind: model.MemoryEpisodePurchase,
			Key: key, Summary: summary, HappenedOn: date(day), DatedBy: model.MemoryDatedByReceipt})
		require.NoError(t, err)
	}
	save(h.me, "a", "2026-03-31", "Shop: charger")
	save(h.me, "b", "2026-07-01", "Shop: treadmill")
	save(h.me, "c", "2026-07-31", "Shop: charger, lamp")
	save(h.me, "d", "2026-11-03", "Shop: charger")
	save(h.partner, "e", "2026-07-15", "Shop: usb hub")
	find := func(q model.MemoryEpisodeSearch) []string {
		t.Helper()
		q.BudgetID = h.budget
		if q.UserID == uuid.Nil {
			q.UserID = h.me
		}
		got, err := h.Episodes(ctx, q)
		require.NoError(t, err)
		keys := []string{}
		for _, e := range got {
			keys = append(keys, e.Key)
		}
		return keys
	}
	from, to := date("2026-07-01"), date("2026-07-31")
	for name, off := range map[string]error{"by meaning": nil, "by words": context.DeadlineExceeded} {
		h.embedder.err = off
		require.Equal(t, []string{"c", "b"}, find(model.MemoryEpisodeSearch{From: &from, To: &to}), name)
		require.Equal(t, []string{"b", "c"}, find(model.MemoryEpisodeSearch{From: &from, To: &to, Order: model.MemoryOrderOldest}), name)
		require.Equal(t, []string{"c"}, find(model.MemoryEpisodeSearch{Text: "charger", From: &from, To: &to, Limit: 1}), name)
		require.Equal(t, []string{"d", "c", "b", "a"}, find(model.MemoryEpisodeSearch{}), name)
		require.Equal(t, []string{"a"}, find(model.MemoryEpisodeSearch{Order: model.MemoryOrderOldest, Limit: 1}), name)
		require.Equal(t, []string{"e"}, find(model.MemoryEpisodeSearch{UserID: h.partner}), name)
	}
	h.embedder.err = nil

	// The words asked for come before anything that only means something alike.
	save(h.me, "f", "2026-02-01", "Mart: milk (AMUL TAAZA TONED 500ML), soap (CINTHOL ORIGINAL)")
	for name, off := range map[string]error{"by meaning": nil, "by words": context.DeadlineExceeded} {
		h.embedder.err = off
		for _, asked := range []string{"amul taaza", "Taaza", "milk"} {
			require.Equal(t, []string{"f"}, find(model.MemoryEpisodeSearch{Text: asked, Limit: 1}), "%s %s", asked, name)
		}
	}
	h.embedder.err = nil
	// The most alike come first, then they are put in order of time.
	require.Equal(t, []string{"d", "a"}, find(model.MemoryEpisodeSearch{Text: "charger", Limit: 2, Order: model.MemoryOrderNewest}))
	_, err := h.Episodes(ctx, model.MemoryEpisodeSearch{BudgetID: h.budget, UserID: h.me, Order: "random"})
	require.Error(t, err)
}

func TestCorrectingADateChangesWhatIsEmbedded(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	e := model.MemoryEpisode{BudgetID: h.budget, UserID: h.me, Kind: model.MemoryEpisodePurchase, Key: "k",
		Summary: "Shop: lamp", HappenedOn: date("2026-11-03"), DatedBy: model.MemoryDatedByPayment}
	require.Equal(t, "3 November 2026. Shop: lamp", e.Text())
	_, err := h.SaveEpisode(ctx, e)
	require.NoError(t, err)
	h.embedder.err = context.DeadlineExceeded
	e.HappenedOn, e.DatedBy = date("2026-10-09"), model.MemoryDatedByReceipt
	_, err = h.SaveEpisode(ctx, e)
	require.NoError(t, err)
	missing, err := h.Store.Unembedded(ctx, h.budget, "test", 10)
	require.NoError(t, err)
	require.Len(t, missing, 1)
	require.Equal(t, e.Text(), missing[0].Text, "Postgres and Go write the same text")

	h.embedder.err = nil
	n, err := h.FillVectors(ctx, h.budget, 10)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	missing, err = h.Store.Unembedded(ctx, h.budget, "test", 10)
	require.NoError(t, err)
	require.Empty(t, missing)
	got, err := h.Episodes(ctx, model.MemoryEpisodeSearch{BudgetID: h.budget, UserID: h.me})
	require.NoError(t, err)
	require.Equal(t, e.HappenedOn, got[0].HappenedOn)
	require.Equal(t, model.MemoryDatedByReceipt, got[0].DatedBy)

	_, err = h.SaveEpisode(ctx, model.MemoryEpisode{BudgetID: h.budget, UserID: h.me, Key: "x", Summary: "undated"})
	require.Error(t, err)
}

// payment is one payment and what was read off its receipt.
type payment struct {
	read *model.ReceiptRead
	txn  *model.Transaction
}

func (p *payment) Get(context.Context, uuid.UUID, uuid.UUID) (*model.ReceiptRead, error) {
	return p.read, nil
}

func (p *payment) GetById(context.Context, uuid.UUID, uuid.UUID) (*model.Transaction, error) {
	if p.txn == nil {
		return nil, repository.ErrNotFound
	}
	return p.txn, nil
}

func TestRememberFollowsThePayment(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	id := uuid.New()
	item := func(what string, amount float64, to uuid.UUID) model.ReceiptItem {
		return model.ReceiptItem{Name: "ACME " + what, What: what, Amount: amount, SuggestedID: &to, CategoryID: &to}
	}
	p := &payment{
		txn: &model.Transaction{ID: id, Date: "2026-12-22", Amount: -100, CategoryID: &h.purchases, Status: model.TransactionStatusApproved},
		read: &model.ReceiptRead{RequestedBy: h.me, DocumentIDs: []uuid.UUID{uuid.New()}, Receipt: &model.Receipt{
			Shop: "Acme", Date: "2026-12-20", Total: 100,
			Items: []model.ReceiptItem{item("treadmill", 60, h.purchases), item("lamp", 40, h.homeware)},
		}},
	}
	r := Receipts{Memory: h.Service, Reads: p, Transactions: p}
	remember := func() []model.MemoryEpisode {
		t.Helper()
		require.NoError(t, r.Remember(ctx, h.budget, id))
		got, err := h.Episodes(ctx, model.MemoryEpisodeSearch{BudgetID: h.budget, UserID: h.me})
		require.NoError(t, err)
		return got
	}
	items := p.read.Receipt.Items

	// Read, not used: it happened, and nobody has said anything about it.
	got := remember()
	require.Len(t, got, 1)
	require.Equal(t, "Acme: treadmill (ACME treadmill), lamp (ACME lamp)", got[0].Summary)
	require.Equal(t, date("2026-12-20"), got[0].HappenedOn)
	require.Equal(t, model.MemoryDatedByReceipt, got[0].DatedBy)
	require.Len(t, got[0].Facts, 2)
	require.Empty(t, h.learned(t, h.me))

	// Moving an item teaches at once, whoever does it. The other is accepted
	// only once the split is used and the payment approved.
	items[0].CategoryID, items[0].ChosenBy = &h.health, &h.partner
	remember()
	require.Equal(t, []string{"treadmill > Health"}, h.learned(t, h.me))
	p.txn.CategoryParts = model.CategoryParts{{CategoryID: h.homeware, Amount: -40}, {CategoryID: h.health, Amount: -60}}
	p.txn.Status = model.TransactionStatusUnapproved
	remember()
	require.Len(t, h.learned(t, h.me), 1)
	p.txn.Status = model.TransactionStatusApproved
	p.read.Receipt.Currency = "USD"
	remember()
	require.Equal(t, []string{"treadmill > Health"}, h.learned(t, h.me), "another currency cannot confirm the suggested split")
	p.read.Receipt.Currency = ""
	remember()
	require.ElementsMatch(t, []string{"treadmill > Health", "lamp > Home"}, h.learned(t, h.me))

	// Reading it again unsays nothing, before or after it is done.
	done := p.read.Receipt
	p.read.Receipt = nil
	remember()
	require.Len(t, h.learned(t, h.me), 2)
	p.read.Receipt = &model.Receipt{Shop: "Acme", Date: "2025-02-20", Total: 100, Items: []model.ReceiptItem{item("treadmill", 100, h.health)}}
	got = remember()
	require.Len(t, h.learned(t, h.me), 2)
	require.Equal(t, date("2026-12-22"), got[0].HappenedOn, "a year too old to be right")
	require.Equal(t, model.MemoryDatedByPayment, got[0].DatedBy)
	p.read.Receipt = done
	remember()

	// Gone with the payment, back with it, and gone with the document.
	txn, read := p.txn, p.read
	p.txn = nil
	require.Empty(t, remember())
	require.Empty(t, h.learned(t, h.me))
	p.txn = txn
	require.Len(t, remember(), 1)
	require.Len(t, h.learned(t, h.me), 2)
	p.txn.Status = model.TransactionStatusRejected
	require.Empty(t, remember())
	p.txn.Status = model.TransactionStatusApproved
	require.Len(t, remember(), 1)
	p.read = nil
	require.Empty(t, remember())
	p.read = read

	// One read before items had plain names is remembered by the printed ones.
	items[0].What, items[1].What = "", ""
	got = remember()
	require.Equal(t, "Acme: ACME treadmill, ACME lamp", got[0].Summary)
	items[0].Name, items[1].Name = "", " "
	require.Empty(t, remember())
}

func TestFilingLikeBefore(t *testing.T) {
	h := newHome(t)
	ctx := context.Background()
	h.answer(t, h.me, h.episode(t, h.me, "one"), Answer{uuid.Nil, "treadmill", &h.purchases, h.health}, Answer{uuid.Nil, "charger", &h.purchases, h.purchases})
	h.answer(t, h.me, h.episode(t, h.me, "two"), Answer{uuid.Nil, "lamp", &h.purchases, h.homeware})
	h.answer(t, h.partner, h.episode(t, h.partner, "theirs"), Answer{uuid.Nil, "lamp", &h.homeware, h.purchases})
	r := Receipts{Memory: h.Service}
	categories := []model.CategorySimplified{{ID: h.purchases}, {ID: h.homeware}, {ID: h.health}}
	in := model.Receipt{}
	for _, what := range []string{"Treadmills", "lamp", "yoga mat", "wall hooks", "gift card", ""} {
		in.Items = append(in.Items, model.ReceiptItem{Name: "X", What: what, CategoryID: &h.purchases})
	}
	like := func(past []ports.PastAnswer, thing string) *ports.PastAnswer {
		for i := range past {
			if past[i].Thing == thing {
				return &past[i]
			}
		}
		t.Fatalf("%s wasn't shown", thing)
		return nil
	}
	out, err := r.File(ctx, h.budget, in, categories, func(_ context.Context, items []model.ReceiptItem, past []ports.PastAnswer) ([]ports.ReceiptPick, error) {
		require.Len(t, items, 3, "what is known exactly isn't asked, nor what has no plain name")
		mill := like(past, "treadmill")
		require.Equal(t, h.purchases, *mill.From)
		require.False(t, mill.Disputed)
		require.True(t, like(past, "lamp").Disputed)
		return []ports.ReceiptPick{
			{CategoryID: &h.health, Like: mill},
			{CategoryID: &h.homeware, Like: like(past, "lamp")}, // it picked a side
			{},
		}, nil
	})
	require.NoError(t, err)
	category := func(i int) *uuid.UUID { return out.Items[i].CategoryID }
	require.Equal(t, h.health, *category(0), "the same thing, without asking a model")
	require.Nil(t, category(1), "people disagree about this one")
	require.True(t, out.Items[1].Ask)
	require.Equal(t, h.health, *category(2))
	require.Nil(t, category(3), "and so about things like it")
	require.True(t, out.Items[3].Ask)
	require.Equal(t, h.purchases, *category(4), "the first pick stands when nothing better is known")
	require.Equal(t, h.purchases, *category(5))
	require.False(t, in.Items[1].Ask, "the receipt passed in isn't changed")

	// A category that is no longer offered isn't used.
	out, err = r.File(ctx, h.budget, model.Receipt{Items: in.Items[:1]}, categories[:1], func(_ context.Context, items []model.ReceiptItem, _ []ports.PastAnswer) ([]ports.ReceiptPick, error) {
		return make([]ports.ReceiptPick, len(items)), nil
	})
	require.NoError(t, err)
	require.Equal(t, h.purchases, *out.Items[0].CategoryID)
}

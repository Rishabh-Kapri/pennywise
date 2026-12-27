package memory

import (
	"context"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestConcludeMerchant(t *testing.T) {
	const (
		shopping = "shopping"
		gifts    = "gifts"
		food     = "food"
	)
	ids := map[string]uuid.UUID{shopping: uuid.New(), gifts: uuid.New(), food: uuid.New()}
	names := map[uuid.UUID]string{}
	for name, id := range ids {
		names[id] = name
	}
	me, partner, payee := uuid.New(), uuid.New(), uuid.New()
	type said struct {
		who     uuid.UUID
		where   string
		applies model.MemoryApplies
	}
	i := func(where string) said { return said{me, where, ""} }
	for name, c := range map[string]struct {
		oldestFirst []said
		want        []string // "" is a merchant that depends
	}{
		"one answer is enough":           {[]said{i(shopping)}, []string{shopping}},
		"one odd answer leaves it open":  {[]said{i(shopping), i(shopping), i(gifts)}, []string{gifts, shopping}},
		"back to the usual settles it":   {[]said{i(shopping), i(shopping), i(gifts), i(shopping)}, []string{shopping}},
		"twice in a row is a change":     {[]said{i(shopping), i(shopping), i(gifts), i(gifts)}, []string{gifts}},
		"just this once changes nothing": {[]said{i(shopping), {me, gifts, model.MemoryOnce}}, []string{shopping}},
		"only an exception is no answer": {[]said{{me, gifts, model.MemoryOnce}}, nil},
		"from now on is at once":         {[]said{i(shopping), i(shopping), {me, gifts, model.MemoryAlways}}, []string{gifts}},
		"an odd one after from now on":   {[]said{i(shopping), {me, gifts, model.MemoryAlways}, i(food)}, []string{food, gifts}},
		"it depends":                     {[]said{i(shopping), {me, gifts, model.MemoryDepends}}, []string{""}},
		"it still depends later":         {[]said{{me, gifts, model.MemoryDepends}, i(food), i(food), i(food)}, []string{""}},
		"from now on ends it depends":    {[]said{{me, gifts, model.MemoryDepends}, {me, food, model.MemoryAlways}}, []string{food}},
		"two people disagree":            {[]said{i(shopping), i(shopping), {partner, gifts, ""}, {partner, gifts, ""}}, []string{gifts, shopping}},
		"two people agree":               {[]said{i(shopping), {partner, shopping, ""}}, []string{shopping}},
	} {
		var newest []model.MemoryFeedback
		for _, s := range c.oldestFirst {
			id := ids[s.where]
			newest = append([]model.MemoryFeedback{{ID: uuid.New(), UserID: s.who, Kind: model.MemoryMerchant, Subject: "AMAZON",
				PayeeID: &payee, CategoryID: &id, Applies: s.applies}}, newest...)
		}
		var got []string
		for _, n := range concludeMerchant(newest) {
			got = append(got, names[category(n.CategoryID)])
		}
		require.Equal(t, c.want, got, name)
	}
}

// till adds payments at merchants to a home.
type till struct {
	home
	m            Merchants
	amazon, card uuid.UUID
}

func newTill(t *testing.T) till {
	h := newHome(t)
	x := till{home: h, m: Merchants{h.Service}, amazon: uuid.New(), card: uuid.New()}
	h.exec(t, `INSERT INTO payees(id,budget_id,name) VALUES($1,$2,'Amazon')`, x.amazon, h.budget)
	h.exec(t, `INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Card','checking')`, x.card, h.budget)
	return x
}

const amazonKey = "CARD | AMAZON"

func (x till) pay(t *testing.T, day, status string, category uuid.UUID, guess *uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	x.exec(t, `INSERT INTO transactions(id,budget_id,payee_id,category_id,amount,date,status,account_id) VALUES($1,$2,$3,$4,-500,$5,$6,$7)`,
		id, x.budget, x.amazon, category, day, status, x.card)
	x.exec(t, `INSERT INTO transaction_sources(budget_id,transaction_id,kind,raw_text,channel,merchant) VALUES($1,$2,'EMAIL','x','CARD','AMAZON')`, x.budget, id)
	if guess != nil {
		x.exec(t, `INSERT INTO cipher_predictions(budget_id,transaction_id,source,predicted_payee_id,predicted_category_id) VALUES($1,$2,'LLM',$3,$4)`,
			x.budget, id, x.amazon, *guess)
	}
	return id
}

func (x till) match(t *testing.T) string {
	t.Helper()
	m, err := x.m.Match(context.Background(), x.budget, amazonKey)
	require.NoError(t, err)
	if m.Place == nil {
		return map[bool]string{true: "open", false: "unknown"}[m.Known]
	}
	require.Equal(t, "Amazon", m.Place.PayeeName)
	return m.Place.CategoryName
}

func TestAMerchantFollowsItsPayments(t *testing.T) {
	x := newTill(t)
	ctx := context.Background()
	remember := func(ids ...uuid.UUID) {
		t.Helper()
		require.NoError(t, x.m.Remember(ctx, x.budget, ids))
	}
	require.Equal(t, "unknown", x.match(t))
	waiting := x.pay(t, "2026-01-01", "UNAPPROVED", x.health, &x.health)
	remember(waiting)
	require.Equal(t, "unknown", x.match(t), "a guess nobody confirmed teaches nothing")

	first := x.pay(t, "2026-01-02", "APPROVED", x.purchases, &x.purchases)
	remember(first)
	remember(first)
	require.Equal(t, "Purchases", x.match(t))

	odd := x.pay(t, "2026-01-03", "APPROVED", x.homeware, &x.purchases)
	q, err := x.m.Question(ctx, x.budget, x.me, odd)
	require.NoError(t, err)
	require.Equal(t, &Question{Payee: "Amazon", Usual: "Purchases", Chosen: "Home Purchases"}, q)
	remember(odd)
	require.Equal(t, "open", x.match(t))
	learned, err := x.Learned(ctx, x.budget, x.me)
	require.NoError(t, err)
	require.Len(t, learned, 1)
	require.Equal(t, []string{"Amazon", "AMAZON"}, []string{learned[0].Name, learned[0].Merchant})
	require.Equal(t, LearnedOpen, learned[0].State)
	require.Len(t, learned[0].Places, 2)
	q, err = x.m.Question(ctx, x.budget, x.partner, odd)
	require.NoError(t, err)
	require.Nil(t, q, "only their own habits surprise them")

	past, err := x.Store.Past(ctx, x.budget, amazonKey, 8)
	require.NoError(t, err)
	require.Len(t, past, 2)
	require.Equal(t, "Home Purchases", past[0].CategoryName)
	require.Equal(t, -500.0, past[0].Amount)

	require.Error(t, x.m.Say(ctx, x.budget, x.me, odd, "sometimes"))
	require.Error(t, x.m.Say(ctx, x.budget, x.partner, odd, model.MemoryOnce))
	require.NoError(t, x.m.Say(ctx, x.budget, x.me, odd, model.MemoryOnce))
	require.Equal(t, "Purchases", x.match(t))
	q, err = x.m.Question(ctx, x.budget, x.me, odd)
	require.NoError(t, err)
	require.Nil(t, q, "already answered")
	remember(odd)
	require.Equal(t, "Purchases", x.match(t), "the answer stays while the payment does")

	// Refiling asks afresh; a split or deleted payment says nothing.
	x.exec(t, `UPDATE transactions SET category_id=$2 WHERE id=$1`, odd, x.health)
	remember(odd)
	require.Equal(t, "open", x.match(t))
	x.exec(t, `UPDATE transactions SET deleted=true WHERE id=$1`, odd)
	remember(odd)
	require.Equal(t, "Purchases", x.match(t))

	// Before its job has run.
	now := x.pay(t, "2026-01-05", "MANUAL", x.homeware, nil)
	require.NoError(t, x.m.Say(ctx, x.budget, x.me, now, model.MemoryDepends))
	require.Equal(t, "open", x.match(t))
	learned, err = x.Learned(ctx, x.budget, x.me)
	require.NoError(t, err)
	require.Equal(t, LearnedDepends, learned[0].State)
	require.Empty(t, learned[0].Places)

	require.NoError(t, x.m.Correct(ctx, x.budget, x.me, learned[0].ID, &x.health))
	require.Equal(t, "Health", x.match(t))
	x.exec(t, `UPDATE categories SET hidden=true WHERE id=$1`, x.health)
	require.Equal(t, "open", x.match(t), "nothing can be filed under a hidden category")
	x.exec(t, `UPDATE categories SET hidden=false WHERE id=$1`, x.health)

	learned, err = x.Learned(ctx, x.budget, x.me)
	require.NoError(t, err)
	require.NoError(t, x.m.Correct(ctx, x.budget, x.me, learned[0].ID, nil))
	require.Equal(t, "open", x.match(t))
	learned, err = x.Learned(ctx, x.budget, x.me)
	require.NoError(t, err)
	require.NoError(t, x.Forget(ctx, x.budget, x.me, learned[0].ID))
	learned, err = x.Learned(ctx, x.budget, x.me)
	require.NoError(t, err)
	require.Empty(t, learned)
	require.Equal(t, "open", x.match(t), "known, so no old alias answers for it")
	require.ErrorIs(t, x.Forget(ctx, x.budget, x.me, uuid.New()), repository.ErrNotFound)
}

func TestBackfill(t *testing.T) {
	x := newTill(t)
	ctx := context.Background()
	x.pay(t, "2025-01-01", "APPROVED", x.purchases, &x.purchases)
	x.pay(t, "2025-02-01", "APPROVED", x.purchases, &x.health)
	x.pay(t, "2025-03-01", "MANUAL", x.homeware, nil) // the one odd one
	x.pay(t, "2025-04-01", "APPROVED", x.purchases, &x.purchases)
	split := x.pay(t, "2025-05-01", "APPROVED", x.homeware, nil)
	x.exec(t, `UPDATE transactions SET category_parts=jsonb_build_array(jsonb_build_object('categoryId',category_id,'amount',-200),jsonb_build_object('categoryId',$2::uuid,'amount',-300)) WHERE id=$1`, split, x.health)
	x.pay(t, "2025-06-01", "REJECTED", x.homeware, nil)
	// Only a statement names this one, with the bank's own line.
	tax := x.pay(t, "2025-06-02", "MANUAL", x.health, nil)
	x.exec(t, `UPDATE transaction_sources SET kind='STATEMENT_LINE',merchant='IGST-REF 0001' WHERE transaction_id=$1`, tax)
	// The partner made this one, says its history.
	theirs := x.pay(t, "2025-07-01", "APPROVED", x.purchases, nil)
	op := uuid.New()
	x.exec(t, `INSERT INTO audit_operations(id,budget_id,operation_type,actor_type,actor_user_id,source) VALUES($1,$2,'UPDATE_STATUS','USER',$3,'APP')`, op, x.budget, x.partner)
	x.exec(t, `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes) VALUES($1,$2,'transactions',$3,1,'UPDATE','{"status":{}}')`, x.budget, op, theirs)

	want := Catchup{Payments: 5, Merchants: 1, Accepted: 2, Corrected: 1, Stated: 2, Once: 1, Settled: 1}
	got, err := x.m.Backfill(ctx, x.budget, true)
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Equal(t, "unknown", x.match(t), "a dry run saves nothing")

	// Something was learned before the backfill ran.
	live := x.pay(t, "2024-01-01", "APPROVED", x.purchases, nil)
	require.NoError(t, x.m.Remember(ctx, x.budget, []uuid.UUID{live}))
	got, err = x.m.Backfill(ctx, x.budget, false)
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Equal(t, "Purchases", x.match(t))
	require.NoError(t, x.m.Remember(ctx, x.budget, []uuid.UUID{tax}))
	taught, err := x.Store.PaymentFeedback(ctx, x.budget, []uuid.UUID{tax})
	require.NoError(t, err)
	require.Empty(t, taught, "a statement line teaches nothing, now or later")
	feedback, err := x.Store.FeedbackAbout(ctx, x.budget, aboutMerchant(amazonKey))
	require.NoError(t, err)
	require.Len(t, feedback, 6)
	require.Equal(t, live, *feedback[0].TransactionID, "answered today, though the payment is the oldest")
	require.Equal(t, x.partner, feedback[1].UserID)
	require.Equal(t, "2025-07-01", feedback[1].CreatedAt.UTC().Format(time.DateOnly))

	learned, err := x.Learned(ctx, x.budget, x.me)
	require.NoError(t, err)
	require.Equal(t, 5, learned[0].Places[0].Answers, "the exception isn't one of them")
	require.NoError(t, x.Forget(ctx, x.budget, x.me, learned[0].ID))
	got, err = x.m.Backfill(ctx, x.budget, false)
	require.NoError(t, err)
	require.Equal(t, Catchup{}, got, "what was forgotten stays so")
}

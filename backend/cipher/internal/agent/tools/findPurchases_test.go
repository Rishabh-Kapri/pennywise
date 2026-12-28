package tools

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type purchases struct {
	asked sharedModel.MemoryEpisodeSearch
	found []sharedModel.MemoryEpisode
}

func (p *purchases) Episodes(_ context.Context, q sharedModel.MemoryEpisodeSearch) ([]sharedModel.MemoryEpisode, error) {
	p.asked = q
	return p.found, nil
}

func TestFindPurchases(t *testing.T) {
	budget, user := uuid.New(), uuid.New()
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), budget), user)
	p := &purchases{found: []sharedModel.MemoryEpisode{{Summary: "Acme: treadmill", HappenedOn: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC), DatedBy: sharedModel.MemoryDatedByReceipt}}}
	tool := NewFindPurchasesTool(p, time.FixedZone("IST", 5*3600+1800)).(FindPurchasesTool)
	tool.now = func() time.Time { return time.Date(2026, 12, 26, 20, 0, 0, 0, time.UTC) } // the 27th in India
	run := func(args string) (findPurchasesResult, error) {
		var out findPurchasesResult
		res, err := tool.Execute(ctx, sharedModel.ToolCall{Arguments: json.RawMessage(args)})
		if err == nil {
			err = json.Unmarshal([]byte(res.Content[0].Text), &out)
		}
		return out, err
	}

	got, err := run(`{"item":"running machine"}`)
	require.NoError(t, err)
	require.Equal(t, []purchaseRow{{Date: "3 November 2026", DaysAgo: 54, DateFrom: "receipt", Bought: "Acme: treadmill"}}, got.Purchases)
	require.Equal(t, sharedModel.MemoryEpisodeSearch{BudgetID: budget, UserID: user, Text: "running machine", Limit: 8}, p.asked)

	got, err = run(`{"period":"last_week","order":"newest","limit":500}`)
	require.NoError(t, err)
	require.Equal(t, []string{"2026-12-14", "2026-12-20"}, []string{got.From, got.To})
	require.Equal(t, sharedModel.MemoryOrderNewest, p.asked.Order)
	require.Equal(t, 30, p.asked.Limit)
	require.Contains(t, got.Note, "Only these days were searched")
	got, err = run(`{"item":"tiffin box","order":"newest","limit":1}`)
	require.NoError(t, err)
	require.Equal(t, 8, p.asked.Limit, "the best match alone needn't be the newest")
	require.Empty(t, got.Note)
	got, err = run(`{"from":"2026-10-05"}`)
	require.NoError(t, err)
	require.Equal(t, "2026-10-05", got.From)
	require.Nil(t, p.asked.To)

	p.found = nil
	got, err = run(`{}`)
	require.NoError(t, err)
	require.Contains(t, got.Note, "without adding a receipt")
	for _, bad := range []string{`{"period":"fortnight"}`, `{"from":"5 Oct"}`, `{"from":"2026-10-05","to":"2026-10-01"}`, `{"period":"today","to":"2026-10-01"}`, `{"order":"random"}`, `{"shop":"x"}`} {
		_, err := run(bad)
		require.Error(t, err, bad)
	}
	_, err = tool.Execute(utils.WithBudgetID(context.Background(), budget), sharedModel.ToolCall{})
	require.Error(t, err, "purchases belong to a person")
}

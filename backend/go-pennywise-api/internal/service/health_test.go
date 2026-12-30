package service

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

func TestHealth(t *testing.T) {
	months := []monthMoney{}
	for i := range 25 {
		m := monthMoney{Income: 100000, Spending: 60000, Debt: 20000, NetWorth: float64(i) * 1000, Known: i >= 2}
		m.Month, m.Fixed, m.Cash, m.Cards, m.Fund = addMonthsToKey("2024-06", i), 10000, 50000, -5000, float64(i)*1000
		months = append(months, m)
	}
	months[24].Income = 0   // salary hasn't come yet this month
	months[24].Fund = 90000 // with a deposit dated later this month
	by := func(h model.Health) map[string]model.HealthIndicator {
		out := map[string]model.HealthIndicator{}
		for _, i := range h.Indicators {
			out[i.Key] = i
		}
		return out
	}
	goals := model.Goals{Goals: []model.GoalProgress{
		{PlanGoal: model.PlanGoal{Name: "Safety", Kind: "emergency"}, Saved: 24000, Baseline: 10000, OnTrack: true},
		{PlanGoal: model.PlanGoal{Name: "Trip", Kind: "spend"}},
	}}
	h := assembleHealth(months, goals)
	require.Len(t, h.Indicators, 7)
	got := by(h)
	want := map[string]float64{"savings": 20, "emergency": 2.4, "debt": 20, "fixed": 30, "cash": 45000, "networth": 12000, "goals": 1}
	for key, v := range want {
		require.NotNil(t, got[key].Value, key)
		require.Equal(t, v, *got[key].Value, key)
	}
	require.Equal(t, "2026-05", got["savings"].Trend[len(got["savings"].Trend)-1].Month, "an unfinished month has no share")
	require.Equal(t, 300000., got["savings"].Inputs[0].Amount)
	require.Nil(t, got["networth"].Trend[0].Value, "nothing was recorded a year before")
	require.NotNil(t, got["networth"].Trend[2].Value)

	fund := got["emergency"].Trend
	require.Equal(t, []float64{2.3, 2.4}, []float64{*fund[len(fund)-2].Value, *fund[len(fund)-1].Value}, "this month's point is today's")

	empty := by(assembleHealth([]monthMoney{{HealthMonth: model.HealthMonth{Month: "2026-06"}}}, model.Goals{}))
	for key, i := range empty {
		require.Nil(t, i.Value, key)
		require.NotEmpty(t, i.Note, key)
	}
}

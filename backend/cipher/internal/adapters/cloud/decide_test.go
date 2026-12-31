package cloud

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

type toldDecider struct{ rebuilt, asked bool }

func (d *toldDecider) AskJSON(ctx context.Context, _, _ string, _ json.RawMessage) (string, error) {
	d.rebuilt, d.asked = privacy.Rebuilt(ctx), true
	return "", nil
}
func (*toldDecider) Hide(texts []string) ([]string, func(string) string) {
	return texts, func(a string) string { return a }
}
func (*toldDecider) CategoryText(text string) string { return text }

func TestACloudDeciderSeesBlanks(t *testing.T) {
	next := &toldDecider{}
	d := Decider{Next: next}
	texts := []string{
		"CORNER BISTRO", "", "trip to japan 10/12 to 22/12 2026", "Rs 842.00 paid to CORNER BISTRO on 15-12-26 from 702 Neel Kunj", "japan", "asha", "payment due", "neel kunj 702",
	}
	shown, restore := d.Hide(texts)
	require.Len(t, shown, len(texts))
	all := strings.ToLower(strings.Join(shown, " | "))
	for _, secret := range []string{"corner", "bistro", "japan", "neel", "kunj", "702", "asha"} {
		require.NotContains(t, all, secret)
	}
	require.Empty(t, shown[1])
	require.Equal(t, "payment due", shown[6])
	require.Contains(t, shown[3], "842.00")
	require.Regexp(t, `^\[name \d+\]$`, shown[0])
	require.Contains(t, shown[3], shown[0], "the same words have the same blank")
	require.Equal(t, "CORNER BISTRO during the trip", restore(shown[0]+" during the trip"))

	_, _ = d.AskJSON(context.Background(), "s", "u", nil)
	require.True(t, next.rebuilt)

	open, _ := d.ForMadeUp().Hide(texts)
	require.Equal(t, texts, open)
	require.Equal(t, "", d.CategoryText("Neel Kunj"))
	require.Equal(t, "Neel Kunj", d.ForMadeUp().CategoryText("Neel Kunj"))
}

func TestATextLikeTheSeparatorHidesEverything(t *testing.T) {
	shown, _ := Decider{Next: &toldDecider{}}.Hide([]string{"a per per per b", "japan"})
	require.Equal(t, []string{"", ""}, shown)
}

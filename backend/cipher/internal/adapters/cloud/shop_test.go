package cloud

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

func TestHold(t *testing.T) {
	const card, upi = "Rs. 640.00 spent on Saffron Bank Card 1234 at %", "Sent Rs.640.00\nFrom Saffron Bank A/C *7788\nTo %\nOn 21/12/26\nUPI Ref 612345678901"
	for _, tt := range []struct {
		message, shop string
		sent          bool
	}{
		{card, "TULIP FOODS", true},
		{card, "ZEPTO", true},
		{card, "Asha Verma", true}, // a card can't pay a person
		{upi, "BOOK WORLD", true},
		{upi, "Tulip Foods", true},
		{"Rs. 640.00 debited from A/C XX7788 towards % with UMRN EXMP1234567890", "TULIP MUTUAL FUND", true},
		{upi, "ASHA VERMA", false},
		{upi, "asha verma", false},
		{upi, "Mr. Asha R. Verma", false},
		{"IMPS of Rs. 640.00 to % done", "ASHA VERMA", false},
		{"NEFT Rs. 640.00 to % on card 1234", "ASHA VERMA", false},
		{card, "NEEL KUNJ ROAD", false},
		{card, "Flat Marigold", false},
		{card, "Shop 12", false},
		{card, "asha.v@okbank", false},
		{card, "Tulip Foods, Lotus Nagar", false},
		{card, "", false},
	} {
		text := ""
		for _, c := range tt.message {
			if c == '%' {
				text += tt.shop
			} else {
				text += string(c)
			}
		}
		why := rebuild(text).hold(tt.shop)
		require.Equal(t, tt.sent, why == "", "%q in %q: %s", tt.shop, text, why)
	}

	r := rebuild("Rs. 640.00 spent on card 1234 at TULIP FOODS. Delivery for Marigold Kulkarni")
	require.NotEmpty(t, r.hold("Marigold Kulkarni"), "a name that isn't where the shop stands")
	require.NotEmpty(t, r.hold("Quickmart"), "a name the message doesn't have")
}

func TestFindOnlyReturnsRebuiltText(t *testing.T) {
	r := rebuild("Rs. 640.00 spent on Saffron Bank Card 1234 at TULIP FOODS LTD/123456 by asha.v@okbank")
	for value, want := range map[string]string{
		"": "", "TULIP FOODS": "[name 2]", "tulip foods ltd": "[name 2]", "Saffron Bank": "[name 1] Bank", "asha.v@okbank": "[name 3]",
	} {
		got, ok := r.find(value)
		require.True(t, ok, value)
		require.Equal(t, want, got, value)
	}
	_, ok := r.find("Marigold")
	require.False(t, ok)
	require.Equal(t, "TULIP FOODS LTD", r.name("[name 2]"))
	require.Empty(t, r.restore("[name 99]"))
	require.Equal(t, "asha.v@okbank", r.vpa())
}

func TestSafeCategory(t *testing.T) {
	for name, want := range map[string]string{
		"🏠 Rent (Marigold Road flat)": "Rent",
		"Travel - ST":                 "Travel - ST",
		"✈️ Travel - LT":              "Travel - LT",
		"Gifts for Asha, Ravi":        "Gifts for",
		"Bills/Subscriptions & Fees":  "Bills/Subscriptions & Fees",
		"Things (Marigold, Gym)":      "(Gym)",
		"Marigold":                    "",
		"Aaji 9876543210":             "",
		"Dining Out/Entertainment":    "Dining Out/Entertainment",
	} {
		require.Equal(t, want, privacy.SafeCategory(name), name)
	}
}

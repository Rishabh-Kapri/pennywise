package figures

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnsupported(t *testing.T) {
	given := []string{
		"How much did I spend? My rent is Rs 25,000",
		`{"period":{"start":"2026-12-01","end":"2026-12-30"},"rows":[["Groceries",-12034.5,18],["Dining Out",-4200,7]],"total":-16234.5,"note":"lent ₹1.5 lakh"}`,
	}
	for name, c := range map[string]struct {
		answer string
		want   []string
	}{
		"as given":             {"Groceries took ₹12,034.50 and dining out ₹4,200.", nil},
		"to the rupee":         {"Groceries took ₹12,035, or ₹12,034.", nil},
		"rounded to thousands": {"Groceries took ₹12,000.", nil},
		"in thousands":         {"Groceries took ₹12k.", nil},
		"in lakhs":             {"You lent ₹1.5 lakh, which is ₹1,50,000.", nil},
		"about":                {"Groceries took about ₹12,300.", nil},
		"the user said it":     {"Your rent is ₹25,000.", nil},
		"a sum":                {"Food was ₹12,034.50 + ₹4,200 = ₹16,234.50.", nil},
		"a difference":         {"Groceries (₹12,034.50) beat dining out (₹4,200) by ₹7,834.50.", nil},
		"a share":              {"₹12,034.50 over three months is ₹4,011.50 a month.", nil},
		"nothing spent":        {"You spent ₹0 on travel.", nil},
		"no amounts":           {"You made 18 payments, 40% of them on groceries in 2026.", nil},
		"made up":              {"Groceries took ₹13,450.", []string{"₹13,450"}},
		"a wrong sum":          {"₹12,034.50 and ₹4,200 make ₹17,234.50.", []string{"₹17,234.50"}},
		"wrong decimals":       {"Dining out was ₹4,200.75.", []string{"₹4,200.75"}},
		"said twice":           {"Rs. 999 is a lot. Yes, Rs. 999.", []string{"Rs. 999"}},
		"part of a date":       {"You spent ₹2,026.", []string{"₹2,026"}},
		"suggested":            {"Dining out was ₹4,200, so try ₹3,500.", []string{"₹3,500"}},
		"in a table":           {"| Fuel | ₹2,310 |\n| Dining | **₹4,200** |", []string{"₹2,310"}},
	} {
		var g Given
		for _, text := range given {
			g.Add(text)
		}
		require.Equal(t, c.want, g.Unsupported(c.answer), name)
	}
}

func TestNothingGiven(t *testing.T) {
	var g Given
	require.Equal(t, []string{"₹5,000"}, g.Unsupported("You have ₹5,000 left."))
}

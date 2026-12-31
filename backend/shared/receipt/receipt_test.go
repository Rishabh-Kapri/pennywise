package receipt

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var food, home, health = uuid.New(), uuid.New(), uuid.New()

func item(name string, amount float64, category uuid.UUID) model.ReceiptItem {
	it := model.ReceiptItem{Name: name, Amount: amount}
	if category != uuid.Nil {
		it.CategoryID = &category
	}
	return it
}

func extra(name string, amount float64) model.ReceiptExtra {
	return model.ReceiptExtra{Name: name, Amount: amount}
}

func total(s model.ReceiptSuggestion) (sum int64) {
	for _, p := range s.Parts {
		sum += paise(p.Amount)
	}
	return sum
}

func TestSuggestSharesTheDiscount(t *testing.T) {
	s := Suggest(model.Receipt{Currency: "INR", Total: 900, Items: []model.ReceiptItem{
		item("atta", 300, food), item("pan", 500, home), item("milk", 200, food),
	}, Extras: []model.ReceiptExtra{extra("coupon", -100)}}, 900)
	require.Empty(t, s.Problem)
	require.Equal(t, -100.0, s.Shared)
	require.Len(t, s.Parts, 2)
	require.Equal(t, food, *s.Parts[0].CategoryID)
	require.Equal(t, 450.0, s.Parts[0].Amount)
	require.Len(t, s.Parts[0].Items, 2)
	require.Equal(t, 450.0, s.Parts[1].Amount)
}

// Thirds and paise must still come to what was paid.
func TestSuggestAlwaysComesToThePayment(t *testing.T) {
	s := Suggest(model.Receipt{Currency: "INR", Total: 100, Items: []model.ReceiptItem{
		item("a", 33.33, food), item("b", 33.33, home), item("c", 33.33, health),
	}}, 100.4)
	require.Empty(t, s.Problem)
	require.Equal(t, int64(10040), total(s))
}

func TestSuggestRequiresReviewForAmbiguousTax(t *testing.T) {
	s := Suggest(model.Receipt{Currency: "INR", Total: 5439, Items: []model.ReceiptItem{
		item("drill", 3200, home), item("bedsheet", 1400, home), item("book", 799, food),
	}, Extras: []model.ReceiptExtra{extra("shipping", 40), extra("tax", 560.9)}}, 5439)
	require.NotEmpty(t, s.Problem)
	require.Empty(t, s.Parts)
}

// Shops print what was saved again, under prices that already have it off.
func TestSuggestLeavesOutADiscountAlreadyInThePrices(t *testing.T) {
	r := model.Receipt{Currency: "INR", Total: 9037, Items: []model.ReceiptItem{
		item("shirt", 2099.75, home), item("trousers", 1874.75, home), item("jacket", 5062.25, food),
	}, Extras: []model.ReceiptExtra{extra("Total Discount", -3012.25), extra("Round Off", 0.25)}}
	s := Suggest(r, 9037)
	require.Empty(t, s.Problem)
	require.Equal(t, []int{0}, Included(r, 9037))
	require.Equal(t, int64(903700), total(s))
	require.Equal(t, 0.25, s.Shared)

	require.Contains(t, SuggestUnpaid(r).Problem, "₹3,012.25 less", "no payment confirms the total")
	require.Contains(t, Suggest(r, 6024.75).Problem, "less than the receipt's total", "the payment is another amount")

	r.Extras = append(r.Extras, extra("Member offer", -40))
	r.Total = 8997
	require.Equal(t, []int{0}, Included(r, 8997), "the offer was taken off the total")
	require.Equal(t, int64(899700), total(Suggest(r, 8997)))

	r.Total = 9037
	require.Equal(t, []int{0, 2}, Included(r, 9037), "both are in the prices")
	require.Empty(t, Suggest(r, 9037).Problem)

	r.Items = r.Items[1:]
	require.Nil(t, Included(r, 9037))
	require.NotEmpty(t, Suggest(r, 9037).Problem, "an item is missing")
}

// The subtotal read as the total: only the payment tells.
func TestSuggestTakesOffARealDiscount(t *testing.T) {
	r := model.Receipt{Total: 1000, Items: []model.ReceiptItem{item("pan", 1000, home)}, Extras: []model.ReceiptExtra{extra("coupon", -100)}}
	require.NotEmpty(t, SuggestUnpaid(r).Problem)
	require.NotEmpty(t, Suggest(r, 900).Problem)
	r.Total = 900
	require.Empty(t, Suggest(r, 900).Problem)
	require.Nil(t, Included(r, 900))
}

func TestSuggestKeepsItemsWithoutACategoryApart(t *testing.T) {
	s := Suggest(model.Receipt{Currency: "INR", Total: 150, Items: []model.ReceiptItem{
		item("milk", 50, food), item("voucher", 100, uuid.Nil), item("free sample", 0, home),
	}}, 150)
	require.Len(t, s.Parts, 2)
	require.Nil(t, s.Parts[1].CategoryID)
	require.Equal(t, 100.0, s.Parts[1].Amount)
}

func TestCurrency(t *testing.T) {
	r := model.Receipt{Total: 343, Items: []model.ReceiptItem{item("milk", 144, food), item("soap", 199, home)}}
	for _, currency := range []string{"", " ", "INR", "inr", "RS", "Rs.", "₹"} {
		r.Currency = currency
		s := Suggest(r, 343)
		require.Empty(t, s.Problem, "%q", currency)
		require.Len(t, s.Parts, 2, "%q", currency)
	}
	for _, currency := range []string{"USD", "$", "LKR"} {
		r.Currency = currency
		s := Suggest(r, 343)
		require.Contains(t, s.Problem, "couldn't be confirmed as INR", currency)
		require.Empty(t, s.Parts, currency)
	}
}

func TestSuggestNothingWhenItDoesNotAddUp(t *testing.T) {
	items := []model.ReceiptItem{item("milk", 144, food), item("soap", 199, home)}
	for name, test := range map[string]struct {
		receipt model.Receipt
		paid    float64
		want    string
	}{
		"nothing read": {model.Receipt{Currency: "INR", Total: 100}, 100, "No items were found. Check that the photo shows the whole receipt."},
		"no total":     {model.Receipt{Currency: "INR", Items: items}, 343, "The receipt's total couldn't be read."},
		"item misread": {model.Receipt{Currency: "INR", Items: items, Total: 1343}, 1343,
			"The items read come to ₹1,000 less than the receipt's total of ₹1,343, so one may be wrong or missing."},
		"another payment": {model.Receipt{Currency: "INR", Items: items, Total: 343}, 125343.5,
			"The receipt comes to ₹343, but this payment is ₹1,25,343.50."},
	} {
		s := Suggest(test.receipt, test.paid)
		require.Equal(t, test.want, s.Problem, name)
		require.Empty(t, s.Parts, name)
		require.Len(t, s.Items, len(test.receipt.Items), name)
	}
}

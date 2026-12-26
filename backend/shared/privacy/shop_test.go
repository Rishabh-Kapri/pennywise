package privacy

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLooksLikePerson(t *testing.T) {
	for _, tc := range []struct {
		merchant, vpa string
		want          bool
	}{
		{"SURESH KUMAR", "", true},
		{"Mr. Ramesh K", "", true},
		{"SURESH KUMAR", "q904237589@ybl", true},
		{"", "9876543210@ybl", true},
		{"Q904237589@YBL", "", true}, // a UPI source's merchant is its VPA
		{"SHARMA MEDICAL STORE", "", false},
		{"RELIANCE RETAIL LTD", "", false},
		{"SURESH KUMAR", "paytmqr281005@paytm", false},
		{"", "swiggy@icici", false},
		{"STORE 24", "", false},
		{"ONE TWO THREE FOUR FIVE", "", false},
		{"", "", false},
	} {
		require.Equal(t, tc.want, LooksLikePerson(tc.merchant, tc.vpa), "%q %q", tc.merchant, tc.vpa)
	}
}

func TestSurelyShop(t *testing.T) {
	for name, want := range map[string]bool{
		"Swiggy": true, "Blue Tokai Coffee": true, "SHARMA MEDICAL STORE": true, "Apollo Pharmacy": true, "Domino's": true,
		"Suresh": false, "Suresh Kumar": false, "Amma": false, "Landlord": false, "Doctor Mehta": false,
		"Rose Villa Store": false, "Shop 14": false, "someone@okaxis": false, "": false, "🙂": false,
	} {
		require.Equal(t, want, SurelyShop(name), name)
	}
}

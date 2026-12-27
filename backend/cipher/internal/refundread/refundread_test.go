package refundread

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestParse(t *testing.T) {
	for answer, want := range map[string]model.RefundRead{
		"```json\n" + `{"company":" Rail\nBook ","currency":"Rs.","refundAmount":1840.5,"reference":4400112233,"refundBy":"","withinDays":7,"workingDays":true,"storeCredit":false}` + "\n```": {
			Party: "Rail Book", Currency: "Rs.", Amount: 1840.5, Reference: "4400112233", Days: 7, Working: true},
		`{"company":"Shopkart","refundAmount":"1,299.00","reference":"OD-77/12","refundBy":"03/01/2027","withinDays":"","storeCredit":true}`: {
			Party: "Shopkart", Amount: 1299, Reference: "OD-77/12", DueDate: "2027-01-03", StoreCredit: true},
		`{"company":"","refundAmount":null,"reference":null,"withinDays":null}`: {},
	} {
		got, err := Parse([]byte(answer))
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	_, err := Parse([]byte("sorry"))
	require.Error(t, err)
}

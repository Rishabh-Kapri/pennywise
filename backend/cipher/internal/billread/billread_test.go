package billread

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestParse(t *testing.T) {
	for answer, want := range map[string]model.BillNotice{
		"```json\n" + `{"bank":"A Bank","company":" Zip\nnet ","connection":"02244556677_wifi","amountDue":942.82,"startDate":"","dueDate":"2027-01-03","autopay":true}` + "\n```": {
			Biller: "Zip net", Connection: "02244556677", Amount: 942.82, DueDate: "2027-01-03", Autopay: true},
		`{"company":"Streamly","connection":"XX1234","amountDue":"1,512.40","startDate":"27/12/2026","dueDate":""}`: {
			Biller: "Streamly", Amount: 1512.4, DueDate: "2026-12-27"},
		`{"company":"LIC","connection":"AB/12345","amountDue":null,"dueDate":"soon"}`: {Biller: "LIC", Connection: "ab12345"},
	} {
		got, err := Parse([]byte(answer))
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	_, err := Parse([]byte("sorry"))
	require.Error(t, err)
}

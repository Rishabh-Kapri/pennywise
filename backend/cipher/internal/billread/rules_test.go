package billread

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestFromText(t *testing.T) {
	for text, want := range map[string]model.BillNotice{
		"ZIPNET BROADBAND\nCustomer ID: 02244556677_wifi\nThis month 799.00\nTotal Amount Due   ₹ 942.82\nDue Date   03-Jan-2027\nAmount payable after due date ₹ 992.82": {
			Connection: "02244556677", Amount: 942.82, DueDate: "2027-01-03"},
		"Consumer No. 170012345678 Bill Amount Rs. 1,840 Pay by 05/01/2027. Amount due: Rs 1,840.00": {
			Connection: "170012345678", Amount: 1840, DueDate: "2027-01-05"},
		// Two different answers are no answer.
		"Amount due Rs 500.00\nTotal amount payable Rs 650.00\nDue date 03/01/2027\nLast date 09/01/2027": {},
		// Numbers with no sign of what they are.
		"Amount due 12 units":                       {},
		"Due date: see overleaf. Total due by 2027": {},
		"": {},
	} {
		require.Equal(t, want, FromText(text), text)
	}
}

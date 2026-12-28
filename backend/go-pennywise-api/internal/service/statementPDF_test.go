package service

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

func TestStmtMoney(t *testing.T) {
	cases := map[float64]string{
		0:         "Rs 0.00",
		999.5:     "Rs 999.50",
		1234:      "Rs 1,234.00",
		123456.78: "Rs 1,23,456.78",
		-12345678: "-Rs 1,23,45,678.00",
		0.005:     "Rs 0.01",
	}
	for in, want := range cases {
		if got := stmtMoney(in); got != want {
			t.Errorf("stmtMoney(%v) = %q, want %q", in, got, want)
		}
	}
	if got := stmtInt(-1500); got != "-1,500" {
		t.Errorf("stmtInt(-1500) = %q", got)
	}
}

func syntheticStatement(rows int) *model.StatementImport {
	f := func(v float64) *float64 { return &v }
	s := func(v string) *string { return &v }
	i := func(v int) *int { return &v }
	acc := uuid.New()
	section := model.StatementSection{
		AccountLabel:  "Example Bank Platinum Card",
		AccountNumber: "XXXX XXXX XXXX 4242",
		Kind:          model.StatementKindCard,
		PeriodStart:   s("2026-10-16"),
		PeriodEnd:     s("2026-11-15"),
		StatementDate: s("2026-11-15"),
		DueDate:       s("2026-12-05"),
		TotalDue:      f(48210.55),
		MinimumDue:    f(2410),
		CreditLimit:   f(300000),
		Rewards:       &model.StatementRewards{Earned: i(812), Closing: i(15230)},
		EMIPlans:      []model.StatementEMIPlan{{Description: "Laptop EMI", MonthlyAmount: f(6250), RemainingMonths: i(7), TenureMonths: i(12), Outstanding: f(43750)}},
		AccountID:     &acc,
	}
	for n := 0; n < rows; n++ {
		row := model.StatementRow{
			ID:          fmt.Sprintf("0-%d", n),
			Date:        fmt.Sprintf("2026-%02d-%02d", 10+(n+16)/31, 1+(n+15)%30),
			Description: fmt.Sprintf("UPI/SAMPLE MERCHANT %d/REF%06d — café ₹", n, n),
			Payee:       fmt.Sprintf("Sample Merchant %d", n),
			Amount:      float64(100+n*37) + 0.5,
			Direction:   model.StatementDebit,
		}
		if n%7 == 3 {
			row.Direction = model.StatementCredit
			row.Payee = "Payment received"
		}
		if n%5 == 0 {
			pts := n * 2
			row.RewardPoints = &pts
		}
		if n == 4 {
			row.ChargeKind = model.StatementChargeTax
		}
		if n == 6 {
			row.EMI = &model.StatementEMILine{Part: "instalment", Number: 5, Of: 12}
		}
		section.Rows = append(section.Rows, row)
	}
	return &model.StatementImport{
		ID:       uuid.New(),
		FileName: "sample-export.csv",
		Status:   model.StatementImportReady,
		Sections: []model.StatementSection{section},
	}
}

func TestBuildStatementPDF(t *testing.T) {
	imp := syntheticStatement(70)
	names := map[uuid.UUID]string{*imp.Sections[0].AccountID: "Platinum card"}
	data, err := buildStatementPDF(imp, names, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("not a PDF: %q", data[:8])
	}
	if out := os.Getenv("STATEMENT_PDF_OUT"); out != "" {
		_ = os.WriteFile(out, data, 0o600)
	}

	empty := &model.StatementImport{FileName: "empty.csv", Status: model.StatementImportReady}
	if _, err := buildStatementPDF(empty, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
}

package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// buildDemoEvidenceRows creates linked synthetic email, SMS and statement
// evidence for every ledger transaction. The statement lines deliberately
// include narration and a reference in addition to the matching date/amount.
// It returns COPY-ready rows for transaction_sources and statement_imports.
func buildDemoEvidenceRows(
	budgetID uuid.UUID,
	txnRows []seedTxnRow,
	payeeIDs, accountIDs map[string]uuid.UUID,
) ([][]any, [][]any, error) {
	payeeNames := make(map[uuid.UUID]string, len(payeeIDs))
	for name, id := range payeeIDs {
		payeeNames[id] = name
	}
	accountNames := make(map[uuid.UUID]string, len(accountIDs))
	for name, id := range accountIDs {
		accountNames[id] = name
	}

	type statementMonth struct {
		id       uuid.UUID
		sections map[uuid.UUID]*model.StatementSection
	}
	months := map[string]*statementMonth{}
	var sourceRows [][]any
	for _, txn := range txnRows {
		monthKey := txn.date[:7]
		month := months[monthKey]
		if month == nil {
			month = &statementMonth{id: uuid.New(), sections: map[uuid.UUID]*model.StatementSection{}}
			months[monthKey] = month
		}
		accountName := accountNames[txn.accountID]
		section := month.sections[txn.accountID]
		if section == nil {
			kind := "bank"
			if accountName == demoCreditCardAccount {
				kind = "card"
			}
			label := accountName
			number := map[string]string{demoCheckingAccount: "XXXX XXXX XXXX 4523", demoSavingsAccount: "XXXX XXXX XXXX 9034", demoCreditCardAccount: "XXXX XXXX XXXX 8811"}[accountName]
			start := monthKey + "-01"
			section = &model.StatementSection{AccountLabel: label, AccountNumber: number, Kind: kind, Currency: "INR", PeriodStart: &start, AccountID: &txn.accountID}
			month.sections[txn.accountID] = section
		}
		payee := payeeNames[txn.payeeID]
		merchant := strings.ToUpper(strings.TrimSpace(payee))
		channel, vpa := "UPI", strings.ToLower(strings.ReplaceAll(payee, " ", "."))+"@upi"
		if accountName == demoCreditCardAccount {
			channel, vpa = "CARD", ""
		}
		if payee == "Employer Inc." {
			channel, vpa = "NEFT", ""
		}
		if strings.HasPrefix(payee, "Transfer : ") {
			channel, vpa = "NEFT", ""
		}
		if payee == "Landlord" {
			channel, vpa = "UPI", "landlord@okaxis"
		}
		if payee == "Tata Power" {
			channel, vpa = "NACH", ""
		}
		date, err := time.Parse("2006-01-02", txn.date)
		if err != nil {
			return nil, nil, fmt.Errorf("demo evidence; invalid txn date %q: %w", txn.date, err)
		}
		// Keep a stable time and reference for all channels reporting the same payment.
		seed := sha256.Sum256([]byte(budgetID.String() + "|" + txn.id.String()))
		ref := hex.EncodeToString(seed[:8])
		occurredAt := date.Add(time.Duration(8+seed[0]%13)*time.Hour + time.Duration(seed[1]%60)*time.Minute)
		amount := math.Abs(txn.amount)
		direction := "DEBIT"
		statementDirection := model.StatementDebit
		if txn.amount > 0 {
			direction, statementDirection = "CREDIT", model.StatementCredit
		}
		accountHint := map[string]string{demoCheckingAccount: "4523", demoSavingsAccount: "9034", demoCreditCardAccount: "8811"}[accountName]
		dateText := date.Format("02 Jan 2006")
		email := fmt.Sprintf("Bank alert: INR %.2f %s at %s on %s. Ref %s. Account ending %s.", amount, strings.ToLower(direction), merchant, dateText, ref, accountHint)
		sms := fmt.Sprintf("INR %.2f %s %s on %s. Ref %s. A/c XX%s", amount, strings.ToLower(direction), merchant, dateText, ref, accountHint)
		narration := fmt.Sprintf("%s %s %s REF %s VALUE DT %s", merchant, channel, accountHint, ref, date.Format("02-01-2006"))
		for _, source := range []struct{ kind, raw string }{{"EMAIL", email}, {"SMS", sms}} {
			sourceRows = append(sourceRows, []any{uuid.New(), budgetID, txn.id, source.kind, source.raw, channel, merchant, vpa, ref, accountHint, direction, amount, "INR", txn.date, occurredAt, nil, nil, "PIPELINE"})
		}
		rowID := fmt.Sprintf("0-%d", len(section.Rows))
		section.Rows = append(section.Rows, model.StatementRow{ID: rowID, Date: txn.date, Time: occurredAt.Format("15:04"), Description: narration, RawDescription: narration, Payee: payee, Amount: amount, Direction: statementDirection, Reference: ref, Channel: channel, Merchant: merchant, VPA: vpa, ValueDate: txn.date})
		sourceRows = append(sourceRows, []any{uuid.New(), budgetID, txn.id, "STATEMENT_LINE", narration, channel, merchant, vpa, ref, accountHint, direction, amount, "INR", txn.date, occurredAt, nil, month.id, "PIPELINE"})
	}

	monthKeys := make([]string, 0, len(months))
	for key := range months {
		monthKeys = append(monthKeys, key)
	}
	sort.Strings(monthKeys)
	var importRows [][]any
	for _, key := range monthKeys {
		month := months[key]
		sectionIDs := make([]uuid.UUID, 0, len(month.sections))
		for id := range month.sections {
			sectionIDs = append(sectionIDs, id)
		}
		sort.Slice(sectionIDs, func(i, j int) bool { return sectionIDs[i].String() < sectionIDs[j].String() })
		sections := make([]model.StatementSection, 0, len(sectionIDs))
		for i, id := range sectionIDs {
			section := month.sections[id]
			for j := range section.Rows {
				section.Rows[j].ID = fmt.Sprintf("%d-%d", i, j)
			}
			end := time.Date(parseMonth(key).Year(), parseMonth(key).Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
			section.PeriodEnd = &end
			section.StatementDate = &end
			sections = append(sections, *section)
		}
		blob, err := json.Marshal(sections)
		if err != nil {
			return nil, nil, fmt.Errorf("demo evidence; encode statement %s: %w", key, err)
		}
		hash := sha256.Sum256([]byte("pennywise-demo-statement:" + budgetID.String() + ":" + key))
		fileHash := hex.EncodeToString(hash[:])
		importRows = append(importRows, []any{month.id, budgetID, "demo-statement-" + key + ".csv", fileHash, "ready", 1, 1, nil, blob, 0, "Synthetic statement lines for " + key})
	}
	return sourceRows, importRows, nil
}

func parseMonth(month string) time.Time {
	t, _ := time.Parse("2006-01", month)
	return t
}

package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

const (
	// alertAheadDays is how early a payment is announced.
	alertAheadDays = 3
	// billNewsDays is how long a bill that just came in is news.
	billNewsDays = 2
	// alertGraceDays gives the bank's message time to arrive.
	alertGraceDays = 1
	// reviewDays is how long into a month the last one is worth reviewing.
	reviewDays = 10
	// Reminders are pushed in the daytime only; one found at night waits.
	pushFromHour, pushUntilHour = 8, 21
)

// Alerts are reminders about payments, money owed and email sync. Each holds
// only while its reason does, so there's nothing to clean up after a payment.
type Alerts struct {
	Repo     repository.AlertRepository
	Bills    Bills
	Expected repository.ExpectedPaymentRepository
	Accounts repository.AccountRepository
	Push     *PushNotificationService
	Months   repository.MonthReviewRepository
	// Websocket tells the budget's clients when its reminders change.
	Websocket WebsocketService
}

type alertInput struct {
	Bills     []model.Bill
	Cards     []model.CardDue
	Owed      []model.ExpectedPayment
	Refunds   []model.RefundNotice
	Repeating []model.RecurringSuggestion
	Gaps      []model.MailGap
	Balances  map[uuid.UUID]float64
	// Overspent is how many categories ended last month below zero and unreviewed.
	Overspent int
}

func daysBetween(from, to string) int {
	a, errA := time.Parse(time.DateOnly, from)
	b, errB := time.Parse(time.DateOnly, to)
	if errA != nil || errB != nil {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

func dueWords(days int) string {
	switch days {
	case 0:
		return "today"
	case 1:
		return "tomorrow"
	}
	return fmt.Sprintf("in %d days", days)
}

func shortDate(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.Format("2 Jan")
}

// currentAlerts says which reminders hold today.
func currentAlerts(in alertInput, today string) []model.Alert {
	out := []model.Alert{}
	add := func(kind, key, title, body string) {
		out = append(out, model.Alert{Kind: kind, Key: key, Title: title, Body: body})
	}
	// With email down, a missing payment says little.
	late := "No payment has shown up yet. If it's paid, mark it paid or find the payment."
	if len(in.Gaps) > 0 {
		late = "No payment has shown up yet, but email sync isn't working, so it may just be missing here."
	}
	bills := slices.Clone(in.Bills)
	slices.SortStableFunc(bills, func(a, b model.Bill) int { return cmp.Compare(a.DueDate, b.DueDate) })
	left := map[uuid.UUID]float64{}
	for id, balance := range in.Balances {
		left[id] = balance
	}
	for _, b := range bills {
		if b.Status != "upcoming" && b.Status != "unconfirmed" {
			continue
		}
		days, key := daysBetween(today, b.DueDate), "bill:"+b.ID.String()
		if b.Problem != "" {
			add("bill", key+":problem", b.Party+" bill needs you", b.Problem)
			continue
		}
		if days < 0 {
			if days < -alertGraceDays {
				title := b.Party + " payment not seen"
				if b.Autopay {
					title = b.Party + " debit not seen"
				}
				add("bill", key+":late", title, fmt.Sprintf("%s was due on %s. %s", rupees(b.Amount), shortDate(b.DueDate), late))
			}
			continue
		}
		if days > alertAheadDays {
			if b.ArrivedOn != "" && daysBetween(b.ArrivedOn, today) < billNewsDays {
				how := "Due on "
				if b.Autopay {
					how = "Taken automatically on "
				}
				add("bill", key+":new", fmt.Sprintf("%s bill: %s", b.Party, rupees(b.Amount)), how+shortDate(b.DueDate)+".")
			}
			continue
		}
		if !b.Autopay {
			add("bill", key+":due", fmt.Sprintf("%s is due %s", b.Party, dueWords(days)), rupees(b.Amount)+" to pay.")
			continue
		}
		if b.AccountID == nil {
			continue
		}
		balance, known := left[*b.AccountID]
		if !known {
			continue
		}
		left[*b.AccountID] = balance - b.Amount
		if balance < b.Amount {
			add("bill", key+":short", b.Account+" may run short",
				fmt.Sprintf("%s takes %s %s and the account will have %s.", b.Party, rupees(b.Amount), dueWords(days), rupees(max(balance, 0))))
		}
	}
	for _, d := range in.Cards {
		if d.Status == "paid" {
			continue
		}
		days, key := daysBetween(today, d.DueDate), "card:"+d.StatementID.String()+":"+d.AccountID.String()
		part := ""
		if d.Paid > 0 {
			part = fmt.Sprintf(" %s of %s is paid.", rupees(d.Paid), rupees(d.Total))
		}
		if days >= 0 && days <= alertAheadDays {
			add("card", key+":due", fmt.Sprintf("%s bill is due %s", d.Card, dueWords(days)), rupees(d.Remaining)+" left to pay."+part)
		} else if days < -alertGraceDays {
			add("card", key+":late", d.Card+" payment not seen", fmt.Sprintf("%s was due on %s.%s %s", rupees(d.Remaining), shortDate(d.DueDate), part, late))
		}
	}
	for _, e := range in.Owed {
		if key, title, body, ok := expectedAlert(e, today, len(in.Gaps) > 0); ok {
			add("owed", key, title, body)
		}
	}
	for _, n := range in.Refunds {
		add("owed", "refund:"+n.ID.String(), fmt.Sprintf("%s says %s is coming back", n.Party, rupees(n.Amount)), "Expect it, and you'll be told when it arrives or if it's late.")
	}
	for _, r := range in.Repeating {
		add("repeat", "repeat:"+r.PayeeID.String(), r.Payee+" looks like a monthly payment",
			fmt.Sprintf("About %s from %s. Track it to be told when it's due.", rupees(math.Round(-r.Amount)), r.Account))
	}
	if day, err := time.Parse(time.DateOnly, today); err == nil && in.Overspent > 0 && day.Day() <= reviewDays {
		last := day.AddDate(0, 0, -day.Day())
		what := "1 category ended below zero."
		if in.Overspent > 1 {
			what = fmt.Sprintf("%d categories ended below zero.", in.Overspent)
		}
		add("review", "review:"+last.Format("2006-01"), "Look over "+last.Format("January"), what+" Cover it, or it carries into this month.")
	}
	for _, g := range in.Gaps {
		title, body := "Email sync isn't working", "Transactions may be missing. Check email sync."
		if g.NeedsReconnect {
			title, body = "Gmail needs reconnecting", "Bank emails aren't being read. Reconnect to bring in what was missed."
		}
		out = append(out, model.Alert{Kind: "sync", Key: "sync:" + g.ID.String() + ":" + g.Since.UTC().Format(time.RFC3339), Title: title, Body: body, UserID: g.UserID})
	}
	return out
}

// rupees writes an amount the Indian way: ₹1,20,500, with paise only if any.
func rupees(amount float64) string {
	whole, paise, _ := strings.Cut(strconv.FormatFloat(max(amount, 0), 'f', 2, 64), ".")
	out := whole
	if len(whole) > 3 {
		out = whole[len(whole)-3:]
		for rest := whole[:len(whole)-3]; rest != ""; rest = rest[:max(len(rest)-2, 0)] {
			out = rest[max(len(rest)-2, 0):] + "," + out
		}
	}
	if paise != "00" {
		out += "." + paise
	}
	return "₹" + out
}

// refresh brings one budget's reminders up to date, and tells its clients when
// that changed any.
func (s Alerts) refresh(ctx context.Context, budget uuid.UUID) error {
	today := dayFrom(0)
	var in alertInput
	var err, failed error
	in.Bills, err = s.Bills.Repo.Bills(ctx, budget, today, today, dayFrom(billHorizonDays))
	failed = errors.Join(failed, err)
	in.Cards, err = s.Bills.Repo.CardDues(ctx, budget, today)
	failed = errors.Join(failed, err)
	in.Repeating, err = s.Bills.Repo.Suggestions(ctx, budget, today)
	failed = errors.Join(failed, err)
	in.Owed, err = s.Expected.ExpectedPayments(ctx, budget, nil, today)
	failed = errors.Join(failed, err)
	in.Refunds, err = s.Expected.RefundNotices(ctx, budget)
	failed = errors.Join(failed, err)
	in.Gaps, err = s.Repo.MailGaps(ctx, budget)
	failed = errors.Join(failed, err)
	month, _ := time.Parse(time.DateOnly, today[:8]+"01")
	in.Overspent, err = s.Months.Overspent(ctx, budget, month.AddDate(0, 0, -1).Format("2006-01"))
	failed = errors.Join(failed, err)
	accounts, err := s.Accounts.GetAll(ctx, budget)
	if failed = errors.Join(failed, err); failed != nil {
		return failed // a missing part would resolve reminders that still hold
	}
	in.Balances = map[uuid.UUID]float64{}
	for _, a := range accounts {
		if a.Type == "checking" || a.Type == "savings" {
			in.Balances[a.ID] = a.Balance
		}
	}
	changed, err := s.Repo.SyncAlerts(ctx, budget, currentAlerts(in, today))
	if err != nil || !changed {
		return err
	}
	if err := s.Websocket.SendNotification(ctx, budget, model.EventAlertsUpdate, nil); err != nil {
		logger.Logger(ctx).Warn("reminders update not sent", "error", err)
	}
	return nil
}

// RefreshAll updates every budget and pushes what's new, in the daytime.
func (s Alerts) RefreshAll(ctx context.Context) error {
	budgets, err := s.Repo.Budgets(ctx)
	if err != nil {
		return err
	}
	hour := time.Now().Hour()
	var failed error
	for _, budget := range budgets {
		if err := s.refresh(ctx, budget); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		if hour < pushFromHour || hour >= pushUntilHour {
			continue
		}
		fresh, err := s.Repo.ClaimPushes(ctx, budget)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		s.Push.NotifyAlerts(ctx, budget, fresh)
	}
	return failed
}

func (s Alerts) List(ctx context.Context) ([]model.Alert, error) {
	budget := utils.MustBudgetID(ctx)
	// Refreshed on read, so a bill paid a minute ago is gone. What's stored
	// still answers when that fails.
	if err := s.refresh(ctx, budget); err != nil {
		logger.Logger(ctx).Error("refresh alerts failed", "error", err)
	}
	return s.Repo.Alerts(ctx, budget, utils.MustUserID(ctx))
}

func (s Alerts) Read(ctx context.Context, id *uuid.UUID) error {
	return s.Repo.ReadAlerts(ctx, utils.MustBudgetID(ctx), utils.MustUserID(ctx), id)
}

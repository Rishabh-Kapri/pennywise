package service

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// ErrStatementNotReady is returned for a statement that hasn't been read yet,
// or failed: there are no rows to draw.
var ErrStatementNotReady = fmt.Errorf("statement has not been read yet")

// RenderPDF draws what was read from a statement as a PDF: the summary of each
// section and its rows in date order. It is how a bank's CSV export is viewed,
// and works the same for a PDF statement. Nothing is stored.
func (s *statementService) RenderPDF(ctx context.Context, id uuid.UUID) (*model.StatementImport, []byte, error) {
	budgetID := utils.MustBudgetID(ctx)
	imp, err := s.load(ctx, budgetID, id)
	if err != nil {
		return nil, nil, err
	}
	if !access(ctx).statement(imp.ImportedBy) {
		return nil, nil, ErrStatementNotFound
	}
	if imp.Status != model.StatementImportReady {
		return nil, nil, ErrStatementNotReady
	}
	names := map[uuid.UUID]string{}
	for _, section := range imp.Sections {
		if section.AccountID == nil {
			continue
		}
		if _, ok := names[*section.AccountID]; ok {
			continue
		}
		if acc, err := s.accountRepo.GetById(ctx, budgetID, *section.AccountID); err == nil && acc != nil {
			names[*section.AccountID] = acc.Name
		}
	}
	data, err := buildStatementPDF(imp, names, time.Now())
	if err != nil {
		return nil, nil, err
	}
	return imp, data, nil
}

// Page geometry, in mm (A4 portrait).
const (
	stmtPageW   = 210.0
	stmtMargin  = 14.0
	stmtContent = stmtPageW - 2*stmtMargin
	stmtRowH    = 6.4
)

type rgb struct{ r, g, b int }

var (
	stmtInk     = rgb{24, 24, 32}
	stmtMuted   = rgb{110, 112, 124}
	stmtFaint   = rgb{160, 162, 172}
	stmtLine    = rgb{226, 227, 233}
	stmtZebra   = rgb{247, 247, 250}
	stmtHero    = rgb{18, 18, 26}
	stmtOnHero  = rgb{236, 236, 242}
	stmtHeroDim = rgb{150, 150, 168}
	stmtCredit  = rgb{22, 128, 78}
	stmtDebit   = rgb{24, 24, 32}
	stmtAccent  = rgb{108, 92, 231}
)

type statementPDF struct {
	pdf *fpdf.Fpdf
	tr  func(string) string
}

func (p *statementPDF) color(c rgb) { p.pdf.SetTextColor(c.r, c.g, c.b) }
func (p *statementPDF) fill(c rgb)  { p.pdf.SetFillColor(c.r, c.g, c.b) }
func (p *statementPDF) draw(c rgb)  { p.pdf.SetDrawColor(c.r, c.g, c.b) }
func (p *statementPDF) font(style string, size float64) {
	p.pdf.SetFont("Helvetica", style, size)
}

// text makes a string safe for the core fonts (cp1252): the rupee sign has no
// glyph there, and runes outside the code page are dropped.
func (p *statementPDF) text(s string) string {
	s = strings.ReplaceAll(s, "₹", "Rs ")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteByte(' ')
		case r < 0x80:
			b.WriteRune(r)
		default:
			if t := p.tr(string(r)); t != "" && t != "?" {
				b.WriteString(t)
			}
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// fit shortens s with an ellipsis so it fits w at the current font.
func (p *statementPDF) fit(s string, w float64) string {
	if p.pdf.GetStringWidth(s) <= w {
		return s
	}
	for len(s) > 1 && p.pdf.GetStringWidth(s+"...") > w {
		s = s[:len(s)-1]
	}
	return strings.TrimSpace(s) + "..."
}

func buildStatementPDF(imp *model.StatementImport, accountNames map[uuid.UUID]string, now time.Time) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	p := &statementPDF{pdf: pdf, tr: pdf.UnicodeTranslatorFromDescriptor("")}
	pdf.SetMargins(stmtMargin, stmtMargin, stmtMargin)
	pdf.SetAutoPageBreak(true, 18)
	pdf.AliasNbPages("{nb}")
	pdf.SetTitle(p.text(statementTitle(imp)), false)
	pdf.SetCreator("Pennywise", false)

	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		p.font("", 7.5)
		p.color(stmtFaint)
		left := p.text(fmt.Sprintf("Rebuilt by Pennywise from %s on %s. Rows are as read from the file.", imp.FileName, now.Format("2 Jan 2006")))
		pdf.CellFormat(stmtContent-24, 5, p.fit(left, stmtContent-26), "", 0, "L", false, 0, "")
		pdf.CellFormat(24, 5, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	if len(imp.Sections) == 0 {
		pdf.AddPage()
		p.hero(imp, nil, "")
		p.font("", 10)
		p.color(stmtMuted)
		pdf.CellFormat(stmtContent, 10, "No transactions were found in this statement.", "", 1, "L", false, 0, "")
	}
	for i := range imp.Sections {
		section := &imp.Sections[i]
		pdf.AddPage()
		name := ""
		if section.AccountID != nil {
			name = accountNames[*section.AccountID]
		}
		p.hero(imp, section, name)
		p.summary(section)
		p.rows(section)
		p.emiPlans(section)
	}

	if err := pdf.Error(); err != nil {
		return nil, fmt.Errorf("error building statement pdf: %w", err)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("error writing statement pdf: %w", err)
	}
	return buf.Bytes(), nil
}

func statementTitle(imp *model.StatementImport) string {
	if len(imp.Sections) > 0 && imp.Sections[0].AccountLabel != "" {
		return imp.Sections[0].AccountLabel + " statement"
	}
	return "Statement"
}

// hero is the dark band at the top of a section: whose statement, the period.
func (p *statementPDF) hero(imp *model.StatementImport, section *model.StatementSection, accountName string) {
	pdf := p.pdf
	x, y := stmtMargin, pdf.GetY()
	const h = 34.0
	p.fill(stmtHero)
	pdf.RoundedRect(x, y, stmtContent, h, 3, "1234", "F")

	kind := "STATEMENT"
	label, number, period := "", "", ""
	if section != nil {
		switch section.Kind {
		case model.StatementKindCard:
			kind = "CARD STATEMENT"
		case model.StatementKindBank:
			kind = "ACCOUNT STATEMENT"
		}
		label = section.AccountLabel
		number = section.AccountNumber
		period = stmtPeriodLabel(section)
	}
	if label == "" {
		label = strings.TrimSuffix(imp.FileName, ".csv")
	}

	pdf.SetXY(x+7, y+6)
	p.font("B", 7.5)
	p.color(stmtHeroDim)
	pdf.CellFormat(100, 4, kind, "", 0, "L", false, 0, "")
	if period != "" {
		pdf.SetXY(x+stmtContent-87, y+6)
		pdf.CellFormat(80, 4, p.text(period), "", 0, "R", false, 0, "")
	}

	pdf.SetXY(x+7, y+12)
	p.font("B", 16)
	p.color(stmtOnHero)
	pdf.CellFormat(stmtContent-14, 8, p.fit(p.text(label), stmtContent-14), "", 0, "L", false, 0, "")

	sub := []string{}
	if number != "" {
		sub = append(sub, number)
	}
	if accountName != "" && !strings.EqualFold(accountName, label) {
		sub = append(sub, "Pennywise: "+accountName)
	}
	if len(sub) > 0 {
		pdf.SetXY(x+7, y+22)
		p.font("", 9)
		p.color(stmtHeroDim)
		pdf.CellFormat(stmtContent-14, 5, p.fit(p.text(strings.Join(sub, "   |   ")), stmtContent-14), "", 0, "L", false, 0, "")
	}
	pdf.SetXY(x, y+h+6)
}

func stmtPeriodLabel(s *model.StatementSection) string {
	switch {
	case s.PeriodStart != nil && s.PeriodEnd != nil:
		return stmtDay(*s.PeriodStart) + " - " + stmtDay(*s.PeriodEnd)
	case s.PeriodEnd != nil:
		return "Until " + stmtDay(*s.PeriodEnd)
	case s.StatementDate != nil:
		return "Dated " + stmtDay(*s.StatementDate)
	}
	return ""
}

type stmtFact struct {
	label, value string
	strong       bool
}

// summary is the grid of figures the statement printed, and the row totals.
func (p *statementPDF) summary(s *model.StatementSection) {
	var debits, credits float64
	var nDebit, nCredit int
	for _, row := range s.Rows {
		if row.Direction == model.StatementCredit {
			credits += row.Amount
			nCredit++
		} else {
			debits += row.Amount
			nDebit++
		}
	}

	facts := []stmtFact{}
	add := func(label string, v *float64, strong bool) {
		if v != nil {
			facts = append(facts, stmtFact{label, stmtMoney(*v), strong})
		}
	}
	add("Total due", s.TotalDue, true)
	add("Minimum due", s.MinimumDue, false)
	if s.DueDate != nil {
		facts = append(facts, stmtFact{"Due by", stmtDay(*s.DueDate), true})
	}
	add("Credit limit", s.CreditLimit, false)
	add("Opening balance", s.OpeningBalance, false)
	add("Closing balance", s.ClosingBalance, s.Kind != model.StatementKindCard)
	if s.StatementDate != nil && (s.PeriodStart != nil || s.PeriodEnd != nil) {
		facts = append(facts, stmtFact{"Statement date", stmtDay(*s.StatementDate), false})
	}
	facts = append(facts,
		stmtFact{fmt.Sprintf("Spent (%d)", nDebit), stmtMoney(debits), false},
		stmtFact{fmt.Sprintf("Credited (%d)", nCredit), stmtMoney(credits), false},
	)
	if r := s.Rewards; r != nil {
		pts := []string{}
		addPts := func(label string, v *int) {
			if v != nil {
				pts = append(pts, label+" "+stmtInt(*v))
			}
		}
		addPts("earned", r.Earned)
		addPts("redeemed", r.Redeemed)
		addPts("closing", r.Closing)
		if len(pts) > 0 {
			facts = append(facts, stmtFact{"Reward points", strings.Join(pts, ", "), false})
		}
	}

	pdf := p.pdf
	const cols = 4
	const gap = 3.0
	const boxH = 15.0
	w := (stmtContent - gap*(cols-1)) / cols
	startY := pdf.GetY()
	for i, f := range facts {
		col, line := i%cols, i/cols
		x := stmtMargin + float64(col)*(w+gap)
		y := startY + float64(line)*(boxH+gap)
		p.draw(stmtLine)
		p.fill(stmtZebra)
		pdf.SetLineWidth(0.2)
		pdf.RoundedRect(x, y, w, boxH, 2, "1234", "FD")
		pdf.SetXY(x+3.5, y+2.8)
		p.font("", 7)
		p.color(stmtMuted)
		pdf.CellFormat(w-7, 4, p.text(f.label), "", 0, "L", false, 0, "")
		pdf.SetXY(x+3.5, y+7.6)
		style, size := "", 10.0
		if f.strong {
			style = "B"
		}
		if len(f.value) > 20 {
			size = 7.5
		}
		p.font(style, size)
		p.color(stmtInk)
		pdf.CellFormat(w-7, 5, p.fit(p.text(f.value), w-7), "", 0, "L", false, 0, "")
	}
	lines := (len(facts) + cols - 1) / cols
	pdf.SetXY(stmtMargin, startY+float64(lines)*(boxH+gap)+5)
}

type stmtColumn struct {
	title string
	w     float64
	align string
}

// rows is the transaction table, in date order, its header repeated on each page.
func (p *statementPDF) rows(s *model.StatementSection) {
	pdf := p.pdf
	rows := slices.Clone(s.Rows)
	slices.SortStableFunc(rows, func(a, b model.StatementRow) int {
		if c := strings.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		return strings.Compare(a.Time, b.Time)
	})
	hasBalance, hasPoints := false, false
	for _, r := range rows {
		hasBalance = hasBalance || r.Balance != nil
		hasPoints = hasPoints || r.RewardPoints != nil
	}

	cols := []stmtColumn{{"Date", 20, "L"}, {"Description", 0, "L"}, {"Debit", 25, "R"}, {"Credit", 25, "R"}}
	if hasPoints {
		cols = append(cols, stmtColumn{"Points", 14, "R"})
	}
	if hasBalance {
		cols = append(cols, stmtColumn{"Balance", 27, "R"})
	}
	fixed := 0.0
	for _, c := range cols {
		fixed += c.w
	}
	cols[1].w = stmtContent - fixed

	p.font("B", 11)
	p.color(stmtInk)
	pdf.CellFormat(stmtContent, 7, fmt.Sprintf("Transactions (%d)", len(rows)), "", 1, "L", false, 0, "")
	pdf.Ln(1)

	header := func() {
		p.fill(stmtHero)
		p.font("B", 7.5)
		p.color(stmtOnHero)
		for i, c := range cols {
			txt := c.title
			if i == 0 {
				txt = "  " + txt
			}
			if c.align == "R" {
				txt += "  "
			}
			pdf.CellFormat(c.w, 7, txt, "", 0, c.align, true, 0, "")
		}
		pdf.Ln(-1)
	}
	header()
	if len(rows) == 0 {
		p.font("", 9)
		p.color(stmtMuted)
		pdf.CellFormat(stmtContent, 10, "  No transactions on this statement.", "", 1, "L", false, 0, "")
		return
	}

	_, pageH := pdf.GetPageSize()
	_, _, _, bottom := pdf.GetMargins()
	for i, r := range rows {
		title, detail := stmtRowText(r)
		rowH := stmtRowH
		if detail != "" {
			rowH = stmtRowH + 3.6
		}
		if pdf.GetY()+rowH > pageH-bottom-4 {
			pdf.AddPage()
			header()
		}
		x, y := stmtMargin, pdf.GetY()
		if i%2 == 1 {
			p.fill(stmtZebra)
			pdf.Rect(x, y, stmtContent, rowH, "F")
		}
		p.draw(stmtLine)
		pdf.SetLineWidth(0.15)
		pdf.Line(x, y+rowH, x+stmtContent, y+rowH)

		cx := x
		cell := func(w float64, txt, align string, c rgb, style string, size float64) {
			pdf.SetXY(cx, y+1.2)
			p.font(style, size)
			p.color(c)
			pad := ""
			if align == "R" {
				pad = "  "
			} else {
				txt = "  " + txt
			}
			pdf.CellFormat(w, 4.2, p.fit(txt, w-2)+pad, "", 0, align, false, 0, "")
			cx += w
		}

		date := stmtDayShort(r.Date)
		cell(cols[0].w, date, "L", stmtMuted, "", 8)

		descW := cols[1].w
		pdf.SetXY(cx, y+1.2)
		p.font("B", 8.5)
		p.color(stmtInk)
		pdf.CellFormat(descW, 4.2, p.fit("  "+p.text(title), descW-2), "", 0, "L", false, 0, "")
		if detail != "" {
			pdf.SetXY(cx, y+4.9)
			p.font("", 7)
			p.color(stmtFaint)
			pdf.CellFormat(descW, 3.4, p.fit("  "+p.text(detail), descW-2), "", 0, "L", false, 0, "")
		}
		cx += descW

		if r.Direction == model.StatementCredit {
			cell(cols[2].w, "", "R", stmtDebit, "", 8.5)
			cell(cols[3].w, stmtMoney(r.Amount), "R", stmtCredit, "B", 8.5)
		} else {
			cell(cols[2].w, stmtMoney(r.Amount), "R", stmtDebit, "", 8.5)
			cell(cols[3].w, "", "R", stmtCredit, "", 8.5)
		}
		col := 4
		if hasPoints {
			pts := ""
			if r.RewardPoints != nil {
				pts = stmtInt(*r.RewardPoints)
			}
			cell(cols[col].w, pts, "R", stmtAccent, "", 8)
			col++
		}
		if hasBalance {
			bal := ""
			if r.Balance != nil {
				bal = stmtMoney(*r.Balance)
			}
			cell(cols[col].w, bal, "R", stmtMuted, "", 8)
		}
		pdf.SetXY(x, y+rowH)
	}

	// totals under the amount columns
	var debits, credits float64
	for _, r := range rows {
		if r.Direction == model.StatementCredit {
			credits += r.Amount
		} else {
			debits += r.Amount
		}
	}
	if pdf.GetY()+8 > pageH-bottom-4 {
		pdf.AddPage()
	}
	y := pdf.GetY() + 1
	p.draw(stmtInk)
	pdf.SetLineWidth(0.3)
	pdf.Line(stmtMargin, y, stmtMargin+stmtContent, y)
	pdf.SetXY(stmtMargin, y+1)
	p.font("B", 8.5)
	p.color(stmtInk)
	pdf.CellFormat(cols[0].w+cols[1].w, 6, "  Total", "", 0, "L", false, 0, "")
	pdf.CellFormat(cols[2].w, 6, stmtMoney(debits)+"  ", "", 0, "R", false, 0, "")
	p.color(stmtCredit)
	pdf.CellFormat(cols[3].w, 6, stmtMoney(credits)+"  ", "", 1, "R", false, 0, "")
	pdf.Ln(4)
}

// stmtRowText is a row's main line (the payee when one was read) and the
// statement's own text under it, with what kind of line it is.
func stmtRowText(r model.StatementRow) (string, string) {
	title := strings.TrimSpace(r.Payee)
	detail := strings.TrimSpace(r.Description)
	if title == "" {
		title, detail = detail, ""
	}
	if strings.EqualFold(title, detail) {
		detail = ""
	}
	tags := []string{}
	if r.Time != "" {
		tags = append(tags, r.Time)
	}
	switch r.ChargeKind {
	case model.StatementChargeTax:
		tags = append(tags, "Tax")
	case model.StatementChargeInterest:
		tags = append(tags, "Interest")
	case model.StatementChargeFee:
		tags = append(tags, "Fee")
	}
	if r.EMI != nil {
		emi := "EMI"
		if r.EMI.Number > 0 && r.EMI.Of > 0 {
			emi = fmt.Sprintf("EMI %d/%d", r.EMI.Number, r.EMI.Of)
		}
		tags = append(tags, emi)
	}
	if r.Reference != "" {
		tags = append(tags, "Ref "+r.Reference)
	}
	if len(tags) > 0 {
		if detail != "" {
			detail += "  |  "
		}
		detail += strings.Join(tags, "  |  ")
	}
	if title == "" {
		title = "(no description)"
	}
	return title, detail
}

// emiPlans is the card's EMI table, when the statement printed one.
func (p *statementPDF) emiPlans(s *model.StatementSection) {
	if len(s.EMIPlans) == 0 {
		return
	}
	pdf := p.pdf
	_, pageH := pdf.GetPageSize()
	if pdf.GetY()+30 > pageH-22 {
		pdf.AddPage()
	}
	p.font("B", 11)
	p.color(stmtInk)
	pdf.CellFormat(stmtContent, 7, "EMI plans", "", 1, "L", false, 0, "")
	pdf.Ln(1)
	cols := []stmtColumn{{"Plan", 0, "L"}, {"Monthly", 26, "R"}, {"Left", 22, "R"}, {"Outstanding", 30, "R"}}
	cols[0].w = stmtContent - 26 - 22 - 30
	p.fill(stmtHero)
	p.font("B", 7.5)
	p.color(stmtOnHero)
	for i, c := range cols {
		txt := c.title
		if i == 0 {
			txt = "  " + txt
		} else {
			txt += "  "
		}
		pdf.CellFormat(c.w, 7, txt, "", 0, c.align, true, 0, "")
	}
	pdf.Ln(-1)
	for i, plan := range s.EMIPlans {
		if i%2 == 1 {
			p.fill(stmtZebra)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}
		p.font("", 8.5)
		p.color(stmtInk)
		pdf.CellFormat(cols[0].w, stmtRowH, p.fit("  "+p.text(plan.Description), cols[0].w-2), "", 0, "L", true, 0, "")
		monthly, left, outstanding := "", "", ""
		if plan.MonthlyAmount != nil {
			monthly = stmtMoney(*plan.MonthlyAmount)
		}
		if plan.RemainingMonths != nil {
			left = strconv.Itoa(*plan.RemainingMonths)
			if plan.TenureMonths != nil {
				left += "/" + strconv.Itoa(*plan.TenureMonths)
			}
		}
		if plan.Outstanding != nil {
			outstanding = stmtMoney(*plan.Outstanding)
		}
		pdf.CellFormat(cols[1].w, stmtRowH, monthly+"  ", "", 0, "R", true, 0, "")
		pdf.CellFormat(cols[2].w, stmtRowH, left+"  ", "", 0, "R", true, 0, "")
		pdf.CellFormat(cols[3].w, stmtRowH, outstanding+"  ", "", 1, "R", true, 0, "")
	}
	pdf.Ln(4)
}

// stmtMoney writes an amount the Indian way, "Rs 1,23,456.78"; the core
// fonts have no rupee sign.
func stmtMoney(v float64) string {
	neg := v < 0
	cents := int64(math.Round(math.Abs(v) * 100))
	whole, frac := cents/100, cents%100
	s := strconv.FormatInt(whole, 10)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		groups := []string{}
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		if head != "" {
			groups = append([]string{head}, groups...)
		}
		s = strings.Join(groups, ",") + "," + tail
	}
	out := fmt.Sprintf("Rs %s.%02d", s, frac)
	if neg {
		return "-" + out
	}
	return out
}

func stmtInt(v int) string {
	if v < 0 {
		return "-" + strings.TrimSuffix(strings.TrimPrefix(stmtMoney(float64(-v)), "Rs "), ".00")
	}
	return strings.TrimSuffix(strings.TrimPrefix(stmtMoney(float64(v)), "Rs "), ".00")
}

// stmtDay is "5 Mar 2026" for a YYYY-MM-DD date; anything else is kept.
func stmtDay(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("2 Jan 2006")
}

func stmtDayShort(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("02 Jan 06")
}

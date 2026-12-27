package service

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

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

func (p *statementPDF) style(style string, size float64, c rgb) {
	p.pdf.SetFont("Helvetica", style, size)
	p.color(c)
}

// cell writes one cell without a border; ln 1 moves to the next line after it.
func (p *statementPDF) cell(w, h float64, text string, ln int, align string, fill bool) {
	p.pdf.CellFormat(w, h, text, "", ln, align, fill, 0, "")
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
		p.style("", 7.5, stmtFaint)
		left := p.text(fmt.Sprintf("Rebuilt by Pennywise from %s on %s. Rows are as read from the file.", imp.FileName, now.Format("2 Jan 2006")))
		p.cell(stmtContent-24, 5, p.fit(left, stmtContent-26), 0, "L", false)
		p.cell(24, 5, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), 0, "R", false)
	})

	if len(imp.Sections) == 0 {
		pdf.AddPage()
		p.hero(imp, nil, "")
		p.style("", 10, stmtMuted)
		p.cell(stmtContent, 10, "No transactions were found in this statement.", 1, "L", false)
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
	p.style("B", 7.5, stmtHeroDim)
	p.cell(100, 4, kind, 0, "L", false)
	if period != "" {
		pdf.SetXY(x+stmtContent-87, y+6)
		p.cell(80, 4, p.text(period), 0, "R", false)
	}

	pdf.SetXY(x+7, y+12)
	p.style("B", 16, stmtOnHero)
	p.cell(stmtContent-14, 8, p.fit(p.text(label), stmtContent-14), 0, "L", false)

	sub := []string{}
	if number != "" {
		sub = append(sub, number)
	}
	if accountName != "" && !strings.EqualFold(accountName, label) {
		sub = append(sub, "Pennywise: "+accountName)
	}
	if len(sub) > 0 {
		pdf.SetXY(x+7, y+22)
		p.style("", 9, stmtHeroDim)
		p.cell(stmtContent-14, 5, p.fit(p.text(strings.Join(sub, "   |   ")), stmtContent-14), 0, "L", false)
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

func stmtTotals(rows []model.StatementRow) (debits, credits float64, nDebit, nCredit int) {
	for _, row := range rows {
		if row.Direction == model.StatementCredit {
			credits += row.Amount
			nCredit++
		} else {
			debits += row.Amount
			nDebit++
		}
	}
	return debits, credits, nDebit, nCredit
}

// summary is the grid of figures the statement printed, and the row totals.
func (p *statementPDF) summary(s *model.StatementSection) {
	debits, credits, nDebit, nCredit := stmtTotals(s.Rows)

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
		p.style("", 7, stmtMuted)
		p.cell(w-7, 4, p.text(f.label), 0, "L", false)
		pdf.SetXY(x+3.5, y+7.6)
		style, size := "", 10.0
		if f.strong {
			style = "B"
		}
		if len(f.value) > 20 {
			size = 7.5
		}
		p.style(style, size, stmtInk)
		p.cell(w-7, 5, p.fit(p.text(f.value), w-7), 0, "L", false)
	}
	lines := (len(facts) + cols - 1) / cols
	pdf.SetXY(stmtMargin, startY+float64(lines)*(boxH+gap)+5)
}

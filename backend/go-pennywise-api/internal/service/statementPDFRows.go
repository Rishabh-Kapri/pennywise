package service

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type stmtColumn struct {
	title string
	w     float64
	align string
}

func (p *statementPDF) header(cols []stmtColumn) {
	p.fill(stmtHero)
	p.style("B", 7.5, stmtOnHero)
	for i, c := range cols {
		txt := c.title
		if i == 0 {
			txt = "  " + txt
		}
		if c.align == "R" {
			txt += "  "
		}
		p.cell(c.w, 7, txt, 0, c.align, true)
	}
	p.pdf.Ln(-1)
}

// rows is the transaction table, in date order, its header repeated on each page.
func (p *statementPDF) rows(s *model.StatementSection) {
	pdf := p.pdf
	rows := slices.Clone(s.Rows)
	slices.SortStableFunc(rows, func(a, b model.StatementRow) int {
		return cmp.Or(strings.Compare(a.Date, b.Date), strings.Compare(a.Time, b.Time))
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

	p.style("B", 11, stmtInk)
	p.cell(stmtContent, 7, fmt.Sprintf("Transactions (%d)", len(rows)), 1, "L", false)
	pdf.Ln(1)

	p.header(cols)
	if len(rows) == 0 {
		p.style("", 9, stmtMuted)
		p.cell(stmtContent, 10, "  No transactions on this statement.", 1, "L", false)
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
			p.header(cols)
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
			p.style(style, size, c)
			pad := ""
			if align == "R" {
				pad = "  "
			} else {
				txt = "  " + txt
			}
			p.cell(w, 4.2, p.fit(txt, w-2)+pad, 0, align, false)
			cx += w
		}

		cell(cols[0].w, stmtFormatDay(r.Date, "02 Jan 06"), "L", stmtMuted, "", 8)

		descW := cols[1].w
		pdf.SetXY(cx, y+1.2)
		p.style("B", 8.5, stmtInk)
		p.cell(descW, 4.2, p.fit("  "+p.text(title), descW-2), 0, "L", false)
		if detail != "" {
			pdf.SetXY(cx, y+4.9)
			p.style("", 7, stmtFaint)
			p.cell(descW, 3.4, p.fit("  "+p.text(detail), descW-2), 0, "L", false)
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
			cell(cols[col].w, stmtOptionalMoney(r.Balance), "R", stmtMuted, "", 8)
		}
		pdf.SetXY(x, y+rowH)
	}

	debits, credits, _, _ := stmtTotals(rows)
	if pdf.GetY()+8 > pageH-bottom-4 {
		pdf.AddPage()
	}
	y := pdf.GetY() + 1
	p.draw(stmtInk)
	pdf.SetLineWidth(0.3)
	pdf.Line(stmtMargin, y, stmtMargin+stmtContent, y)
	pdf.SetXY(stmtMargin, y+1)
	p.style("B", 8.5, stmtInk)
	p.cell(cols[0].w+cols[1].w, 6, "  Total", 0, "L", false)
	p.cell(cols[2].w, 6, stmtMoney(debits)+"  ", 0, "R", false)
	p.color(stmtCredit)
	p.cell(cols[3].w, 6, stmtMoney(credits)+"  ", 1, "R", false)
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
	p.style("B", 11, stmtInk)
	p.cell(stmtContent, 7, "EMI plans", 1, "L", false)
	pdf.Ln(1)
	cols := []stmtColumn{{"Plan", 0, "L"}, {"Monthly", 26, "R"}, {"Left", 22, "R"}, {"Outstanding", 30, "R"}}
	cols[0].w = stmtContent - 26 - 22 - 30
	p.header(cols)

	for i, plan := range s.EMIPlans {
		if i%2 == 1 {
			p.fill(stmtZebra)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}
		p.style("", 8.5, stmtInk)
		p.cell(cols[0].w, stmtRowH, p.fit("  "+p.text(plan.Description), cols[0].w-2), 0, "L", true)
		left := ""
		if plan.RemainingMonths != nil {
			left = strconv.Itoa(*plan.RemainingMonths)
			if plan.TenureMonths != nil {
				left += "/" + strconv.Itoa(*plan.TenureMonths)
			}
		}
		p.cell(cols[1].w, stmtRowH, stmtOptionalMoney(plan.MonthlyAmount)+"  ", 0, "R", true)
		p.cell(cols[2].w, stmtRowH, left+"  ", 0, "R", true)
		p.cell(cols[3].w, stmtRowH, stmtOptionalMoney(plan.Outstanding)+"  ", 1, "R", true)
	}
	pdf.Ln(4)
}

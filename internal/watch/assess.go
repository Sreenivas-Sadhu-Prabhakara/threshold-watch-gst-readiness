package watch

import (
	"fmt"
	"time"
)

// Status is where turnover stands against one line.
type Status string

const (
	// StatusApplies: the obligation is already in force.
	StatusApplies Status = "applies"
	// StatusCrossed: turnover passed the line during this financial year.
	StatusCrossed Status = "crossed"
	// StatusNear: past the second warning line, or projected to cross within
	// NearDays.
	StatusNear Status = "near"
	// StatusWatch: past the first warning line, or projected to cross before
	// the year ends.
	StatusWatch Status = "watch"
	// StatusClear: nowhere near.
	StatusClear Status = "clear"
	// StatusSettled: the line no longer changes anything for this business,
	// such as the registration limit for a business already registered.
	StatusSettled Status = "settled"
)

// NearDays: a projected crossing this close counts as near.
const NearDays = 30

// RegistrationDays is the time allowed to apply once liable: "within thirty
// days from the date on which he becomes liable to registration" (CGST Act
// 2017, s.25(1)).
const RegistrationDays = 30

// CompositionWithdrawalDays is the time allowed to tell the department the
// composition option has lapsed (CGST Rules 2017, r.6). Check current rules.
const CompositionWithdrawalDays = 7

// ecoGoodsFrom is the day a composition dealer could begin selling goods through
// an e-commerce operator that collects tax at source, within the State. Finance
// Act 2023 took goods out of the bar in s.10(2)(d); Notification
// 28/2023-Central Tax, 31 July 2023, brought that into force.
// https://gstcouncil.gov.in/sites/default/files/2024-05/gst-ct-28-2023.pdf
//
// From the same day a seller below the registration limit may sell goods through
// such an operator without registering, on conditions: Notification
// 34/2023-Central Tax, 31 July 2023.
// https://gstcouncil.gov.in/sites/default/files/2024-05/gst-ct-34-2023.pdf
var ecoGoodsFrom = time.Date(2023, time.October, 1, 0, 0, 0, 0, time.UTC)

// selfInvoiceIRNFrom is the day e-invoicing reaches the buyer's own
// self-invoices: Notification 04/2026-Central Tax.
// https://www.lkslaw.com/insights/updates/indirect-tax-update/e-invoice-requirements-amended
var selfInvoiceIRNFrom = time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)

const selfInvoiceAction = " your own self-invoices need an IRN too: those for reverse-charge purchases from unregistered persons and for imports of services (Notification 04/2026-Central Tax)."

// MinProjectionDays: with less history than this, no run-rate is offered.
const MinProjectionDays = 14

// Line is one threshold, assessed.
type Line struct {
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	Rule          string   `json:"rule"`
	Limit         Money    `json:"limit"`
	LimitShort    string   `json:"limitShort"`
	Turnover      Money    `json:"turnover"`
	Headroom      Money    `json:"headroom"`
	PercentTenths int64    `json:"percentTenths"`
	Status        Status   `json:"status"`
	CrossedOn     string   `json:"crossedOn"`
	ProjectedOn   string   `json:"projectedOn"`
	Deadline      string   `json:"deadline"`
	DeadlineWhat  string   `json:"deadlineWhat"`
	Headline      string   `json:"headline"`
	Actions       []string `json:"actions"`
	// Notice questions the limit itself. The interface puts a button beside it
	// that sets the limit to NoticeLimit and the preset to NoticePreset.
	Notice       string `json:"notice,omitempty"`
	NoticeLimit  string `json:"noticeLimit,omitempty"`
	NoticePreset string `json:"noticePreset,omitempty"`
}

// Projection is the run-rate the warnings are based on.
type Projection struct {
	Available   bool   `json:"available"`
	Basis       string `json:"basis"`
	PerMonth    Money  `json:"perMonth"`
	ProjectedFY Money  `json:"projectedFY"`
	num, den    int64  // paise per day, as num/den
}

// MonthRow is one month of the current financial year.
type MonthRow struct {
	Month      string   `json:"month"`
	Label      string   `json:"label"`
	Turnover   Money    `json:"turnover"`
	Cumulative Money    `json:"cumulative"`
	Entries    int      `json:"entries"`
	Future     bool     `json:"future"`
	Crossed    []string `json:"crossed"`
}

// YearRow is one financial year's total.
type YearRow struct {
	FY      string   `json:"fy"`
	Total   Money    `json:"total"`
	Source  string   `json:"source"` // "books", "log", or "log, to date"
	Current bool     `json:"current"`
	Above   []string `json:"above"`
}

// Report is the whole answer for one day.
type Report struct {
	AsOf        string     `json:"asOf"`
	FY          string     `json:"fy"`
	FYStart     string     `json:"fyStart"`
	FYEnd       string     `json:"fyEnd"`
	NextFY      string     `json:"nextFY"`
	DaysElapsed int        `json:"daysElapsed"`
	DaysInFY    int        `json:"daysInFY"`
	YTD         Money      `json:"ytd"`
	Projection  Projection `json:"projection"`
	Lines       []Line     `json:"lines"`
	Months      []MonthRow `json:"months"`
	Years       []YearRow  `json:"years"`
	Entries     int        `json:"entries"`
	Worst       Status     `json:"worst"`
}

var severity = map[Status]int{
	StatusApplies: 5, StatusCrossed: 4, StatusNear: 3, StatusWatch: 2, StatusClear: 1, StatusSettled: 0,
}

// Assess measures the log against every line as of one day. Entries dated
// after asOf are ignored, so the same log can be replayed for any past day.
func Assess(b *Book, asOf time.Time) Report {
	asOf = Day(asOf)
	fy := FYOf(asOf)
	entries := b.dated()
	p := b.Profile

	r := Report{
		AsOf:        fmtDate(asOf),
		FY:          fy.String(),
		FYStart:     fmtDate(fy.Start()),
		FYEnd:       fmtDate(fy.End()),
		NextFY:      (fy + 1).String(),
		DaysElapsed: daysBetween(fy.Start(), asOf) + 1,
		DaysInFY:    fy.Days(),
	}
	ytd := sumBetween(entries, fy.Start(), asOf)
	r.YTD = M(ytd)
	for _, e := range entries {
		if !e.day.After(asOf) {
			r.Entries++
		}
	}
	r.Projection = project(p, entries, asOf, fy, ytd)

	a := assessor{book: b, entries: entries, asOf: asOf, fy: fy, ytd: ytd, proj: r.Projection}
	r.Lines = []Line{a.registration(), a.composition(), a.einvoice()}
	r.Months = a.months()
	r.Years = a.years()
	r.Worst = StatusSettled
	for _, l := range r.Lines {
		if severity[l.Status] > severity[r.Worst] {
			r.Worst = l.Status
		}
	}
	return r
}

type assessor struct {
	book    *Book
	entries []dated
	asOf    time.Time
	fy      FY
	ytd     Paise
	proj    Projection
}

func sumBetween(entries []dated, from, to time.Time) Paise {
	var total Paise
	for _, e := range entries {
		if !e.day.Before(from) && !e.day.After(to) {
			total += e.amount
		}
	}
	return total
}

// crossing is the first day the running total for year f went above limit,
// counting entries up to and including upTo.
func crossing(entries []dated, f FY, limit Paise, upTo time.Time) time.Time {
	var running Paise
	for _, e := range entries {
		if e.day.Before(f.Start()) || e.day.After(f.End()) || e.day.After(upTo) {
			continue
		}
		running += e.amount
		if running > limit {
			return e.day
		}
	}
	return time.Time{}
}

// yearTotal is a completed year's turnover: the figure from the books if one
// was typed in, otherwise the sum of the log, otherwise unknown.
func (a assessor) yearTotal(f FY) (Paise, string, bool) {
	if v, ok := a.book.Profile.YearTotals[f.String()]; ok {
		return v, "books", true
	}
	var total Paise
	found := false
	for _, e := range a.entries {
		if FYOf(e.day) == f {
			total += e.amount
			found = true
		}
	}
	return total, "log", found
}

func project(p Profile, entries []dated, asOf time.Time, fy FY, ytd Paise) Projection {
	out := Projection{}
	remaining := int64(daysBetween(asOf, fy.End()))
	switch {
	case p.ExpectedMonthly > 0:
		out.num, out.den = int64(p.ExpectedMonthly)*12, 365
		out.Basis = fmt.Sprintf("your own forecast of %s a month", p.ExpectedMonthly)
	default:
		start := fy.Start()
		if p.ProjectionDays > 0 {
			start = addDays(asOf, -(p.ProjectionDays - 1))
		}
		var first time.Time
		for _, e := range entries {
			if !e.day.After(asOf) {
				first = e.day
				break
			}
		}
		if first.IsZero() {
			out.Basis = "no turnover logged yet"
			return out
		}
		// A monthly total is dated at the month's end, so the history it
		// covers starts on the 1st, not on the day it was written down.
		if firstMonth := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.UTC); start.Before(firstMonth) {
			start = firstMonth
		}
		days := int64(daysBetween(start, asOf) + 1)
		if days < MinProjectionDays {
			out.Basis = fmt.Sprintf("fewer than %d days of history", MinProjectionDays)
			return out
		}
		sum := sumBetween(entries, start, asOf)
		if sum <= 0 {
			out.Basis = "no positive turnover in the projection window"
			return out
		}
		out.num, out.den = int64(sum), days
		out.Basis = fmt.Sprintf("your turnover over the %d days from %s to %s", days, fmtDate(start), fmtDate(asOf))
	}
	out.Available = true
	out.PerMonth = M(Paise(mulDiv(out.num, 365, out.den*12)))
	out.ProjectedFY = M(ytd + Paise(mulDiv(out.num, remaining, out.den)))
	return out
}

// projectedCross is the day the run-rate takes turnover above limit, if that
// happens before the year ends.
func (a assessor) projectedCross(limit Paise) time.Time {
	if !a.proj.Available || a.ytd > limit {
		return time.Time{}
	}
	need := int64(limit-a.ytd) + 1
	days := mulDivUp(need, a.proj.den, a.proj.num)
	if days > int64(daysBetween(a.asOf, a.fy.End())) {
		return time.Time{}
	}
	return addDays(a.asOf, int(days))
}

// base fills the figures common to every line and grades an uncrossed line.
func (a assessor) base(key, title, rule string, limit Paise) Line {
	l := Line{
		Key:        key,
		Title:      title,
		Rule:       rule,
		Limit:      M(limit),
		LimitShort: limit.Short(),
		Turnover:   M(a.ytd),
		Headroom:   M(limit - a.ytd),
		Actions:    []string{},
	}
	if a.ytd > 0 {
		l.PercentTenths = mulDiv(int64(a.ytd), 1000, int64(limit))
	}
	if a.ytd > limit {
		l.Status = StatusCrossed
		l.CrossedOn = fmtDate(crossing(a.entries, a.fy, limit, a.asOf))
		return l
	}
	p := a.book.Profile
	pct := l.PercentTenths
	projected := a.projectedCross(limit)
	l.ProjectedOn = fmtDate(projected)
	switch {
	case pct >= int64(p.UrgentPercent)*10:
		l.Status = StatusNear
	case !projected.IsZero() && daysBetween(a.asOf, projected) <= NearDays:
		l.Status = StatusNear
	case pct >= int64(p.WatchPercent)*10 || !projected.IsZero():
		l.Status = StatusWatch
	default:
		l.Status = StatusClear
	}
	return l
}

// standing is the sentence for a line not yet crossed.
func (a assessor) standing(l Line, consequence string) string {
	s := fmt.Sprintf("%s of %s used this year (%s). %s of headroom left.",
		l.Turnover.Text, l.LimitShort, percentText(l.PercentTenths), l.Headroom.Text)
	if l.ProjectedOn != "" {
		s += fmt.Sprintf(" At your current pace you pass %s on about %s, %d days from now — %s",
			l.LimitShort, l.ProjectedOn, daysBetween(a.asOf, mustDate(l.ProjectedOn)), consequence)
	} else if a.proj.Available {
		s += fmt.Sprintf(" At your current pace you finish the year at about %s, inside the limit.", a.proj.ProjectedFY.Text)
	}
	return s
}

func (a assessor) registration() Line {
	p := a.book.Profile
	limit := p.Limits.Registration
	l := a.base("registration", "GST registration", "CGST Act 2017, s.22(1); s.25(1)", limit)

	switch {
	case p.Registered:
		l.Status = StatusSettled
		l.CrossedOn, l.ProjectedOn = "", ""
		l.Headline = "You are registered, so this limit no longer changes anything. It is shown for reference."
		return l
	case p.InterStateGoods:
		l.Status = StatusApplies
		l.CrossedOn, l.ProjectedOn = "", ""
		l.Headline = "Registration is required now, whatever your turnover: you make inter-State taxable supplies of goods (CGST Act 2017, s.24(i))."
		l.Actions = append(l.Actions, "Apply for registration on the GST portal (FORM GST REG-01).")
		return l
	}

	prev := a.fy - 1
	if total, source, known := a.yearTotal(prev); known && total > limit {
		l.Status = StatusApplies
		l.CrossedOn, l.ProjectedOn = "", ""
		l.Headline = fmt.Sprintf("Your turnover in %s was %s (%s), above %s. You became liable to register during that year.",
			prev, total, sourceText(source), l.LimitShort)
		if source == "log" {
			if d := crossing(a.entries, prev, limit, a.asOf); !d.IsZero() {
				l.CrossedOn = fmtDate(d)
				a.setDeadline(&l, d, RegistrationDays, "apply for registration (s.25(1))")
			}
		}
		l.Actions = append(l.Actions, "Apply for registration on the GST portal (FORM GST REG-01) now, and talk to a tax practitioner about the period you were liable but unregistered.")
		return l
	}

	if l.Status == StatusCrossed {
		d := mustDate(l.CrossedOn)
		l.Headline = fmt.Sprintf("Turnover passed %s on %s. You must apply for registration within %d days of that day.",
			l.LimitShort, l.CrossedOn, RegistrationDays)
		a.setDeadline(&l, d, RegistrationDays, "apply for registration (s.25(1))")
		l.Actions = append(l.Actions,
			"Apply for registration on the GST portal (FORM GST REG-01).",
			"From the effective date of registration, issue tax invoices and charge GST.")
		return l
	}
	l.Headline = a.standing(l, fmt.Sprintf("you would then have %d days to apply for registration.", RegistrationDays))
	l.Headline += " Selling goods through an e-commerce operator that collects tax at source needs registration whatever your turnover (s.24(ix))"
	if !a.asOf.Before(ecoGoodsFrom) {
		l.Headline += ", unless you sell within one State only and first get an enrolment number on the GST portal (Notification 34/2023-Central Tax)"
	}
	l.Headline += "."
	if l.Status != StatusClear {
		l.Actions = append(l.Actions,
			"Get your PAN, Aadhaar, address proof for the shop and a bank account statement ready for the registration application.",
			"Remember the limit is all-India aggregate turnover on your PAN, including exempt sales and every branch.")
	}
	return l
}

func (a assessor) composition() Line {
	l := a.compositionLine()
	p := a.book.Profile
	if p.Preset == "services" && p.Limits.Composition == ServicesComposition && !p.InterStateGoods {
		l.Notice = fmt.Sprintf("Your limit is %s, which is for a supplier of services under s.10(2A). If you run a restaurant, or sell goods with only a small part of services (%s), your limit is %s, or ₹75 lakh in some special category States. Until December 2026 this tool gave the %s limit to goods and services together.",
			ServicesComposition.Short(), smallServices, GoodsComposition.Short(), ServicesComposition.Short())
		l.NoticeLimit = GoodsComposition.Short()
		l.NoticePreset = "goods-services"
	}
	return l
}

func (a assessor) compositionLine() Line {
	p := a.book.Profile
	limit := p.Limits.Composition
	title := "Composition scheme"
	if !p.Composition {
		title = "Composition scheme — eligibility next year"
	}
	l := a.base("composition", title, "CGST Act 2017, s.10(1), s.10(2), s.10(3)", limit)
	next := a.fy + 1

	if p.InterStateGoods {
		l.Status = StatusSettled
		l.CrossedOn, l.ProjectedOn = "", ""
		l.Headline = "Composition is not open to a business that makes inter-State outward supplies of goods (CGST Act 2017, s.10(2)(c))."
		return l
	}

	if p.Composition {
		prev := a.fy - 1
		if total, source, known := a.yearTotal(prev); known && total > limit {
			l.Status = StatusApplies
			l.CrossedOn, l.ProjectedOn = "", ""
			l.Headline = fmt.Sprintf("Your turnover in %s was %s (%s), above %s, so composition was not open to you for %s.",
				prev, total, sourceText(source), l.LimitShort, a.fy)
			l.Actions = append(l.Actions, "Talk to a tax practitioner: you may need to move to the normal scheme from the start of this year.")
			return l
		}
		if l.Status == StatusCrossed {
			d := mustDate(l.CrossedOn)
			l.Headline = fmt.Sprintf("Your composition option lapsed on %s, the day turnover passed %s (s.10(3)). From that day you are under the normal scheme.",
				l.CrossedOn, l.LimitShort)
			a.setDeadline(&l, d, CompositionWithdrawalDays, "file the intimation of withdrawal, FORM GST CMP-04 (CGST Rules r.6) — check current rules")
			l.Actions = append(l.Actions,
				"Issue tax invoices, not bills of supply, for every sale from that day and charge GST at the normal rates.",
				"File the intimation of withdrawal from composition (FORM GST CMP-04).",
				"Ask your accountant about input tax credit on stock held on the day the option lapsed.")
			return l
		}
		l.Headline = a.standing(l, "the option lapses that same day and you move to the normal scheme.")
		if l.Status != StatusClear {
			l.Actions = append(l.Actions,
				"Plan the switch now: tax invoices, GST at normal rates, monthly or quarterly returns under the normal scheme.",
				"Re-price your stock: under composition you could not collect GST; under the normal scheme you must.")
		}
		return l
	}

	if l.Status == StatusCrossed {
		l.Headline = fmt.Sprintf("This year's turnover passed %s on %s, so composition will not be open to you for %s: eligibility is tested on the preceding year's turnover.",
			l.LimitShort, l.CrossedOn, next)
		return l
	}
	l.Headline = a.standing(l, fmt.Sprintf("composition would then not be open to you for %s.", next))
	eco := "supplying services through an e-commerce operator that collects tax at source. Goods sold through one are allowed within your State, and so are restaurant orders through a food app that pays the GST itself."
	if a.asOf.Before(ecoGoodsFrom) {
		eco = "selling through an e-commerce operator that collects tax at source."
	}
	l.Headline += " Turnover is only one condition: s.10(2) also rules out, among others, inter-State outward supplies and " + eco
	return l
}

func (a assessor) einvoice() Line {
	p := a.book.Profile
	limit := p.Limits.EInvoice
	l := a.base("einvoice", "E-invoicing (IRN) for B2B invoices", "CGST Rules 2017, r.48(4); Notification 13/2020-Central Tax, as amended", limit)
	next := a.fy + 1

	for f := a.fy - 1; f >= FirstGSTYear; f-- {
		total, source, known := a.yearTotal(f)
		if known && total > limit {
			l.Status = StatusApplies
			l.CrossedOn, l.ProjectedOn = "", ""
			l.Headline = fmt.Sprintf("Your turnover in %s was %s (%s), above %s. E-invoicing applies to your B2B invoices now: each must be reported to the Invoice Registration Portal and carry an IRN and QR code.",
				f, total, sourceText(source), l.LimitShort)
			l.Actions = append(l.Actions, "Report every B2B invoice to the IRP for an IRN before giving it to the buyer. Bills to consumers (B2C) are not e-invoiced.")
			if !a.fy.End().Before(selfInvoiceIRNFrom) {
				l.Actions = append(l.Actions, "From 1 January 2027"+selfInvoiceAction)
			}
			return l
		}
	}
	if l.Status == StatusCrossed {
		l.Headline = fmt.Sprintf("Turnover passed %s on %s. From 1 April (the start of %s), every B2B invoice must be reported to the Invoice Registration Portal for an IRN.",
			l.LimitShort, l.CrossedOn, next)
		l.Deadline = fmtDate(next.Start())
		l.DeadlineWhat = "e-invoicing starts for B2B invoices"
		l.Actions = append(l.Actions,
			"Check your billing software can generate e-invoices (JSON upload to the IRP) or choose one that can.",
			"Collect GSTINs of your business buyers now. Bills to consumers (B2C) are not e-invoiced.")
		if !a.fy.End().Before(selfInvoiceIRNFrom) {
			l.Actions = append(l.Actions, "From the same 1 April"+selfInvoiceAction)
		}
		return l
	}
	l.Headline = a.standing(l, fmt.Sprintf("e-invoicing would then apply to your B2B invoices from 1 April (%s).", next))
	if l.Status != StatusClear {
		l.Actions = append(l.Actions, "Check whether your billing software can produce e-invoices before you need it.")
	}
	return l
}

func (a assessor) setDeadline(l *Line, from time.Time, days int, what string) {
	deadline := addDays(from, days)
	l.Deadline = fmtDate(deadline)
	l.DeadlineWhat = what
	if late := daysBetween(deadline, a.asOf); late > 0 {
		l.Headline += fmt.Sprintf(" The deadline, %s, passed %d days ago.", l.Deadline, late)
	} else {
		l.Headline += fmt.Sprintf(" Deadline: %s, %d days from now.", l.Deadline, -late)
	}
}

func (a assessor) months() []MonthRow {
	p := a.book.Profile
	limits := []struct {
		key   string
		limit Paise
	}{
		{"registration", p.Limits.Registration},
		{"composition", p.Limits.Composition},
		{"einvoice", p.Limits.EInvoice},
	}
	var out []MonthRow
	var running Paise
	for i := 0; i < 12; i++ {
		start := a.fy.Start().AddDate(0, i, 0)
		end := start.AddDate(0, 1, -1)
		row := MonthRow{
			Month:   start.Format("2006-01"),
			Label:   start.Format("Jan 2006"),
			Future:  start.After(a.asOf),
			Crossed: []string{},
		}
		var month Paise
		for _, e := range a.entries {
			if !e.day.Before(start) && !e.day.After(end) && !e.day.After(a.asOf) {
				month += e.amount
				row.Entries++
			}
		}
		before := running
		running += month
		for _, lim := range limits {
			if before <= lim.limit && running > lim.limit {
				row.Crossed = append(row.Crossed, lim.key)
			}
		}
		row.Turnover = M(month)
		row.Cumulative = M(running)
		out = append(out, row)
	}
	return out
}

func (a assessor) years() []YearRow {
	p := a.book.Profile
	out := []YearRow{}
	for f := FirstGSTYear; f <= a.fy; f++ {
		var total Paise
		var source string
		if f == a.fy {
			total, source = a.ytd, "log, to date"
		} else {
			var known bool
			total, source, known = a.yearTotal(f)
			if !known {
				continue
			}
		}
		row := YearRow{FY: f.String(), Total: M(total), Source: source, Current: f == a.fy, Above: []string{}}
		if total > p.Limits.Registration {
			row.Above = append(row.Above, "registration")
		}
		if total > p.Limits.Composition {
			row.Above = append(row.Above, "composition")
		}
		if total > p.Limits.EInvoice {
			row.Above = append(row.Above, "einvoice")
		}
		out = append(out, row)
	}
	return out
}

func percentText(tenths int64) string {
	return fmt.Sprintf("%d.%d%%", tenths/10, tenths%10)
}

func sourceText(source string) string {
	if source == "books" {
		return "from your books"
	}
	return "from the log"
}

func mustDate(s string) time.Time {
	d, _ := ParseDate(s)
	return d
}

package watch

import (
	"strings"
	"testing"
	"time"
)

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func put(t *testing.T, b *Book, date string, amount Paise) {
	t.Helper()
	if _, err := b.Put(Entry{Date: date, Amount: amount}); err != nil {
		t.Fatal(err)
	}
}

// kirana logs ₹4 lakh a month, dated at each month end, from April 2025.
func kirana(t *testing.T, months int) *Book {
	t.Helper()
	b := NewBook()
	start := FY(2025).Start()
	for i := 0; i < months; i++ {
		end := start.AddDate(0, i+1, -1)
		put(t, b, fmtDate(end), 4*Lakh)
	}
	return b
}

func line(t *testing.T, r Report, key string) Line {
	t.Helper()
	for _, l := range r.Lines {
		if l.Key == key {
			return l
		}
	}
	t.Fatalf("no %s line", key)
	return Line{}
}

func TestWatchLineAndProjection(t *testing.T) {
	b := kirana(t, 9) // Apr..Dec, but the December total is dated 31 Dec
	r := Assess(b, day(t, "2025-12-08"))

	if r.FY != "2025-26" || r.NextFY != "2026-27" {
		t.Fatalf("FY %s next %s", r.FY, r.NextFY)
	}
	if r.YTD.Paise != 32*Lakh {
		t.Fatalf("YTD %s, want ₹32 lakh (the 31 Dec entry is after the day asked about)", r.YTD.Text)
	}
	if r.Entries != 8 {
		t.Errorf("entries counted %d, want 8", r.Entries)
	}

	reg := line(t, r, "registration")
	if reg.Status != StatusWatch || reg.PercentTenths != 800 {
		t.Fatalf("registration %s at %d‰", reg.Status, reg.PercentTenths)
	}
	if reg.Headroom.Paise != 8*Lakh {
		t.Errorf("headroom %s", reg.Headroom.Text)
	}
	// 90-day window 10 Sep–8 Dec holds the Sep, Oct and Nov totals: ₹12 lakh.
	// ₹8 lakh + 1 paisa more at 12 lakh / 90 days takes 61 days.
	if !r.Projection.Available || !strings.Contains(r.Projection.Basis, "90 days") {
		t.Fatalf("projection %+v", r.Projection)
	}
	if reg.ProjectedOn != "2026-02-07" {
		t.Errorf("projected crossing %s, want 2026-02-07", reg.ProjectedOn)
	}
	// 12 lakh × 365 / (90 × 12) = ₹4,05,555.55 a month.
	if r.Projection.PerMonth.Paise != 40555555 {
		t.Errorf("per month %s", r.Projection.PerMonth.Text)
	}
	// 32 lakh + 12 lakh × 113 / 90 (113 days left after 8 Dec).
	if r.Projection.ProjectedFY.Paise != 32*Lakh+Paise(mulDiv(int64(12*Lakh), 113, 90)) {
		t.Errorf("projected FY %s", r.Projection.ProjectedFY.Text)
	}
	if !strings.Contains(reg.Headline, "2026-02-07") {
		t.Errorf("headline does not name the projected day: %s", reg.Headline)
	}

	comp := line(t, r, "composition")
	if comp.Status != StatusClear {
		t.Errorf("composition %s (32 lakh of 1.5 crore, projected ~46 lakh)", comp.Status)
	}
	if r.Worst != StatusWatch {
		t.Errorf("worst %s", r.Worst)
	}
}

func TestRegistrationCrossedSetsThirtyDayDeadline(t *testing.T) {
	b := kirana(t, 8)
	put(t, b, "2025-12-05", 9*Lakh) // 32 + 9 = 41 lakh
	r := Assess(b, day(t, "2025-12-08"))
	reg := line(t, r, "registration")
	if reg.Status != StatusCrossed || reg.CrossedOn != "2025-12-05" {
		t.Fatalf("%s on %s", reg.Status, reg.CrossedOn)
	}
	if reg.Deadline != "2026-01-04" {
		t.Errorf("deadline %s, want 30 days after 5 Dec", reg.Deadline)
	}
	if !strings.Contains(reg.Headline, "27 days from now") {
		t.Errorf("headline: %s", reg.Headline)
	}

	late := Assess(b, day(t, "2026-01-10"))
	if !strings.Contains(line(t, late, "registration").Headline, "passed 6 days ago") {
		t.Errorf("overdue headline: %s", line(t, late, "registration").Headline)
	}
	if len(r.Months) != 12 || strings.Join(r.Months[8].Crossed, ",") != "registration" {
		t.Errorf("December should show the registration crossing: %+v", r.Months[8])
	}
}

func TestExactlyAtTheLimitIsNotCrossed(t *testing.T) {
	b := NewBook()
	put(t, b, "2025-06-30", 40*Lakh)
	reg := line(t, Assess(b, day(t, "2025-07-01")), "registration")
	if reg.Status == StatusCrossed {
		t.Fatal("s.22 bites when turnover exceeds the limit, not when it equals it")
	}
	if reg.Status != StatusNear {
		t.Errorf("100%% of the limit should be near, got %s", reg.Status)
	}
	put(t, b, "2025-07-01", 1)
	if got := line(t, Assess(b, day(t, "2025-07-01")), "registration"); got.Status != StatusCrossed {
		t.Errorf("one paisa over: %s", got.Status)
	}
}

func TestRegisteredAndInterState(t *testing.T) {
	b := kirana(t, 12)
	b.Profile.Registered = true
	if got := line(t, Assess(b, day(t, "2026-03-31")), "registration"); got.Status != StatusSettled {
		t.Errorf("registered: %s", got.Status)
	}

	b = NewBook()
	b.Profile.InterStateGoods = true
	r := Assess(b, day(t, "2025-05-01"))
	if got := line(t, r, "registration"); got.Status != StatusApplies || !strings.Contains(got.Headline, "s.24") {
		t.Errorf("inter-State, unregistered: %s %s", got.Status, got.Headline)
	}
	if got := line(t, r, "composition"); got.Status != StatusSettled || !strings.Contains(got.Headline, "10(2)(c)") {
		t.Errorf("inter-State composition: %s %s", got.Status, got.Headline)
	}
}

func TestPreviousYearOverRegistrationLimit(t *testing.T) {
	b := NewBook()
	put(t, b, "2024-10-31", 25*Lakh)
	put(t, b, "2025-02-28", 20*Lakh) // FY 2024-25 crosses ₹40 lakh on 28 Feb 2025
	r := Assess(b, day(t, "2025-04-10"))
	reg := line(t, r, "registration")
	if reg.Status != StatusApplies || reg.CrossedOn != "2025-02-28" || reg.Deadline != "2025-03-30" {
		t.Fatalf("%s crossed %s deadline %s", reg.Status, reg.CrossedOn, reg.Deadline)
	}
	if len(r.Years) != 2 || r.Years[0].FY != "2024-25" || r.Years[0].Source != "log" {
		t.Errorf("years %+v", r.Years)
	}

	// A figure from the books wins over the log.
	b.Profile.YearTotals["2024-25"] = 30 * Lakh
	if got := line(t, Assess(b, day(t, "2025-04-10")), "registration"); got.Status == StatusApplies {
		t.Errorf("books say ₹30 lakh: %s", got.Status)
	}
}

func TestCompositionLapses(t *testing.T) {
	b := NewBook()
	b.Profile.Registered = true
	b.Profile.Composition = true
	put(t, b, "2025-09-30", 140*Lakh)
	r := Assess(b, day(t, "2025-10-15"))
	comp := line(t, r, "composition")
	if comp.Status != StatusNear || comp.Title != "Composition scheme" {
		t.Fatalf("93%%: %s %q", comp.Status, comp.Title)
	}
	put(t, b, "2025-10-20", 11*Lakh)
	comp = line(t, Assess(b, day(t, "2025-10-21")), "composition")
	if comp.Status != StatusCrossed || comp.CrossedOn != "2025-10-20" || comp.Deadline != "2025-10-27" {
		t.Fatalf("%s on %s deadline %s", comp.Status, comp.CrossedOn, comp.Deadline)
	}
	if !strings.Contains(comp.Headline, "lapsed") || !strings.Contains(comp.DeadlineWhat, "CMP-04") {
		t.Errorf("headline %q / %q", comp.Headline, comp.DeadlineWhat)
	}

	// Next year, the year before was over the limit: not open at all.
	next := line(t, Assess(b, day(t, "2026-05-01")), "composition")
	if next.Status != StatusApplies {
		t.Errorf("following year: %s", next.Status)
	}
}

func TestCompositionEligibilityWhenNotOpted(t *testing.T) {
	b := NewBook()
	put(t, b, "2025-11-30", 160*Lakh)
	comp := line(t, Assess(b, day(t, "2025-12-01")), "composition")
	if comp.Status != StatusCrossed || !strings.Contains(comp.Headline, "2026-27") {
		t.Errorf("%s: %s", comp.Status, comp.Headline)
	}
}

func TestEInvoice(t *testing.T) {
	b := NewBook()
	b.Profile.Registered = true
	b.Profile.YearTotals["2022-23"] = 5 * Crore // equal is not above
	r := Assess(b, day(t, "2025-06-01"))
	if got := line(t, r, "einvoice"); got.Status != StatusClear {
		t.Fatalf("exactly ₹5 crore: %s", got.Status)
	}
	b.Profile.YearTotals["2019-20"] = 5*Crore + Rupee
	got := line(t, Assess(b, day(t, "2025-06-01")), "einvoice")
	if got.Status != StatusApplies || !strings.Contains(got.Headline, "2019-20") {
		t.Fatalf("any preceding year since 2017-18 counts: %s %s", got.Status, got.Headline)
	}

	b = NewBook()
	b.Profile.Registered = true
	put(t, b, "2025-08-31", 3*Crore)
	put(t, b, "2026-01-31", 3*Crore)
	got = line(t, Assess(b, day(t, "2026-02-01")), "einvoice")
	if got.Status != StatusCrossed || got.CrossedOn != "2026-01-31" || got.Deadline != "2026-04-01" {
		t.Fatalf("%s on %s from %s", got.Status, got.CrossedOn, got.Deadline)
	}
	// From 1 April the crossing year is a preceding year.
	if got := line(t, Assess(b, day(t, "2026-04-01")), "einvoice"); got.Status != StatusApplies {
		t.Errorf("next year: %s", got.Status)
	}
}

func TestForecastReplacesRunRate(t *testing.T) {
	b := NewBook()
	b.Profile.ExpectedMonthly = 5 * Lakh
	r := Assess(b, day(t, "2025-04-01"))
	if !r.Projection.Available || !strings.Contains(r.Projection.Basis, "forecast") {
		t.Fatalf("%+v", r.Projection)
	}
	// ₹40 lakh + 1 paisa at 60 lakh / 365 days: 244 days after 1 Apr.
	if got := line(t, r, "registration").ProjectedOn; got != "2025-12-01" {
		t.Errorf("projected %s", got)
	}
}

func TestProjectionNeedsHistory(t *testing.T) {
	b := NewBook()
	put(t, b, "2025-04-03", 50_000*Rupee)
	r := Assess(b, day(t, "2025-04-10"))
	if r.Projection.Available {
		t.Errorf("10 days of history should not project: %+v", r.Projection)
	}
	if line(t, r, "registration").ProjectedOn != "" {
		t.Error("no projection, no projected crossing")
	}
	if Assess(NewBook(), day(t, "2025-04-10")).Projection.Available {
		t.Error("an empty log cannot project")
	}
}

func TestSinceStartOfYearWindowAndCreditNotes(t *testing.T) {
	b := NewBook()
	b.Profile.ProjectionDays = 0
	put(t, b, "2025-04-30", 3*Lakh)
	put(t, b, "2025-05-31", 3*Lakh)
	put(t, b, "2025-05-31", -Lakh) // credit note
	r := Assess(b, day(t, "2025-05-31"))
	if r.YTD.Paise != 5*Lakh {
		t.Fatalf("YTD %s", r.YTD.Text)
	}
	if !strings.Contains(r.Projection.Basis, "61 days") {
		t.Errorf("basis %s", r.Projection.Basis)
	}
}

func TestNegativeTotalDoesNotBreakPercent(t *testing.T) {
	b := NewBook()
	put(t, b, "2025-04-05", -Lakh)
	reg := line(t, Assess(b, day(t, "2025-04-30")), "registration")
	if reg.PercentTenths != 0 || reg.Status != StatusClear {
		t.Errorf("%d %s", reg.PercentTenths, reg.Status)
	}
}

func TestProfileValidate(t *testing.T) {
	ok := DefaultProfile()
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []func(p *Profile){
		func(p *Profile) { p.Limits.Registration = 0 },
		func(p *Profile) { p.WatchPercent = 95 },
		func(p *Profile) { p.UrgentPercent = 100 },
		func(p *Profile) { p.ProjectionDays = 400 },
		func(p *Profile) { p.Composition = true },
		func(p *Profile) { p.YearTotals["2016-17"] = Lakh },
		func(p *Profile) { p.YearTotals["nonsense"] = Lakh },
		func(p *Profile) { p.ExpectedMonthly = -1 },
	}
	for i, mutate := range bad {
		p := DefaultProfile()
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("case %d should be refused", i)
		}
	}
	for _, pr := range Presets() {
		p := DefaultProfile()
		p.Limits = pr.Limits
		if err := p.Validate(); err != nil {
			t.Errorf("preset %s: %v", pr.Key, err)
		}
	}
}

// Goods sold through an e-commerce operator stopped ruling composition out on
// 1 October 2023. Services still do.
func TestEcommerceBarByDate(t *testing.T) {
	b := NewBook()
	put(t, b, "2023-04-30", 5*Lakh)
	for asOf, goodsAllowed := range map[string]bool{"2023-09-30": false, "2023-10-01": true, "2026-12-22": true} {
		got := line(t, Assess(b, day(t, asOf)), "composition").Headline
		if strings.Contains(got, "Goods sold through one are allowed") != goodsAllowed || !strings.Contains(got, "e-commerce operator") {
			t.Errorf("%s: %s", asOf, got)
		}
	}
}

func TestPresetCompositionLimits(t *testing.T) {
	for key, want := range map[string]Paise{"goods": 150 * Lakh, "goods-20": 150 * Lakh, "goods-services": 150 * Lakh, "services": 50 * Lakh, "special": 75 * Lakh} {
		pr, ok := PresetByKey(key)
		if !ok || pr.Limits.Composition != want {
			t.Errorf("%s: %v %s", key, ok, pr.Limits.Composition)
		}
	}
	if pr, _ := PresetByKey("goods-services"); pr.Limits.Registration != 20*Lakh {
		t.Errorf("goods-services registration %s", pr.Limits.Registration)
	}
}

// Someone who took the old preset keeps ₹50 lakh until they say otherwise.
func TestSavedServicesLimitIsQuestionedNotChanged(t *testing.T) {
	b := NewBook()
	pr, _ := PresetByKey("services")
	b.Profile.Preset, b.Profile.Limits = pr.Key, pr.Limits
	put(t, b, "2025-11-30", 60*Lakh)
	got := line(t, Assess(b, day(t, "2025-12-01")), "composition")
	if got.Status != StatusCrossed || got.Limit.Paise != 50*Lakh || got.NoticePreset != "goods-services" || !strings.Contains(got.Notice, "restaurant") {
		t.Errorf("%+v", got)
	}
	b.Profile.Limits.Composition = 150 * Lakh
	if got = line(t, Assess(b, day(t, "2025-12-01")), "composition"); got.Notice != "" || got.Status == StatusCrossed {
		t.Errorf("after the change: %+v", got)
	}
	if got = line(t, Assess(NewBook(), day(t, "2025-12-01")), "composition"); got.Notice != "" {
		t.Errorf("goods preset: %s", got.Notice)
	}
}

// "Clear" on turnover is no comfort to a shop that sells goods on a marketplace.
func TestRegistrationNamesMarketplaceSales(t *testing.T) {
	b := NewBook()
	put(t, b, "2023-04-30", 5*Lakh)
	for asOf, enrol := range map[string]bool{"2023-09-30": false, "2023-10-01": true} {
		got := line(t, Assess(b, day(t, asOf)), "registration").Headline
		if !strings.Contains(got, "s.24(ix)") || strings.Contains(got, "enrolment number") != enrol {
			t.Errorf("%s: %s", asOf, got)
		}
	}
}

// From 1 January 2027 e-invoicing is not only for invoices to business buyers.
func TestSelfInvoicesNeedAnIRNFrom2027(t *testing.T) {
	applies := NewBook()
	applies.Profile.YearTotals["2024-25"] = 6 * Crore
	for asOf, want := range map[string]bool{"2026-03-31": false, "2026-12-22": true, "2027-01-01": true} {
		if got := line(t, Assess(applies, day(t, asOf)), "einvoice"); strings.Contains(strings.Join(got.Actions, " "), "self-invoices") != want {
			t.Errorf("applies, %s: %v", asOf, got.Actions)
		}
	}
	b := NewBook()
	put(t, b, "2026-06-30", 6*Crore)
	got := line(t, Assess(b, day(t, "2026-12-22")), "einvoice")
	if said := strings.Join(got.Actions, " "); got.Status != StatusCrossed || !strings.Contains(said, "From the same 1 April your own self-invoices") || strings.Contains(said, "only to B2B") {
		t.Errorf("crossed: %s %v", got.Status, got.Actions)
	}
}

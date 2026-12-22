package watch

import (
	"errors"
	"fmt"
	"sort"
)

// Limits are the figures the turnover log is measured against. Every one is
// editable, because several of them differ by State or by what the business
// supplies, and all of them have been changed by notification before.
type Limits struct {
	// Registration: aggregate turnover in a financial year above which a
	// supplier must register (CGST Act 2017, s.22(1)).
	Registration Paise `json:"registration"`
	// Composition: aggregate turnover above which the composition option is
	// not open, and during the year lapses (CGST Act 2017, s.10(1), s.10(3)).
	Composition Paise `json:"composition"`
	// EInvoice: aggregate turnover in any preceding financial year above which
	// B2B invoices must be reported for an IRN (CGST Rules 2017, r.48(4)).
	EInvoice Paise `json:"einvoice"`
	// EWayInterState and EWayIntraState: consignment value above which goods
	// may not move without an e-way bill (CGST Rules 2017, r.138). A State can
	// set a different figure for movement within it.
	EWayInterState Paise `json:"ewayInterState"`
	EWayIntraState Paise `json:"ewayIntraState"`
}

// Preset is a named starting set of limits.
type Preset struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Note   string `json:"note"`
	Limits Limits `json:"limits"`
}

// Composition limits. GoodsComposition is for goods and restaurants: s.10(1)
// with Notification 14/2019-Central Tax, from 1 April 2019. ServicesComposition
// is for other services under s.10(2A).
const (
	GoodsComposition    = 150 * Lakh
	ServicesComposition = 50 * Lakh
)

// smallServices is how much services a goods dealer may supply and stay under
// s.10(1): its second proviso, from 1 February 2019.
const smallServices = "up to 10% of last year's turnover in the State, or ₹5 lakh if that is more"

func withThresholds(reg, comp Paise) Limits {
	return Limits{
		Registration:   reg,
		Composition:    comp,
		EInvoice:       5 * Crore,
		EWayInterState: 50_000 * Rupee,
		EWayIntraState: 50_000 * Rupee,
	}
}

// Presets are starting points. None of them names a State: which States kept
// which figure has changed over time and is for the owner to confirm.
func Presets() []Preset {
	return []Preset{
		{
			Key:    "goods",
			Label:  "Goods only, most States",
			Note:   "₹40 lakh registration limit for suppliers exclusively of goods (Notification 10/2019-Central Tax), ₹1.5 crore composition limit. Not available to suppliers of ice cream, pan masala or tobacco, and not adopted by every State — check current rules.",
			Limits: withThresholds(40*Lakh, GoodsComposition),
		},
		{
			Key:    "goods-20",
			Label:  "Goods only, a State that kept ₹20 lakh",
			Note:   "Some States did not adopt the ₹40 lakh limit for goods. Check which figure your State applies.",
			Limits: withThresholds(20*Lakh, GoodsComposition),
		},
		{
			Key:    "goods-services",
			Label:  "Restaurant, or goods with a small part of services",
			Note:   "₹20 lakh registration limit (CGST Act s.22(1)), ₹1.5 crore composition limit (s.10(1)). For a restaurant, or a goods dealer whose other services are " + smallServices + " — check current rules.",
			Limits: withThresholds(20*Lakh, GoodsComposition),
		},
		{
			Key:    "services",
			Label:  "Services, or goods with more services than that",
			Note:   "₹20 lakh registration limit (CGST Act s.22(1)). Composition for a supplier of services under s.10(2A) has a lower limit, set here at ₹50 lakh — check current rules.",
			Limits: withThresholds(20*Lakh, ServicesComposition),
		},
		{
			Key:    "special",
			Label:  "Special category State, lower limits",
			Note:   "A few special category States have a ₹10 lakh registration limit (s.22(1) proviso) and a ₹75 lakh composition limit for goods and restaurants. Services under s.10(2A) have ₹50 lakh there too. Which States, and which figure, is for you to check.",
			Limits: withThresholds(10*Lakh, 75*Lakh),
		},
	}
}

// PresetByKey finds a preset.
func PresetByKey(key string) (Preset, bool) {
	for _, p := range Presets() {
		if p.Key == key {
			return p, true
		}
	}
	return Preset{}, false
}

// Profile is what the tool knows about the business besides its turnover.
type Profile struct {
	BusinessName string `json:"businessName"`
	Preset       string `json:"preset"`
	Limits       Limits `json:"limits"`

	// Registered: already holds a GST registration.
	Registered bool `json:"registered"`
	// Composition: has opted for the composition scheme.
	Composition bool `json:"composition"`
	// InterStateGoods: makes inter-State taxable supplies of goods, which
	// requires registration whatever the turnover (CGST Act s.24(i)).
	InterStateGoods bool `json:"interStateGoods"`

	// WatchPercent and UrgentPercent are the two early-warning lines, as a
	// percentage of each limit.
	WatchPercent  int `json:"watchPercent"`
	UrgentPercent int `json:"urgentPercent"`

	// ProjectionDays is the trailing window the run-rate is taken over; 0
	// means "since the start of the financial year".
	ProjectionDays int `json:"projectionDays"`
	// ExpectedMonthly, when above zero, replaces the run-rate with the
	// owner's own forecast of monthly turnover.
	ExpectedMonthly Paise `json:"expectedMonthly"`

	// YearTotals are full-year aggregate turnovers typed in from the books,
	// keyed "2024-25". A figure here wins over the log for that year.
	YearTotals map[string]Paise `json:"yearTotals"`
}

// DefaultProfile is a goods-only retailer, not yet registered.
func DefaultProfile() Profile {
	p, _ := PresetByKey("goods")
	return Profile{
		Preset:         p.Key,
		Limits:         p.Limits,
		WatchPercent:   75,
		UrgentPercent:  90,
		ProjectionDays: 90,
		YearTotals:     map[string]Paise{},
	}
}

// Validate refuses a profile the assessment could not make sense of.
func (p Profile) Validate() error {
	l := p.Limits
	for _, f := range []struct {
		name string
		v    Paise
	}{
		{"registration limit", l.Registration},
		{"composition limit", l.Composition},
		{"e-invoice limit", l.EInvoice},
		{"inter-State e-way bill limit", l.EWayInterState},
		{"intra-State e-way bill limit", l.EWayIntraState},
	} {
		if f.v <= 0 || f.v > MaxAmount {
			return fmt.Errorf("the %s must be a positive amount", f.name)
		}
	}
	if p.WatchPercent < 1 || p.WatchPercent > 99 || p.UrgentPercent < 1 || p.UrgentPercent > 99 {
		return errors.New("the warning lines must be between 1 and 99 per cent")
	}
	if p.WatchPercent >= p.UrgentPercent {
		return errors.New("the first warning line must be lower than the second")
	}
	if p.ProjectionDays < 0 || p.ProjectionDays > 366 {
		return errors.New("the projection window must be between 0 and 366 days")
	}
	if p.ExpectedMonthly < 0 || p.ExpectedMonthly > MaxAmount {
		return errors.New("the expected monthly turnover cannot be negative")
	}
	if p.Composition && !p.Registered {
		return errors.New("composition is an option for a registered person: tick registered first")
	}
	for label, total := range p.YearTotals {
		f, err := ParseFY(label)
		if err != nil {
			return err
		}
		if f < FirstGSTYear {
			return fmt.Errorf("%s is before GST began; only 2017-18 onwards counts", label)
		}
		if total < 0 || total > MaxAmount {
			return fmt.Errorf("the turnover for %s must be zero or more", label)
		}
	}
	return nil
}

// Normalise fills anything an older or hand-edited file left out.
func (p *Profile) Normalise() {
	def := DefaultProfile()
	if p.Limits == (Limits{}) {
		p.Limits = def.Limits
		p.Preset = def.Preset
	}
	if p.WatchPercent == 0 && p.UrgentPercent == 0 {
		p.WatchPercent, p.UrgentPercent = def.WatchPercent, def.UrgentPercent
	}
	if p.YearTotals == nil {
		p.YearTotals = map[string]Paise{}
	}
	// Keys are re-written in the canonical "2024-25" form.
	clean := make(map[string]Paise, len(p.YearTotals))
	for label, v := range p.YearTotals {
		if f, err := ParseFY(label); err == nil {
			clean[f.String()] = v
		}
	}
	p.YearTotals = clean
}

// yearTotalLabels lists the typed-in years, oldest first.
func (p Profile) yearTotalYears() []FY {
	var out []FY
	for label := range p.YearTotals {
		if f, err := ParseFY(label); err == nil {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

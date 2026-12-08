package watch

import (
	"errors"
	"fmt"
	"strings"
)

// Consignment is one movement of goods, as the e-way bill rule measures it.
type Consignment struct {
	Label string `json:"label"`
	// Taxable is the value of the taxable goods (CGST Act s.15 value).
	Taxable Paise `json:"taxable"`
	// Tax is the CGST, SGST/UTGST, IGST and cess charged on them.
	Tax Paise `json:"tax"`
	// Exempt is the value of exempt goods on the same invoice, which the
	// consignment value leaves out.
	Exempt     Paise `json:"exempt"`
	InterState bool  `json:"interState"`
}

// EWayResult is the verdict on one consignment.
type EWayResult struct {
	Label       string `json:"label"`
	Value       Money  `json:"value"`
	Limit       Money  `json:"limit"`
	InterState  bool   `json:"interState"`
	Required    bool   `json:"required"`
	Near        bool   `json:"near"`
	Headroom    Money  `json:"headroom"`
	Explanation string `json:"explanation"`
}

// ConsignmentValue follows the explanation in CGST Rules 2017, r.138: the
// value of the goods with the tax charged on them, leaving out the value of
// exempt goods billed on the same invoice.
func ConsignmentValue(c Consignment) Paise { return c.Taxable + c.Tax }

// CheckConsignment applies the e-way bill rule: goods whose consignment value
// exceeds the limit may not move without one.
func CheckConsignment(c Consignment, limits Limits, watchPercent int) (EWayResult, error) {
	if c.Taxable < 0 || c.Tax < 0 || c.Exempt < 0 {
		return EWayResult{}, errors.New("consignment values cannot be negative")
	}
	if c.Taxable+c.Tax+c.Exempt == 0 {
		return EWayResult{}, errors.New("a consignment needs a value")
	}
	if c.Taxable > MaxAmount || c.Tax > MaxAmount || c.Exempt > MaxAmount {
		return EWayResult{}, errors.New("that consignment value is too large")
	}
	limit, where := limits.EWayIntraState, "within the State"
	if c.InterState {
		limit, where = limits.EWayInterState, "between States"
	}
	value := ConsignmentValue(c)
	res := EWayResult{
		Label:      strings.TrimSpace(c.Label),
		Value:      M(value),
		Limit:      M(limit),
		InterState: c.InterState,
		Required:   value > limit,
		Headroom:   M(limit - value),
	}
	res.Near = !res.Required && mulDiv(int64(value), 100, int64(limit)) >= int64(watchPercent)
	switch {
	case res.Required:
		res.Explanation = fmt.Sprintf("Consignment value %s is above %s for movement %s: generate an e-way bill before the goods move.", res.Value.Text, limit.Short(), where)
	case res.Near:
		res.Explanation = fmt.Sprintf("Consignment value %s is close to %s. Adding goods to this load would need an e-way bill.", res.Value.Text, limit.Short())
	default:
		res.Explanation = fmt.Sprintf("Consignment value %s is within %s for movement %s: no e-way bill needed on value.", res.Value.Text, limit.Short(), where)
	}
	if c.Exempt > 0 {
		res.Explanation += fmt.Sprintf(" Exempt goods of %s on the same invoice are left out of the value.", c.Exempt)
	}
	return res, nil
}

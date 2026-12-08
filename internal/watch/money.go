// Package watch holds the rules of Threshold Watch: rupee amounts in exact
// paise, the Indian financial year, the turnover log, and the assessment of
// that log against the GST registration, composition and e-invoice limits and
// the e-way bill consignment rule. It has no I/O and no clock of its own: the
// caller passes the date being asked about.
package watch

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Paise is an amount of money in whole paise. All arithmetic on money in this
// tool is integer arithmetic on paise; no rupee figure ever passes through a
// binary float.
type Paise int64

const (
	Rupee Paise = 100
	Lakh  Paise = 100_000 * Rupee
	Crore Paise = 100 * Lakh
)

// MaxAmount bounds any single figure the tool accepts: ₹1,00,000 crore. It is
// far above any business this tool is meant for and keeps every sum and every
// percentage comfortably inside int64.
const MaxAmount Paise = 100_000 * Crore

// ParseRupees reads an amount the way people type it: "1,23,456.50",
// "₹ 40,00,000", "Rs. 500", "40L", "40 lakh", "1.5cr", "1.5 crore". A leading
// minus is allowed (callers that need a positive figure check for it). More
// precision than one paisa is refused rather than rounded.
func ParseRupees(raw string) (Paise, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, errors.New("an amount is required")
	}
	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = strings.TrimSpace(s[1:])
	}
	for _, prefix := range []string{"₹", "rs.", "rs", "inr"} {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimSpace(s[len(prefix):])
			break
		}
	}
	unit := Rupee
	for _, suffix := range []struct {
		text  string
		scale Paise
	}{
		{"crores", Crore}, {"crore", Crore}, {"cr", Crore},
		{"lakhs", Lakh}, {"lakh", Lakh}, {"lacs", Lakh}, {"lac", Lakh}, {"l", Lakh},
	} {
		if strings.HasSuffix(s, suffix.text) {
			unit = suffix.scale
			s = strings.TrimSpace(strings.TrimSuffix(s, suffix.text))
			break
		}
	}
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}

	whole, frac, hasPoint := strings.Cut(s, ".")
	if whole == "" && (!hasPoint || frac == "") {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	digits := whole + frac
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not an amount", raw)
		}
	}
	if len(digits) > 18 {
		return 0, fmt.Errorf("%q is too large", raw)
	}

	// value = digits × unit ÷ 10^len(frac), which must come out in whole paise.
	n := new(big.Int)
	n.SetString(digits, 10)
	n.Mul(n, big.NewInt(int64(unit)))
	div := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(frac))), nil)
	q, r := new(big.Int).QuoRem(n, div, new(big.Int))
	if r.Sign() != 0 {
		return 0, fmt.Errorf("%q has more precision than one paisa", raw)
	}
	if !q.IsInt64() || Paise(q.Int64()) > MaxAmount {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	p := Paise(q.Int64())
	if negative {
		p = -p
	}
	return p, nil
}

// String formats with Indian digit grouping: ₹1,23,45,678.90. Whole-rupee
// amounts drop the paise.
func (p Paise) String() string {
	sign := ""
	v := int64(p)
	if v < 0 {
		sign = "-"
		v = -v
	}
	rupees, paise := v/100, v%100
	out := sign + "₹" + groupIndian(rupees)
	if paise != 0 {
		out += fmt.Sprintf(".%02d", paise)
	}
	return out
}

// Short names a round figure the way it is spoken: ₹40 lakh, ₹1.5 crore,
// ₹50,000. Anything that does not come out exactly falls back to String.
func (p Paise) Short() string {
	if p <= 0 {
		return p.String()
	}
	if s, ok := inUnits(p, Crore, "crore"); ok {
		return s
	}
	if s, ok := inUnits(p, Lakh, "lakh"); ok {
		return s
	}
	return p.String()
}

func inUnits(p, unit Paise, name string) (string, bool) {
	// Exact to two decimals of the unit, and at least one whole unit.
	if p < unit || p%(unit/100) != 0 {
		return "", false
	}
	hundredths := int64(p / (unit / 100))
	whole, frac := hundredths/100, hundredths%100
	text := "₹" + groupIndian(whole)
	switch {
	case frac == 0:
	case frac%10 == 0:
		text += fmt.Sprintf(".%d", frac/10)
	default:
		text += fmt.Sprintf(".%02d", frac)
	}
	return text + " " + name, true
}

// Plain is the amount as a bare decimal in rupees, for CSV files and form
// fields: 123456.5 → "123456.50", whole rupees → "123456".
func (p Paise) Plain() string {
	sign := ""
	v := int64(p)
	if v < 0 {
		sign = "-"
		v = -v
	}
	if v%100 == 0 {
		return fmt.Sprintf("%s%d", sign, v/100)
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

func groupIndian(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}

// Money is an amount as the interface wants it: exact paise and the formatted
// text side by side, so the browser never has to do rupee arithmetic.
type Money struct {
	Paise Paise  `json:"paise"`
	Text  string `json:"text"`
}

// M wraps an amount for output.
func M(p Paise) Money { return Money{Paise: p, Text: p.String()} }

// mulDiv returns a×b÷c rounded down, without overflow. c must be positive.
func mulDiv(a, b, c int64) int64 {
	n := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	return new(big.Int).Div(n, big.NewInt(c)).Int64()
}

// mulDivUp is mulDiv rounded up, for "how many days until" questions.
func mulDivUp(a, b, c int64) int64 {
	n := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	n.Add(n, big.NewInt(c-1))
	return new(big.Int).Div(n, big.NewInt(c)).Int64()
}

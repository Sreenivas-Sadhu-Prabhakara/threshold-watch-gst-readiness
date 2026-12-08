package watch

import (
	"testing"
	"time"
)

func TestParseRupees(t *testing.T) {
	cases := []struct {
		in   string
		want Paise
	}{
		{"500", 500 * Rupee},
		{"1,23,456.50", 12345650},
		{"₹ 40,00,000", 40 * Lakh},
		{"Rs. 500", 500 * Rupee},
		{"INR 7", 7 * Rupee},
		{"40L", 40 * Lakh},
		{"40 lakh", 40 * Lakh},
		{"2.5 lakhs", 250_000 * Rupee},
		{"1.5cr", 150 * Lakh},
		{"1.5 crore", 150 * Lakh},
		{"5 Cr", 5 * Crore},
		{"0.01", 1},
		{".5", 50},
		{"-1,000", -1000 * Rupee},
		{"12.", 12 * Rupee},
	}
	for _, c := range cases {
		got, err := ParseRupees(c.in)
		if err != nil {
			t.Errorf("ParseRupees(%q) error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseRupees(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseRupeesRefuses(t *testing.T) {
	for _, in := range []string{"", "abc", "1.234", "12a", "₹", ".", "1.5.6", "1e5", "99999999999999999999", "200000 crore", "0.0000000001cr"} {
		if _, err := ParseRupees(in); err == nil {
			t.Errorf("ParseRupees(%q) should fail", in)
		}
	}
}

func TestFormatting(t *testing.T) {
	cases := []struct {
		p           Paise
		full, short string
	}{
		{0, "₹0", "₹0"},
		{999 * Rupee, "₹999", "₹999"},
		{1000 * Rupee, "₹1,000", "₹1,000"},
		{50_000 * Rupee, "₹50,000", "₹50,000"},
		{40 * Lakh, "₹40,00,000", "₹40 lakh"},
		{150 * Lakh, "₹1,50,00,000", "₹1.5 crore"},
		{5 * Crore, "₹5,00,00,000", "₹5 crore"},
		{12345678901, "₹12,34,56,789.01", "₹12,34,56,789.01"},
		{-150050, "-₹1,500.50", "-₹1,500.50"},
		{Lakh + Lakh/4, "₹1,25,000", "₹1.25 lakh"},
		{1000 * Crore, "₹10,00,00,00,000", "₹1,000 crore"},
	}
	for _, c := range cases {
		if got := c.p.String(); got != c.full {
			t.Errorf("String(%d) = %q, want %q", c.p, got, c.full)
		}
		if got := c.p.Short(); got != c.short {
			t.Errorf("Short(%d) = %q, want %q", c.p, got, c.short)
		}
	}
}

func TestPlainRoundTrips(t *testing.T) {
	for _, p := range []Paise{0, 1, 99, 100, 12345650, -250, 5 * Crore} {
		back, err := ParseRupees(p.Plain())
		if err != nil || back != p {
			t.Errorf("%d → %q → %d (%v)", p, p.Plain(), back, err)
		}
	}
}

func TestFinancialYear(t *testing.T) {
	d := func(s string) time.Time { v, _ := ParseDate(s); return v }
	if got := FYOf(d("2026-03-31")); got != 2025 {
		t.Errorf("31 Mar 2026 is in FY %d", got)
	}
	if got := FYOf(d("2026-04-01")); got != 2026 {
		t.Errorf("1 Apr 2026 is in FY %d", got)
	}
	if FY(2025).String() != "2025-26" || FY(2099).String() != "2099-00" {
		t.Errorf("labels: %s %s", FY(2025), FY(2099))
	}
	if FY(2023).Days() != 366 || FY(2024).Days() != 365 {
		t.Errorf("FY 2023-24 holds 29 Feb 2024: %d, FY 2024-25: %d", FY(2023).Days(), FY(2024).Days())
	}
	for _, in := range []string{"2025-26", "2025", "2025-2026"} {
		if f, err := ParseFY(in); err != nil || f != 2025 {
			t.Errorf("ParseFY(%q) = %d, %v", in, f, err)
		}
	}
	for _, in := range []string{"2025-27", "25-26", "x", ""} {
		if _, err := ParseFY(in); err == nil {
			t.Errorf("ParseFY(%q) should fail", in)
		}
	}
	if _, err := ParseDate("2026-02-30"); err == nil {
		t.Error("30 February is not a date")
	}
}

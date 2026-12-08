package watch

import (
	"bytes"
	"strings"
	"testing"
)

func TestPutEditRemove(t *testing.T) {
	b := NewBook()
	a, err := b.Put(Entry{Date: "2025-05-02", Amount: 1000 * Rupee, Note: "  May   week 1 "})
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != 1 || a.Note != "May week 1" {
		t.Fatalf("%+v", a)
	}
	if _, err := b.Put(Entry{Date: "2025-04-02", Amount: 500 * Rupee}); err != nil {
		t.Fatal(err)
	}
	if b.Entries[0].Date != "2025-04-02" {
		t.Error("log is kept in date order")
	}
	a.Amount = 2000 * Rupee
	if _, err := b.Put(a); err != nil || b.Entries[1].Amount != 2000*Rupee {
		t.Fatalf("edit: %v %+v", err, b.Entries)
	}
	if _, err := b.Put(Entry{ID: 99, Date: "2025-05-02", Amount: 1}); err == nil {
		t.Error("editing a missing entry should fail")
	}
	if !b.Remove(1) || b.Remove(1) || len(b.Entries) != 1 {
		t.Errorf("remove: %+v", b.Entries)
	}
}

func TestCheckEntryRefuses(t *testing.T) {
	for _, e := range []Entry{
		{Date: "2025-13-01", Amount: 1},
		{Date: "2017-03-31", Amount: 1},
		{Date: "2025-04-01", Amount: 0},
		{Date: "2025-04-01", Amount: MaxAmount + 1},
		{Date: "2025-04-01", Amount: 1, Note: strings.Repeat("x", MaxNoteLength+1)},
	} {
		if _, err := CheckEntry(e); err == nil {
			t.Errorf("%+v should be refused", e)
		}
	}
}

func TestNormaliseRepairsIDs(t *testing.T) {
	b := &Book{Entries: []Entry{
		{ID: 3, Date: "2025-06-01", Amount: 1},
		{ID: 3, Date: "2025-05-01", Amount: 1},
		{ID: 0, Date: "2025-04-01", Amount: 1},
	}}
	b.Normalise()
	seen := map[int]bool{}
	for _, e := range b.Entries {
		if seen[e.ID] || e.ID <= 0 {
			t.Fatalf("ids %+v", b.Entries)
		}
		seen[e.ID] = true
	}
	if b.NextID <= 5 || b.Entries[0].Date != "2025-04-01" || b.Profile.Limits.Registration != 40*Lakh {
		t.Errorf("%+v", b)
	}
}

func TestCSVRoundTripAndMerge(t *testing.T) {
	b := NewBook()
	for _, e := range []Entry{
		{Date: "2025-04-30", Amount: 412345050, Note: "April, counter + UPI"},
		{Date: "2025-05-31", Amount: -50000, Note: "=credit note"},
	} {
		if _, err := b.Put(e); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, b.Entries); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "'=credit note") {
		t.Errorf("formula guard missing: %s", buf.String())
	}
	back, warnings, err := ReadCSV(&buf)
	if err != nil || len(warnings) != 0 || len(back) != 2 {
		t.Fatalf("%v %v %+v", err, warnings, back)
	}
	if back[0].Amount != 412345050 || back[1].Note != "=credit note" {
		t.Errorf("%+v", back)
	}
	if added := b.Merge(back); added != 0 {
		t.Errorf("merging the same rows added %d", added)
	}
}

func TestReadCSVWarnsPerLine(t *testing.T) {
	in := "date,amount,note\n2025-04-30,\"4,00,000\",ok\nnot-a-date,5,x\n2025-05-31,abc\n2025-06-30\n2025-07-31,2 lakh\n"
	got, warnings, err := ReadCSV(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Amount != 4*Lakh || got[1].Amount != 2*Lakh {
		t.Errorf("%+v", got)
	}
	if len(warnings) != 3 || !strings.HasPrefix(warnings[0], "line 3") {
		t.Errorf("%v", warnings)
	}
	if _, _, err := ReadCSV(strings.NewReader("date,amount,note\n")); err == nil {
		t.Error("an empty file is an error")
	}
}

func TestEWayBill(t *testing.T) {
	limits := DefaultProfile().Limits
	cases := []struct {
		c        Consignment
		required bool
		near     bool
	}{
		{Consignment{Taxable: 42_000 * Rupee, Tax: 7_560 * Rupee}, false, true}, // ₹49,560
		{Consignment{Taxable: 42_373 * Rupee, Tax: 7_627 * Rupee}, false, true}, // exactly ₹50,000: not above
		{Consignment{Taxable: 42_373 * Rupee, Tax: 7_628 * Rupee}, true, false}, // ₹50,001
		{Consignment{Taxable: 40_000 * Rupee, Tax: 0, Exempt: 30_000 * Rupee}, false, true},
		{Consignment{Taxable: 10_000 * Rupee, Tax: 500 * Rupee, InterState: true}, false, false},
	}
	for i, c := range cases {
		got, err := CheckConsignment(c.c, limits, 75)
		if err != nil {
			t.Fatal(err)
		}
		if got.Required != c.required || got.Near != c.near {
			t.Errorf("case %d: value %s required %v near %v", i, got.Value.Text, got.Required, got.Near)
		}
	}
	limits.EWayIntraState = Lakh
	got, _ := CheckConsignment(Consignment{Taxable: 60_000 * Rupee}, limits, 75)
	if got.Required || got.Limit.Paise != Lakh {
		t.Errorf("a State's own intra-State limit applies: %+v", got)
	}
	got, _ = CheckConsignment(Consignment{Taxable: 60_000 * Rupee, InterState: true}, limits, 75)
	if !got.Required {
		t.Error("inter-State uses the ₹50,000 rule")
	}
	for _, c := range []Consignment{{}, {Taxable: -1}} {
		if _, err := CheckConsignment(c, limits, 75); err == nil {
			t.Errorf("%+v should be refused", c)
		}
	}
}

package watch

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Entry is one line of the turnover log: an amount of aggregate turnover on,
// or up to, a date. A day's takings, a week's, or a month's total dated on the
// last day of the month all work. A negative amount is an adjustment, such as
// a credit note.
type Entry struct {
	ID     int    `json:"id"`
	Date   string `json:"date"`
	Amount Paise  `json:"amount"`
	Note   string `json:"note"`
}

// Book is everything the tool stores: the profile and the log.
type Book struct {
	Profile Profile `json:"profile"`
	Entries []Entry `json:"entries"`
	NextID  int     `json:"nextId"`
}

// MaxNoteLength keeps a note to a line.
const MaxNoteLength = 200

// NewBook is an empty book with the default profile.
func NewBook() *Book {
	return &Book{Profile: DefaultProfile(), Entries: []Entry{}, NextID: 1}
}

// Normalise repairs a book read from disk: defaults filled in, entries in date
// order, ids unique and the next id beyond them all.
func (b *Book) Normalise() {
	b.Profile.Normalise()
	if b.Entries == nil {
		b.Entries = []Entry{}
	}
	seen := map[int]bool{}
	maxID := 0
	for _, e := range b.Entries {
		if e.ID > maxID {
			maxID = e.ID
		}
	}
	for i := range b.Entries {
		if b.Entries[i].ID <= 0 || seen[b.Entries[i].ID] {
			maxID++
			b.Entries[i].ID = maxID
		}
		seen[b.Entries[i].ID] = true
	}
	if b.NextID <= maxID {
		b.NextID = maxID + 1
	}
	b.sort()
}

func (b *Book) sort() {
	sort.SliceStable(b.Entries, func(i, j int) bool {
		if b.Entries[i].Date != b.Entries[j].Date {
			return b.Entries[i].Date < b.Entries[j].Date
		}
		return b.Entries[i].ID < b.Entries[j].ID
	})
}

// CheckEntry validates an entry without saving it.
func CheckEntry(e Entry) (Entry, error) {
	d, err := ParseDate(e.Date)
	if err != nil {
		return Entry{}, err
	}
	if FYOf(d) < FirstGSTYear {
		return Entry{}, fmt.Errorf("%s is before GST began; only 2017-18 onwards counts", e.Date)
	}
	if e.Amount == 0 {
		return Entry{}, errors.New("an entry needs an amount other than zero")
	}
	if e.Amount > MaxAmount || e.Amount < -MaxAmount {
		return Entry{}, errors.New("that amount is too large for one entry")
	}
	e.Date = fmtDate(d)
	e.Note = strings.Join(strings.Fields(e.Note), " ")
	if len([]rune(e.Note)) > MaxNoteLength {
		return Entry{}, fmt.Errorf("a note can be at most %d characters", MaxNoteLength)
	}
	return e, nil
}

// Put adds an entry (ID 0) or replaces the entry with the same ID.
func (b *Book) Put(in Entry) (Entry, error) {
	e, err := CheckEntry(in)
	if err != nil {
		return Entry{}, err
	}
	if e.ID == 0 {
		e.ID = b.NextID
		b.NextID++
		b.Entries = append(b.Entries, e)
		b.sort()
		return e, nil
	}
	for i := range b.Entries {
		if b.Entries[i].ID == e.ID {
			b.Entries[i] = e
			b.sort()
			return e, nil
		}
	}
	return Entry{}, fmt.Errorf("there is no entry %d to change", e.ID)
}

// Remove deletes an entry by ID.
func (b *Book) Remove(id int) bool {
	for i := range b.Entries {
		if b.Entries[i].ID == id {
			b.Entries = append(b.Entries[:i], b.Entries[i+1:]...)
			return true
		}
	}
	return false
}

// Merge adds entries that are not already in the log (same date, amount and
// note), returning how many were added.
func (b *Book) Merge(entries []Entry) int {
	have := map[string]bool{}
	key := func(e Entry) string { return fmt.Sprintf("%s|%d|%s", e.Date, e.Amount, e.Note) }
	for _, e := range b.Entries {
		have[key(e)] = true
	}
	added := 0
	for _, e := range entries {
		if have[key(e)] {
			continue
		}
		e.ID = 0
		if _, err := b.Put(e); err == nil {
			have[key(e)] = true
			added++
		}
	}
	return added
}

// dated is an entry with its date parsed, for the assessment.
type dated struct {
	day    time.Time
	amount Paise
}

func (b *Book) dated() []dated {
	out := make([]dated, 0, len(b.Entries))
	for _, e := range b.Entries {
		d, err := ParseDate(e.Date)
		if err != nil {
			continue // Put refuses these; a hand-edited file is skipped, not fatal.
		}
		out = append(out, dated{day: d, amount: e.Amount})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].day.Before(out[j].day) })
	return out
}

package watch

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// CSVHeader is the column order of the log export.
var CSVHeader = []string{"date", "amount", "note"}

// WriteCSV writes the log as date, amount in rupees, note.
func WriteCSV(w io.Writer, entries []Entry) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(CSVHeader); err != nil {
		return err
	}
	for _, e := range entries {
		if err := cw.Write([]string{e.Date, e.Amount.Plain(), safeCell(e.Note)}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// safeCell stops a note being read as a formula when the file is opened in a
// spreadsheet.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ReadCSV reads a log back. A header row is optional; a bad row is skipped
// and named in a warning instead of refusing the whole file.
func ReadCSV(r io.Reader) ([]Entry, []string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("could not read the CSV: %w", err)
	}
	var out []Entry
	var warnings []string
	for i, row := range rows {
		line := i + 1
		if len(row) == 0 || (len(row) == 1 && strings.TrimSpace(row[0]) == "") {
			continue
		}
		if i == 0 && strings.EqualFold(strings.TrimSpace(row[0]), "date") {
			continue
		}
		if len(row) < 2 {
			warnings = append(warnings, fmt.Sprintf("line %d: needs at least a date and an amount", line))
			continue
		}
		amount, err := ParseRupees(row[1])
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v", line, err))
			continue
		}
		e := Entry{Date: row[0], Amount: amount}
		if len(row) > 2 {
			e.Note = strings.TrimPrefix(row[2], "'")
		}
		checked, err := CheckEntry(e)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v", line, err))
			continue
		}
		out = append(out, checked)
	}
	if len(out) == 0 && len(warnings) == 0 {
		return nil, nil, errors.New("the file has no entries in it")
	}
	return out, warnings, nil
}

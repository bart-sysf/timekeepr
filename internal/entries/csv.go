package entries

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// MaxExportRows is the largest export.
const MaxExportRows = 50_000

var csvHeader = []string{"kind", "entry_id", "work_date", "user", "customer", "project", "work_type", "duration_minutes",
	"distance_meters", "distance_km", "origin", "destination", "return_trip", "description", "billable", "billable_override",
	"state", "processed_at", "created_at", "updated_at", "source"}

// safeCell keeps spreadsheet applications from reading a text as a formula.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// distanceKM formats meters as kilometers exactly, without trailing zeros.
func distanceKM(meters int64) string {
	km := fmt.Sprintf("%d.%03d", meters/1000, meters%1000)
	return strings.TrimSuffix(strings.TrimRight(km, "0"), ".")
}

func csvRecord(r dbq.ListEntriesRow) []string {
	var minutes, meters, km, returnTrip, billableOverride string
	description := r.Description
	if r.Kind == KindTime {
		minutes = strconv.FormatInt(r.DurationMinutes, 10)
	} else {
		meters = strconv.FormatInt(r.DistanceMeters, 10)
		km = distanceKM(r.DistanceMeters)
		returnTrip = strconv.FormatBool(r.ReturnTrip == 1)
		description = r.Purpose
	}
	if r.BillableOverride.Valid {
		billableOverride = strconv.FormatBool(r.BillableOverride.Int64 == 1)
	}
	return []string{r.Kind, r.ID, r.WorkDate, safeCell(r.UserName), safeCell(r.CustomerName.String), safeCell(r.ProjectName),
		safeCell(r.WorkTypeName), minutes, meters, km, safeCell(r.Origin), safeCell(r.Destination), returnTrip, safeCell(description),
		strconv.FormatBool(r.IsBillable == 1), billableOverride, state(r.IsBillable, r.ProcessedAt), r.ProcessedAt.String,
		r.CreatedAt, r.UpdatedAt, r.CreatedSource}
}

// WriteCSV writes the matching entries, oldest first, as UTF-8 with a byte
// order mark. Nothing is written when it returns an error from reading, such as
// ErrExportTooLarge. The rows are read before the first write, so a slow client
// holds no database connection.
func (s *Service) WriteCSV(ctx context.Context, w io.Writer, orgID string, acc Access, f Filter) error {
	var err error
	if f.UserID, err = acc.user(f.UserID); err != nil {
		return err
	}
	totals, err := s.totals(ctx, orgID, f)
	if err != nil {
		return err
	}
	if totals.Count > MaxExportRows {
		return ErrExportTooLarge
	}
	// One row more than allowed: entries may have been added since the count.
	rows, err := s.rows(ctx, orgID, f, true, MaxExportRows+1, 0)
	if err != nil {
		return err
	}
	if len(rows) > MaxExportRows {
		return ErrExportTooLarge
	}
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	out := csv.NewWriter(w)
	out.UseCRLF = true
	if err := out.Write(csvHeader); err != nil {
		return err
	}
	for _, r := range rows {
		if err := out.Write(csvRecord(r)); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

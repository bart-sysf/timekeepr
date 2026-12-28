package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bart-sysf/timekeepr/internal/entries"
)

type summaryIn struct {
	DateFrom string  `json:"date_from" jsonschema:"first work date YYYY-MM-DD"`
	DateTo   string  `json:"date_to" jsonschema:"last work date YYYY-MM-DD; the period covers at most 366 days"`
	UserID   *string `json:"user_id,omitempty" jsonschema:"one member; an agent token reads only its owner"`
}

type outstandingIn struct {
	UserID *string `json:"user_id,omitempty" jsonschema:"one member; an agent token reads only its owner"`
}

func (d Deps) addReportTools(s *mcp.Server) {
	addTool(d, s, "get_summary", "Time and mileage totals for a period, with billable and processed splits per project.", reads, d.summary)
	addTool(d, s, "get_unprocessed_work", "Billable work not yet processed, all dates, per project.", reads, d.outstanding)
}

func (d Deps) summary(ctx context.Context, c call, in summaryIn) (entries.Summary, error) {
	userID, err := memberFilter(in.UserID)
	if err != nil {
		return entries.Summary{}, err
	}
	release, err := d.Entries.LargeRead(ctx, true)
	if err != nil {
		return entries.Summary{}, err
	}
	defer release()
	return d.Entries.Summary(ctx, c.org.ID, c.acc, entries.SummaryParams{DateFrom: in.DateFrom, DateTo: in.DateTo, UserID: userID})
}

func (d Deps) outstanding(ctx context.Context, c call, in outstandingIn) (entries.Outstanding, error) {
	userID, err := memberFilter(in.UserID)
	if err != nil {
		return entries.Outstanding{}, err
	}
	release, err := d.Entries.LargeRead(ctx, true)
	if err != nil {
		return entries.Outstanding{}, err
	}
	defer release()
	return d.Entries.Outstanding(ctx, c.org.ID, c.acc, userID)
}

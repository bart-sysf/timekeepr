package entries

import (
	"context"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// Registration is time and mileage registered together. The two entries are
// not linked afterwards.
type Registration struct {
	TimeEntry    TimeEntry    `json:"time_entry"`
	MileageEntry MileageEntry `json:"mileage_entry"`
}

// Register validates both parts and creates both entries in one transaction.
// Field errors carry the part, such as mileage.purpose.
func (s *Service) Register(ctx context.Context, org Org, a catalog.Actor, tf *TimeFields, mf *MileageCreate, idem *Idempotency) (Registration, *Stored, error) {
	// Before a stored response can be replayed.
	if tf != nil {
		if err := ownUser(a, tf.UserID); err != nil {
			return Registration{}, nil, err
		}
	}
	if mf != nil {
		if err := ownUser(a, mf.UserID); err != nil {
			return Registration{}, nil, err
		}
	}
	now := s.now()
	return create(ctx, s, idem, now, func(q *dbq.Queries) (Registration, error) {
		var out Registration
		if tf == nil {
			return out, fieldErr("time", "required")
		}
		t, err := newTime(ctx, q, org, a, *tf)
		if err != nil {
			return out, prefixed("time", err)
		}
		if mf == nil {
			return out, fieldErr("mileage", "required")
		}
		m, err := newMileage(ctx, q, org.ID, a, *mf)
		if err != nil {
			return out, prefixed("mileage", err)
		}
		if out.TimeEntry, err = insertTime(ctx, q, now, org.ID, a, t); err != nil {
			return out, err
		}
		out.MileageEntry, err = insertMileage(ctx, q, now, org.ID, a, m)
		return out, err
	})
}

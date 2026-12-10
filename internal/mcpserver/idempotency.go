package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/idempotency"
)

// register runs an idempotent create of the tool named operation. input is the
// typed arguments without the key, so that their order in the request does not
// matter. output builds the tool result, which is stored; a retry gets it back
// with replayed set.
func register[V, Out any](ctx context.Context, c call, operation, key string, input any,
	create func(context.Context, *entries.Idempotency) (V, *entries.Stored, error), output func(V) Out, replayed func(*Out)) (Out, error) {
	var out Out
	switch {
	case key == "":
		return out, &catalog.FieldError{Field: "idempotency_key", Code: "required"}
	case !api.ValidIdempotencyKey(key):
		return out, &catalog.FieldError{Field: "idempotency_key", Code: "invalid"}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return out, fmt.Errorf("mcp: digest: %w", err)
	}
	digest := sha256.Sum256(raw)
	_, stored, err := create(ctx, &entries.Idempotency{
		Scope:  idempotency.Scope{OrgID: c.org.ID, Principal: "token:" + c.p.TokenID, Operation: "mcp." + operation, Key: key},
		Digest: hex.EncodeToString(digest[:]),
		Render: func(v any) ([]byte, error) { return json.Marshal(output(v.(V))) },
	})
	if err != nil {
		return out, err
	}
	// A new and a replayed result are both read from the stored body.
	if err := json.Unmarshal(stored.Body, &out); err != nil {
		return out, fmt.Errorf("mcp: stored result: %w", err)
	}
	if stored.Replayed {
		replayed(&out)
	}
	return out, nil
}

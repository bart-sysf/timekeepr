package mcpserver

import (
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/apierror"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/organization"
)

var errArchived = errors.New("mcp: organization is archived")

// toolError is a failed tool call carrying the REST error envelope.
func toolError(log *slog.Logger, tool string, err error) *mcp.CallToolResult {
	var body apierror.Body
	_, code, message, fields, ok := api.EntryError(err)
	switch {
	case ok:
		body = apierror.Body{Code: code, Message: message, Fields: fields}
	case errors.Is(err, catalog.ErrNotFound), errors.Is(err, organization.ErrNotFound):
		body = apierror.Body{Code: "not_found", Message: "Not found."}
	case errors.Is(err, errArchived):
		body = apierror.Body{Code: "organization_archived", Message: "This organization is archived."}
	default:
		log.Error("mcp tool error", "tool", tool, "error", err)
		body = apierror.Body{Code: "internal_error", Message: "Something went wrong."}
	}
	envelope := apierror.Envelope{Error: body}
	// Strings only: marshaling cannot fail.
	text, _ := json.Marshal(envelope)
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}, StructuredContent: envelope}
}

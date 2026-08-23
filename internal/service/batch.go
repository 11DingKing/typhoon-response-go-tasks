package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
	"github.com/11DingKing/typhoon-response-go/internal/domain/identity"
)

type BatchIncidentInput struct {
	ResponseID, ShelterID, Title, RequestID string
	Severity                                int
}
type BatchIncidentResult struct {
	Index      int
	IncidentID string
	Err        error
}

func (a *App) ReportIncidentBatch(ctx context.Context, session identity.Session, inputs []BatchIncidentInput) ([]BatchIncidentResult, error) {
	batchContext, cancelBatch := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelBatch()
	ctx = batchContext
	if len(inputs) == 0 {
		return nil, &common.FieldError{Field: "items", Rule: "at least one item required"}
	}
	if len(inputs) > 100 {
		return nil, &common.FieldError{Field: "items", Rule: "at most one hundred items"}
	}
	results := make([]BatchIncidentResult, 0, len(inputs))
	for index, input := range inputs {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		if strings.TrimSpace(input.Title) == "" {
			results = append(results, BatchIncidentResult{Index: index, Err: common.ErrInvalid})
			continue
		}
		incident, err := a.ReportIncident(ctx, session, input.ResponseID, input.ShelterID, input.Title, input.Severity, input.RequestID)
		results = append(results, BatchIncidentResult{Index: index, IncidentID: incident.ID, Err: err})
	}
	var joined error
	for _, result := range results {
		if result.Err != nil {
			joined = errors.Join(joined, fmt.Errorf("item %d: %w", result.Index, result.Err))
		}
	}
	return results, joined
}

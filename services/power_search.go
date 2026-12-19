package services

import (
	"context"

	"clustta/internal/project_index"
)

func (p *ProjectService) PowerSearch(ctx context.Context, request projectindex.SearchRequest) (projectindex.SearchPage, error) {
	return projectindex.Search(ctx, request)
}

func (p *ProjectService) ClosePowerSearch(sessionID string) {
	projectindex.ClosePowerSearch(sessionID)
}

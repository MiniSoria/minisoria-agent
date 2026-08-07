package runner

import (
	"context"
	"log/slog"

	"github.com/minisoria/agent/tools"
)

// Service orchestrates research queries via the deterministic router.
type Service struct {
	Router *DeterministicResearchRouter
}

func NewService(client *tools.Client, logger *slog.Logger) *Service {
	return &Service{
		Router: NewDeterministicResearchRouter(client, logger),
	}
}

func (s *Service) Query(ctx context.Context, question string) QueryResponse {
	return s.Router.Answer(ctx, question)
}

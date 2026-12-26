package service

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// ErrAgentKey: the key isn't one that works.
var ErrAgentKey = errors.New("this agent key isn't valid or was revoked")

// AgentKeys signs in the outside agents a member connected to a budget.
type AgentKeys struct {
	Repo    repository.AgentConnectionRepository
	Members repository.BudgetMemberRepository
}

// Authenticate finds the connection a key opens and puts its user and budget on
// the context. It checks the membership each time, so an agent loses the budget
// when the person who connected it does.
func (s AgentKeys) Authenticate(ctx context.Context, key string) (context.Context, *model.AgentConnection, error) {
	if !model.ValidAgentKey(key) {
		return nil, nil, ErrAgentKey
	}
	c, err := s.Repo.Use(ctx, utils.Hash(key))
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, ErrAgentKey
	}
	if err != nil {
		return nil, nil, err
	}
	role, err := s.Members.Role(ctx, c.BudgetID, c.UserID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, ErrAgentKey
	}
	if err != nil {
		return nil, nil, err
	}
	ctx = utils.WithUserID(utils.WithBudgetID(ctx, c.BudgetID), c.UserID)
	return utils.WithBudgetRole(ctx, role), c, nil
}

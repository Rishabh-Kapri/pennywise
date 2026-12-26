package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

const (
	maxAgentConnections = 20
	maxAgentName        = 60
)

// ErrAgentKey: the key isn't one that works.
var ErrAgentKey = errors.New("this agent key isn't valid or was revoked")

// AgentConnections is the outside agents a member lets into a budget.
type AgentConnections struct {
	Repo    repository.AgentConnectionRepository
	Members repository.BudgetMemberRepository
}

func (s AgentConnections) List(ctx context.Context) ([]model.AgentConnection, error) {
	return s.Repo.List(ctx, utils.MustBudgetID(ctx), utils.MustUserID(ctx))
}

func checkAgent(name string, privacy model.AgentPrivacy) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxAgentName {
		return "", errs.New(errs.CodeInvalidArgument, "give the agent a name of up to 60 characters")
	}
	if !privacy.Valid() {
		return "", errs.New(errs.CodeInvalidArgument, "privacy must be exact, redacted or totals")
	}
	return name, nil
}

// Create adds a connection and returns its key, which can't be read again.
func (s AgentConnections) Create(ctx context.Context, name string, privacy model.AgentPrivacy) (*model.AgentConnection, string, error) {
	if privacy == "" {
		privacy = model.AgentPrivacyRedacted
	}
	name, err := checkAgent(name, privacy)
	if err != nil {
		return nil, "", err
	}
	existing, err := s.List(ctx)
	if err != nil {
		return nil, "", err
	}
	if len(existing) >= maxAgentConnections {
		return nil, "", errs.New(errs.CodeInvalidArgument, "you have 20 connected agents; disconnect one first")
	}
	key, err := model.NewAgentKey()
	if err != nil {
		return nil, "", err
	}
	created, err := s.Repo.Create(ctx, model.AgentConnection{
		BudgetID: utils.MustBudgetID(ctx), UserID: utils.MustUserID(ctx), Name: name,
		KeyHash: utils.Hash(key), KeyHint: key[len(key)-4:], Access: model.AgentAccessRead, Privacy: privacy,
	})
	return created, key, err
}

func (s AgentConnections) Update(ctx context.Context, id uuid.UUID, name string, privacy model.AgentPrivacy) (*model.AgentConnection, error) {
	name, err := checkAgent(name, privacy)
	if err != nil {
		return nil, err
	}
	return s.Repo.Update(ctx, model.AgentConnection{
		ID: id, BudgetID: utils.MustBudgetID(ctx), UserID: utils.MustUserID(ctx), Name: name, Privacy: privacy,
	})
}

// Revoke needs no budget role, so a viewer, or someone who left the budget, can
// still cut off an agent they connected.
func (s AgentConnections) Revoke(ctx context.Context, id uuid.UUID) error {
	return s.Repo.Revoke(ctx, utils.MustUserID(ctx), id)
}

// Authenticate finds the connection a key opens and puts its user and budget on
// the context. It checks the membership each time, so an agent loses the budget
// when the person who connected it does.
func (s AgentConnections) Authenticate(ctx context.Context, key string) (context.Context, *model.AgentConnection, error) {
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

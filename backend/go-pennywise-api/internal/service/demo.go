package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// DemoService logs users into a shared, pre-seeded demo account so the app
// can be used without a Google login. Only wired up when DEMO_MODE is true.
type DemoService struct {
	sessions  *AuthSessions
	providers repository.GoogleProviderRepository
	seeder    demoSeeder
	ai        DemoAIConfig
}

// DemoDeps are the demo login's collaborators. All but Sessions and AI are only
// there to create the demo user and one of everything a budget holds.
type DemoDeps struct {
	Sessions *AuthSessions
	AI       DemoAIConfig

	Users          repository.AuthRepository
	Providers      repository.GoogleProviderRepository
	Budgets        repository.BudgetRepository
	CategoryGroups repository.CategoryGroupRepository
	Categories     repository.CategoryRepository
	Payees         repository.PayeesRepository
	Accounts       repository.AccountRepository
	PayeeRules     repository.PayeeRuleRepository
	Tx             repository.DBTxn
	Bulk           repository.BulkInserter
}

func NewDemoService(d DemoDeps) *DemoService {
	return &DemoService{
		sessions:  d.Sessions,
		providers: d.Providers,
		ai:        d.AI,
		seeder: demoSeeder{
			users:      d.Users,
			providers:  d.Providers,
			budgets:    d.Budgets,
			groups:     d.CategoryGroups,
			categories: d.Categories,
			payees:     d.Payees,
			accounts:   d.Accounts,
			rules:      d.PayeeRules,
			tx:         d.Tx,
			bulk:       d.Bulk,
		},
	}
}

// LoginAsDemo returns tokens for the demo user, seeding the user and its
// budget data on first use. The demo user is persistent: subsequent logins
// reuse it and any edits made to its data survive.
func (s *DemoService) LoginAsDemo(ctx context.Context) (*model.AuthUserResponse, string, string, error) {
	userWithCreds, err := s.providers.GetUserByGoogleIDAndClientType(
		ctx,
		demoGoogleID,
		model.GoogleOAuthClientTypeWeb,
	)
	if errors.Is(err, repository.ErrUserNotFound) {
		// detach from the request context: seeding can outlive an impatient client
		userWithCreds, err = s.seeder.seed(context.WithoutCancel(ctx))
	}
	if err != nil {
		return nil, "", "", err
	}
	if err := s.ai.ensure(ctx, userWithCreds.AuthUser.ID); err != nil {
		return nil, "", "", fmt.Errorf("configure demo AI: %w", err)
	}

	authUser := userWithCreds.AuthUser
	accessToken, refreshToken, err := s.sessions.IssueTokens(ctx, authUser)
	if err != nil {
		return nil, "", "", err
	}

	resUser := model.AuthUserResponse{
		ID:      authUser.ID,
		Email:   userWithCreds.GoogleProvider.Email,
		Name:    userWithCreds.GoogleProvider.Name,
		Picture: userWithCreds.GoogleProvider.Picture,
	}
	return &resUser, accessToken, refreshToken, nil
}

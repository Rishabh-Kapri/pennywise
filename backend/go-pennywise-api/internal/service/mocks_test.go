package service

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// result returns a mocked (value, error) pair. A stub may give nil for the value.
func result[T any](args mock.Arguments) (value T, err error) {
	if v := args.Get(0); v != nil {
		value = v.(T)
	}
	return value, args.Error(1)
}

type mockBudgetMemberRepo struct{ mock.Mock }

func (m *mockBudgetMemberRepo) Role(ctx context.Context, budgetID, userID uuid.UUID) (model.BudgetRole, error) {
	return result[model.BudgetRole](m.Called(ctx, budgetID, userID))
}

func (m *mockBudgetMemberRepo) List(ctx context.Context, budgetID uuid.UUID) ([]model.BudgetMember, error) {
	return result[[]model.BudgetMember](m.Called(ctx, budgetID))
}

func (m *mockBudgetMemberRepo) Add(
	ctx context.Context, budgetID, userID uuid.UUID, role model.BudgetRole, invitedBy *uuid.UUID,
) (bool, error) {
	args := m.Called(ctx, budgetID, userID, role, invitedBy)
	return args.Bool(0), args.Error(1)
}

func (m *mockBudgetMemberRepo) UpdateRole(ctx context.Context, budgetID, userID uuid.UUID, role model.BudgetRole) error {
	return m.Called(ctx, budgetID, userID, role).Error(0)
}

func (m *mockBudgetMemberRepo) Remove(ctx context.Context, budgetID, userID uuid.UUID) error {
	return m.Called(ctx, budgetID, userID).Error(0)
}

func (m *mockBudgetMemberRepo) SetSelected(ctx context.Context, userID, budgetID uuid.UUID) error {
	return m.Called(ctx, userID, budgetID).Error(0)
}

func (m *mockBudgetMemberRepo) EmailsOfUser(ctx context.Context, userID uuid.UUID) ([]string, error) {
	return result[[]string](m.Called(ctx, userID))
}

type mockBudgetInviteRepo struct{ mock.Mock }

func (m *mockBudgetInviteRepo) Create(ctx context.Context, invite model.BudgetInvite) (*model.BudgetInvite, error) {
	return result[*model.BudgetInvite](m.Called(ctx, invite))
}

func (m *mockBudgetInviteRepo) ListByBudget(ctx context.Context, budgetID uuid.UUID) ([]model.BudgetInvite, error) {
	return result[[]model.BudgetInvite](m.Called(ctx, budgetID))
}

func (m *mockBudgetInviteRepo) ListForEmails(ctx context.Context, emails []string) ([]model.BudgetInvite, error) {
	return result[[]model.BudgetInvite](m.Called(ctx, emails))
}

func (m *mockBudgetInviteRepo) GetOpen(ctx context.Context, id uuid.UUID) (*model.BudgetInvite, error) {
	return result[*model.BudgetInvite](m.Called(ctx, id))
}

func (m *mockBudgetInviteRepo) MarkAccepted(ctx context.Context, id, userID uuid.UUID) error {
	return m.Called(ctx, id, userID).Error(0)
}

func (m *mockBudgetInviteRepo) MarkDeclined(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func (m *mockBudgetInviteRepo) Revoke(ctx context.Context, budgetID, id uuid.UUID) error {
	return m.Called(ctx, budgetID, id).Error(0)
}

func (m *mockBudgetInviteRepo) RevokeForEmails(ctx context.Context, budgetID uuid.UUID, emails []string) error {
	return m.Called(ctx, budgetID, emails).Error(0)
}

type mockCategoryGoalRepo struct{ mock.Mock }

func (m *mockCategoryGoalRepo) Upsert(ctx context.Context, budgetId, categoryId uuid.UUID, goal model.CategoryGoal) error {
	return m.Called(ctx, budgetId, categoryId, goal).Error(0)
}

func (m *mockCategoryGoalRepo) Delete(ctx context.Context, budgetId, categoryId uuid.UUID) error {
	return m.Called(ctx, budgetId, categoryId).Error(0)
}

type mockLoanMetadataRepo struct{ mock.Mock }

func (m *mockLoanMetadataRepo) GetAllByBudgetId(ctx context.Context, budgetId uuid.UUID) ([]model.LoanMetadata, error) {
	return result[[]model.LoanMetadata](m.Called(ctx, budgetId))
}

func (m *mockLoanMetadataRepo) GetByAccountId(ctx context.Context, _ uuid.UUID, accountId uuid.UUID) (*model.LoanMetadata, error) {
	return result[*model.LoanMetadata](m.Called(ctx, accountId))
}

func (m *mockLoanMetadataRepo) Create(ctx context.Context, _ uuid.UUID, loan model.LoanMetadata) (*model.LoanMetadata, error) {
	return result[*model.LoanMetadata](m.Called(ctx, loan))
}

func (m *mockLoanMetadataRepo) Update(
	ctx context.Context,
	_ uuid.UUID,
	accountId uuid.UUID,
	loan model.LoanMetadata,
) (*model.LoanMetadata, error) {
	return result[*model.LoanMetadata](m.Called(ctx, accountId, loan))
}

func (m *mockLoanMetadataRepo) Delete(ctx context.Context, _ uuid.UUID, accountId uuid.UUID) error {
	return m.Called(ctx, accountId).Error(0)
}

type mockAccountRepo struct {
	mock.Mock
	closed     []model.Account // what LockClosed finds closed
	lockedOpen [][]uuid.UUID   // the accounts of each LockClosed call
}

func (m *mockAccountRepo) Create(ctx context.Context, account model.Account) (*model.Account, error) {
	return result[*model.Account](m.Called(ctx, account))
}

func (m *mockAccountRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Account, error) {
	return result[[]model.Account](m.Called(ctx, budgetId))
}

func (m *mockAccountRepo) HeldOn(ctx context.Context, budgetId uuid.UUID, day string) (map[uuid.UUID]float64, error) {
	return result[map[uuid.UUID]float64](m.Called(ctx, budgetId, day))
}

func (m *mockAccountRepo) GetById(ctx context.Context, budgetId, accountId uuid.UUID) (*model.Account, error) {
	return result[*model.Account](m.Called(ctx, budgetId, accountId))
}

func (m *mockAccountRepo) GetBySuffix(ctx context.Context, budgetId uuid.UUID, suffix string) (*model.Account, error) {
	return result[*model.Account](m.Called(ctx, budgetId, suffix))
}

func (m *mockAccountRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Account, error) {
	return result[[]model.Account](m.Called(ctx, budgetId, query))
}

func (m *mockAccountRepo) Update(ctx context.Context, budgetId, id uuid.UUID, account model.Account) (*model.Account, error) {
	return result[*model.Account](m.Called(ctx, budgetId, id, account))
}

// LockClosed finds every account open unless closed says otherwise, so only
// tests about closed accounts set it up.
func (m *mockAccountRepo) LockClosed(_ context.Context, _ uuid.UUID, ids []uuid.UUID) ([]model.Account, error) {
	m.lockedOpen = append(m.lockedOpen, ids)
	return slices.DeleteFunc(slices.Clone(m.closed), func(a model.Account) bool { return !slices.Contains(ids, a.ID) }), nil
}

func (m *mockAccountRepo) UpdateTransferPayee(ctx context.Context, accountId, payeeId uuid.UUID) error {
	return m.Called(ctx, accountId, payeeId).Error(0)
}

func (m *mockAccountRepo) GetAllSimplified(ctx context.Context, budgetId uuid.UUID) ([]model.AccountSimplified, error) {
	return result[[]model.AccountSimplified](m.Called(ctx, budgetId))
}

type mockTagRepo struct{ mock.Mock }

func (m *mockTagRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Tag, error) {
	return result[[]model.Tag](m.Called(ctx, budgetId))
}

func (m *mockTagRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Tag, error) {
	return result[[]model.Tag](m.Called(ctx, budgetId, query))
}

func (m *mockTagRepo) GetById(ctx context.Context, budgetId, id uuid.UUID) (*model.Tag, error) {
	return result[*model.Tag](m.Called(ctx, budgetId, id))
}

func (m *mockTagRepo) Create(ctx context.Context, tag model.Tag) (*model.Tag, error) {
	return result[*model.Tag](m.Called(ctx, tag))
}

func (m *mockTagRepo) Update(ctx context.Context, budgetId, id uuid.UUID, tag model.Tag) error {
	return m.Called(ctx, budgetId, id, tag).Error(0)
}

func (m *mockTagRepo) DeleteById(ctx context.Context, budgetId, id uuid.UUID) error {
	return m.Called(ctx, budgetId, id).Error(0)
}

type mockPayeeRepo struct{ mock.Mock }

func (m *mockPayeeRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Payee, error) {
	return result[[]model.Payee](m.Called(ctx, budgetId))
}

func (m *mockPayeeRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Payee, error) {
	return result[[]model.Payee](m.Called(ctx, budgetId, query))
}

func (m *mockPayeeRepo) GetById(ctx context.Context, budgetId, id uuid.UUID) (*model.Payee, error) {
	return result[*model.Payee](m.Called(ctx, budgetId, id))
}

func (m *mockPayeeRepo) Create(ctx context.Context, payee model.Payee) (*model.Payee, error) {
	return result[*model.Payee](m.Called(ctx, payee))
}

func (m *mockPayeeRepo) DeleteById(ctx context.Context, budgetId, id uuid.UUID) error {
	return m.Called(ctx, budgetId, id).Error(0)
}

func (m *mockPayeeRepo) Update(ctx context.Context, budgetId, id uuid.UUID, payee model.Payee) error {
	return m.Called(ctx, budgetId, id, payee).Error(0)
}

func (m *mockPayeeRepo) GetStats(ctx context.Context, budgetId uuid.UUID) ([]model.PayeeStats, error) {
	return result[[]model.PayeeStats](m.Called(ctx, budgetId))
}

func (m *mockPayeeRepo) Merge(
	ctx context.Context,
	budgetId, targetId uuid.UUID,
	sourceIds []uuid.UUID,
) (*model.PayeeMergeResult, error) {
	return result[*model.PayeeMergeResult](m.Called(ctx, budgetId, targetId, sourceIds))
}

type mockPayeeRuleRepo struct{ mock.Mock }

func (m *mockPayeeRuleRepo) CreatePayeeRule(ctx context.Context, payeeMatch model.PayeeRule) error {
	return m.Called(ctx, payeeMatch).Error(0)
}

func (m *mockPayeeRuleRepo) FindByMatchString(ctx context.Context, budgetId uuid.UUID, matchString string) (*model.PayeeRule, error) {
	return result[*model.PayeeRule](m.Called(ctx, budgetId, matchString))
}

func (m *mockPayeeRuleRepo) FindByPayeeID(ctx context.Context, budgetId, payeeId uuid.UUID) ([]model.PayeeRuleDetails, error) {
	return result[[]model.PayeeRuleDetails](m.Called(ctx, budgetId, payeeId))
}

func (m *mockPayeeRuleRepo) Update(ctx context.Context, budgetId, id uuid.UUID, payeeRule model.PayeeRule) error {
	return m.Called(ctx, budgetId, id, payeeRule).Error(0)
}

func (m *mockPayeeRuleRepo) DeleteByID(ctx context.Context, budgetId, id uuid.UUID) error {
	return m.Called(ctx, budgetId, id).Error(0)
}

func (m *mockPayeeRuleRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.PayeeRuleDetails, error) {
	return result[[]model.PayeeRuleDetails](m.Called(ctx, budgetId))
}

type mockBudgetRepo struct{ mock.Mock }

func (m *mockBudgetRepo) GetAll(ctx context.Context, userID uuid.UUID) ([]model.Budget, error) {
	return result[[]model.Budget](m.Called(ctx, userID))
}

func (m *mockBudgetRepo) GetById(ctx context.Context, id uuid.UUID) (*model.Budget, error) {
	return result[*model.Budget](m.Called(ctx, id))
}

func (m *mockBudgetRepo) Create(ctx context.Context, name string, userID uuid.UUID) (*model.Budget, error) {
	return result[*model.Budget](m.Called(ctx, name, userID))
}

func (m *mockBudgetRepo) UpdateById(ctx context.Context, id uuid.UUID, budget model.Budget) error {
	return m.Called(ctx, id, budget).Error(0)
}

func (m *mockBudgetRepo) Rename(ctx context.Context, id uuid.UUID, name string) error {
	return m.Called(ctx, id, name).Error(0)
}

func (m *mockBudgetRepo) UpdateOnboarding(ctx context.Context, id uuid.UUID, onboarding model.BudgetOnboarding) error {
	return m.Called(ctx, id, onboarding).Error(0)
}

type mockCategoryRepo struct{ mock.Mock }

func (m *mockCategoryRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Category, error) {
	return result[[]model.Category](m.Called(ctx, budgetId))
}

func (m *mockCategoryRepo) GetAllSimplified(ctx context.Context, budgetId uuid.UUID) ([]model.CategorySimplified, error) {
	return result[[]model.CategorySimplified](m.Called(ctx, budgetId))
}

func (m *mockCategoryRepo) FindClosestSimplified(
	ctx context.Context,
	budgetId uuid.UUID,
	name string,
	limit int,
) ([]model.CategoryNameMatch, error) {
	return result[[]model.CategoryNameMatch](m.Called(ctx, budgetId, name, limit))
}

func (m *mockCategoryRepo) GetInflowBalance(ctx context.Context, budgetId uuid.UUID) (float64, error) {
	return result[float64](m.Called(ctx, budgetId))
}

func (m *mockCategoryRepo) GetByFilter(ctx context.Context, budgetId uuid.UUID, filter model.CategoryFilter) ([]model.Category, error) {
	return result[[]model.Category](m.Called(ctx, budgetId, filter))
}

func (m *mockCategoryRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Category, error) {
	return result[[]model.Category](m.Called(ctx, budgetId, query))
}

func (m *mockCategoryRepo) GetById(ctx context.Context, budgetId, id uuid.UUID) (*model.Category, error) {
	return result[*model.Category](m.Called(ctx, budgetId, id))
}

func (m *mockCategoryRepo) GetByIdSimplified(ctx context.Context, budgetId, id uuid.UUID) (*model.Category, error) {
	return result[*model.Category](m.Called(ctx, budgetId, id))
}

func (m *mockCategoryRepo) Create(ctx context.Context, category model.Category) (*model.Category, error) {
	return result[*model.Category](m.Called(ctx, category))
}

func (m *mockCategoryRepo) DeleteById(ctx context.Context, budgetId, id uuid.UUID) error {
	return m.Called(ctx, budgetId, id).Error(0)
}

func (m *mockCategoryRepo) Update(ctx context.Context, budgetId, id uuid.UUID, category model.Category) error {
	return m.Called(ctx, budgetId, id, category).Error(0)
}

func (m *mockCategoryRepo) UpdateDetails(ctx context.Context, budgetId, id uuid.UUID, note, description *string) error {
	return m.Called(ctx, budgetId, id, note, description).Error(0)
}

func (m *mockCategoryRepo) GetDescriptionContext(
	ctx context.Context,
	budgetId, categoryId uuid.UUID,
	payeeLimit int,
) (*model.CategoryDescriptionContext, error) {
	return result[*model.CategoryDescriptionContext](m.Called(ctx, budgetId, categoryId, payeeLimit))
}

type mockCategoryGroupRepo struct{ mock.Mock }

func (m *mockCategoryGroupRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.CategoryGroup, error) {
	return result[[]model.CategoryGroup](m.Called(ctx, budgetId))
}

func (m *mockCategoryGroupRepo) Create(ctx context.Context, categoryGroup model.CategoryGroup) (*model.CategoryGroup, error) {
	return result[*model.CategoryGroup](m.Called(ctx, categoryGroup))
}

func (m *mockCategoryGroupRepo) Update(ctx context.Context, budgetId, id uuid.UUID, categoryGroup model.CategoryGroup) error {
	return m.Called(ctx, budgetId, id, categoryGroup).Error(0)
}

func (m *mockCategoryGroupRepo) DeleteById(ctx context.Context, budgetId, id uuid.UUID) error {
	return m.Called(ctx, budgetId, id).Error(0)
}

type mockAPIKeyRepo struct{ mock.Mock }

func (m *mockAPIKeyRepo) Create(ctx context.Context, apiKey *model.APIKey) error {
	return m.Called(ctx, apiKey).Error(0)
}

func (m *mockAPIKeyRepo) GetAll(ctx context.Context, userID uuid.UUID) ([]model.APIKey, error) {
	return result[[]model.APIKey](m.Called(ctx, userID))
}

func (m *mockAPIKeyRepo) Revoke(ctx context.Context, userID uuid.UUID, keyID string) error {
	return m.Called(ctx, userID, keyID).Error(0)
}

func (m *mockAPIKeyRepo) GetByKeyID(ctx context.Context, userID uuid.UUID, keyID string) (*model.APIKey, error) {
	return result[*model.APIKey](m.Called(ctx, userID, keyID))
}

func (m *mockAPIKeyRepo) GetByHash(ctx context.Context, keyHash string) (*model.APIKey, error) {
	return result[*model.APIKey](m.Called(ctx, keyHash))
}

func (m *mockAPIKeyRepo) UpdateLastUsed(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

type mockPredictionRepo struct{ mock.Mock }

func (m *mockPredictionRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Prediction, error) {
	return result[[]model.Prediction](m.Called(ctx, budgetId))
}

func (m *mockPredictionRepo) GetByTxnId(ctx context.Context, budgetId uuid.UUID, txnId uuid.UUID) (*model.Prediction, error) {
	return result[*model.Prediction](m.Called(ctx, budgetId, txnId))
}

func (m *mockPredictionRepo) Create(ctx context.Context, prediction model.Prediction) ([]model.Prediction, error) {
	return result[[]model.Prediction](m.Called(ctx, prediction))
}

func (m *mockPredictionRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, prediction model.Prediction) error {
	return m.Called(ctx, budgetId, id, prediction).Error(0)
}

func (m *mockPredictionRepo) DeleteByTxnId(ctx context.Context, budgetId uuid.UUID, txnId uuid.UUID) error {
	return m.Called(ctx, budgetId, txnId).Error(0)
}

type mockAuthRepo struct {
	mock.Mock
	// refresh sessions are kept in memory rather than mocked, so tests run
	// the real rotation sequence
	sessionsMu sync.Mutex
	sessions   map[uuid.UUID]model.RefreshSession
}

func (m *mockAuthRepo) CreateUser(ctx context.Context) (*model.AuthUser, error) {
	return result[*model.AuthUser](m.Called(ctx))
}

func (m *mockAuthRepo) FindByID(ctx context.Context, id uuid.UUID) (*model.AuthUser, error) {
	return result[*model.AuthUser](m.Called(ctx, id))
}

func (m *mockAuthRepo) GetUserWithProviders(ctx context.Context, id uuid.UUID) (*model.CurrentAuthUserResponse, error) {
	return result[*model.CurrentAuthUserResponse](m.Called(ctx, id))
}

func (m *mockAuthRepo) UpdateTokenVersion(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func (m *mockAuthRepo) GetTokenVersion(ctx context.Context, id uuid.UUID) (int, error) {
	args := m.Called(ctx, id)
	return args.Int(0), args.Error(1)
}

func (m *mockAuthRepo) CreateRefreshSession(ctx context.Context, session *model.RefreshSession) error {
	m.sessionsMu.Lock()
	defer m.sessionsMu.Unlock()
	if m.sessions == nil {
		m.sessions = map[uuid.UUID]model.RefreshSession{}
	}
	session.CreatedAt = time.Now()
	m.sessions[session.ID] = *session
	return nil
}

func (m *mockAuthRepo) GetRefreshSession(ctx context.Context, id uuid.UUID) (*model.RefreshSession, error) {
	m.sessionsMu.Lock()
	defer m.sessionsMu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return &s, nil
}

func (m *mockAuthRepo) RotateRefreshSession(ctx context.Context, id uuid.UUID, oldHash, newHash string, expiresAt time.Time) (bool, error) {
	m.sessionsMu.Lock()
	defer m.sessionsMu.Unlock()
	s, ok := m.sessions[id]
	if !ok || s.RevokedAt != nil || s.TokenHash != oldHash {
		return false, nil
	}
	now := time.Now()
	prev := s.TokenHash
	s.PreviousHash, s.TokenHash, s.RotatedAt, s.ExpiresAt = &prev, newHash, &now, expiresAt
	m.sessions[id] = s
	return true, nil
}

func (m *mockAuthRepo) RevokeRefreshSession(ctx context.Context, id uuid.UUID) error {
	m.sessionsMu.Lock()
	defer m.sessionsMu.Unlock()
	if s, ok := m.sessions[id]; ok && s.RevokedAt == nil {
		now := time.Now()
		s.RevokedAt = &now
		m.sessions[id] = s
	}
	return nil
}

func (m *mockAuthRepo) RevokeUserRefreshSessions(ctx context.Context, userID uuid.UUID) error {
	m.sessionsMu.Lock()
	defer m.sessionsMu.Unlock()
	now := time.Now()
	for id, s := range m.sessions {
		if s.UserID == userID && s.RevokedAt == nil {
			s.RevokedAt = &now
			m.sessions[id] = s
		}
	}
	return nil
}

// ageRotation pretends the session's last rotation happened d ago.
func (m *mockAuthRepo) ageRotation(id uuid.UUID, d time.Duration) {
	m.sessionsMu.Lock()
	defer m.sessionsMu.Unlock()
	s := m.sessions[id]
	at := s.RotatedAt.Add(-d)
	s.RotatedAt = &at
	m.sessions[id] = s
}

type mockMonthlyBudgetRepo struct{ mock.Mock }

func (m *mockMonthlyBudgetRepo) SetBudgeted(ctx context.Context, budgetId, categoryId uuid.UUID, month string, budgeted float64) error {
	return m.Called(ctx, budgetId, categoryId, month, budgeted).Error(0)
}

type mockUserRepo struct{ mock.Mock }

func (m *mockUserRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.User, error) {
	return result[[]model.User](m.Called(ctx, budgetId, query))
}

func (m *mockUserRepo) Update(ctx context.Context, budgetId uuid.UUID, user model.User) (*model.User, error) {
	return result[*model.User](m.Called(ctx, budgetId, user))
}

type mockGoogleProviderRepo struct{ mock.Mock }

func (m *mockGoogleProviderRepo) Create(ctx context.Context, authUserID uuid.UUID, googleID string, oauthClientType model.GoogleOAuthClientType, name string, picture string, email string) (*model.UserWithCredentials, error) {
	return result[*model.UserWithCredentials](m.Called(ctx, authUserID, googleID, oauthClientType, name, picture, email))
}

func (m *mockGoogleProviderRepo) GetUserByGoogleID(ctx context.Context, googleID string) (*model.UserWithCredentials, error) {
	return result[*model.UserWithCredentials](m.Called(ctx, googleID))
}

func (m *mockGoogleProviderRepo) GetUserByGoogleIDAndClientType(ctx context.Context, googleID string, oauthClientType model.GoogleOAuthClientType) (*model.UserWithCredentials, error) {
	return result[*model.UserWithCredentials](m.Called(ctx, googleID, oauthClientType))
}

func (m *mockGoogleProviderRepo) UpdateUserByGoogleIDAndClientType(ctx context.Context, googleID string, oauthClientType model.GoogleOAuthClientType, data *model.GoogleProviderUser) error {
	return m.Called(ctx, googleID, oauthClientType, data).Error(0)
}

type mockTransactionRepo struct{ mock.Mock }

// calledMethod reports whether any call to method was recorded.
func (m *mockTransactionRepo) calledMethod(method string) bool {
	for _, call := range m.Calls {
		if call.Method == method {
			return true
		}
	}
	return false
}

// LockVersion implements repository.TransactionRepository. Tests that don't
// set a "LockVersion" expectation get version 1, so the many tests that don't
// care about versions needn't mention it.
func (m *mockTransactionRepo) LockVersion(ctx context.Context, budgetId, id uuid.UUID) (int64, error) {
	for _, call := range m.ExpectedCalls {
		if call.Method == "LockVersion" {
			args := m.Called(ctx, budgetId, id)
			return args.Get(0).(int64), args.Error(1)
		}
	}
	return 1, nil
}

func (m *mockTransactionRepo) FindByDedupeHash(
	ctx context.Context,
	budgetID uuid.UUID,
	hash string,
) (*model.Transaction, error) {
	return result[*model.Transaction](m.Called(ctx, budgetID, hash))
}

func (m *mockTransactionRepo) CreateDeduped(
	ctx context.Context,
	txn model.Transaction,
) (*model.Transaction, bool, error) {
	args := m.Called(ctx, txn)
	if obj := args.Get(0); obj != nil {
		return obj.(*model.Transaction), args.Bool(1), args.Error(2)
	}
	return nil, args.Bool(1), args.Error(2)
}

func (m *mockTransactionRepo) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	return m.Called(ctx, budgetId, id).Error(0)
}

func (m *mockTransactionRepo) GetAll(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) ([]model.Transaction, error) {
	return result[[]model.Transaction](m.Called(ctx, budgetId, filter))
}

func (m *mockTransactionRepo) GetFacets(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) (model.TransactionFacets, error) {
	return result[model.TransactionFacets](m.Called(ctx, budgetId, filter))
}

func (m *mockTransactionRepo) GetAllNormalized(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) (model.PaginatedResponse[model.Transaction], error) {
	return result[model.PaginatedResponse[model.Transaction]](m.Called(ctx, budgetId, filter))
}

func (m *mockTransactionRepo) GetById(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
) (*model.Transaction, error) {
	return result[*model.Transaction](m.Called(ctx, budgetId, id))
}

func (m *mockTransactionRepo) Update(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	txn model.Transaction,
) error {
	return m.Called(ctx, budgetId, id, txn).Error(0)
}

func (m *mockTransactionRepo) UpdateLocation(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	lat *float64,
	lng *float64,
	name *string,
	source *model.LocationSource,
) error {
	return m.Called(ctx, budgetId, id, lat, lng, name, source).Error(0)
}

func (m *mockTransactionRepo) TransitionStatus(
	ctx context.Context,
	budgetId, id uuid.UUID,
	from, to model.TransactionStatus,
) (bool, error) {
	args := m.Called(ctx, budgetId, id, from, to)
	return args.Bool(0), args.Error(1)
}

func (m *mockTransactionRepo) Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	return result[[]model.Transaction](m.Called(ctx, txn))
}

func (m *mockTransactionRepo) LockTransferAccounts(ctx context.Context, budget uuid.UUID, ids []uuid.UUID) error {
	for _, call := range m.ExpectedCalls {
		if call.Method == "LockTransferAccounts" {
			return m.Called(ctx, budget, ids).Error(0)
		}
	}
	return nil
}

func (m *mockTransactionRepo) LockForDedupe(context.Context, uuid.UUID, uuid.UUID, float64) error {
	return nil
}

type mockCipherPredictionRepo struct {
	mock.Mock
	// Not testify expectations: most tests don't care about these.
	reviewed   []uuid.UUID
	deletedFor []uuid.UUID
}

func (m *mockCipherPredictionRepo) Create(
	ctx context.Context,
	p model.CipherPredictionRecord,
) (*model.CipherPredictionRecord, error) {
	return result[*model.CipherPredictionRecord](m.Called(ctx, p))
}

func (m *mockCipherPredictionRepo) GetAll(
	ctx context.Context,
	budgetID uuid.UUID,
) ([]model.CipherPredictionRecord, error) {
	return result[[]model.CipherPredictionRecord](m.Called(ctx, budgetID))
}

func (m *mockCipherPredictionRepo) GetByTransactionID(
	ctx context.Context,
	budgetID uuid.UUID,
	txnID uuid.UUID,
) (*model.CipherPredictionRecord, error) {
	return result[*model.CipherPredictionRecord](m.Called(ctx, budgetID, txnID))
}

func (m *mockCipherPredictionRepo) MarkLearned(ctx context.Context, budgetID uuid.UUID, txnID uuid.UUID) error {
	return m.Called(ctx, budgetID, txnID).Error(0)
}

func (m *mockCipherPredictionRepo) MarkLearnFailed(
	ctx context.Context,
	budgetID uuid.UUID,
	txnID uuid.UUID,
	reason string,
) error {
	return m.Called(ctx, budgetID, txnID, reason).Error(0)
}

func (m *mockCipherPredictionRepo) ListPendingLearning(
	ctx context.Context,
	budgetID uuid.UUID,
	limit int,
	retryFailed bool,
) ([]model.LearningCandidate, error) {
	return result[[]model.LearningCandidate](m.Called(ctx, budgetID, limit, retryFailed))
}

func (m *mockCipherPredictionRepo) LearningStats(
	ctx context.Context,
	budgetID uuid.UUID,
) (model.LearningStats, error) {
	return result[model.LearningStats](m.Called(ctx, budgetID))
}

func (m *mockCipherPredictionRepo) MarkUserCorrected(
	ctx context.Context,
	budgetID uuid.UUID,
	txnID uuid.UUID,
	actualPayeeID *uuid.UUID,
	actualCategoryID *uuid.UUID,
) error {
	return m.Called(ctx, budgetID, txnID, actualPayeeID, actualCategoryID).Error(0)
}

func (m *mockCipherPredictionRepo) MarkReviewed(_ context.Context, _ uuid.UUID, txnID uuid.UUID) error {
	m.reviewed = append(m.reviewed, txnID)
	return nil
}

func (m *mockCipherPredictionRepo) DeleteByTransactionID(_ context.Context, _ uuid.UUID, txnID uuid.UUID) error {
	m.deletedFor = append(m.deletedFor, txnID)
	return nil
}

type mockTransactionEmbeddingRepo struct{ mock.Mock }

func (m *mockTransactionEmbeddingRepo) SearchSimilar(
	ctx context.Context,
	budgetID uuid.UUID,
	amount float64,
	embedding []float64,
	limit int,
) ([]model.TransactionEmbedding, error) {
	return result[[]model.TransactionEmbedding](m.Called(ctx, budgetID, amount, embedding, limit))
}

func (m *mockTransactionEmbeddingRepo) Upsert(
	ctx context.Context,
	data model.TransactionEmbedding,
	embedding []float64,
) error {
	return m.Called(ctx, data, embedding).Error(0)
}

type mockCipherClient struct{ mock.Mock }

func (m *mockCipherClient) SuggestCategoryDescription(
	ctx context.Context,
	req model.CategoryDescriptionContext,
) (*CategoryDescriptionResponse, error) {
	return result[*CategoryDescriptionResponse](m.Called(ctx, req))
}

func (m *mockCipherClient) GenerateTransactionEmbedding(
	ctx context.Context,
	req TransactionEmbeddingRequest,
) (*TransactionEmbeddingResponse, error) {
	return result[*TransactionEmbeddingResponse](m.Called(ctx, req))
}

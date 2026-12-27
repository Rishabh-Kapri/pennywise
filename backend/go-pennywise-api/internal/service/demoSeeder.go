package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// demoSeeder creates the demo user and a budget with one of everything.
type demoSeeder struct {
	users      repository.AuthRepository
	providers  repository.GoogleProviderRepository
	budgets    repository.BudgetRepository
	groups     repository.CategoryGroupRepository
	categories repository.CategoryRepository
	payees     repository.PayeesRepository
	accounts   repository.AccountRepository
	rules      repository.PayeeRuleRepository
	tx         repository.DBTxn
	bulk       repository.BulkInserter
}

// seed creates the demo auth user with a fully populated budget in a
// SINGLE database transaction: an interrupted or failed seed rolls back to
// nothing, so retries can never pollute the database with partial data. Bulk
// COPY is used for transactions and monthly budgets to keep the whole seed to
// a handful of round trips (important on remote databases). Concurrent first
// logins are safe: the loser of the auth_providers unique constraint rolls
// back entirely and falls back to looking up the winner's user.
func (s demoSeeder) seed(ctx context.Context) (*model.UserWithCredentials, error) {
	log := logger.Logger(ctx)
	log.Info("seeding demo user", "googleId", demoGoogleID)
	start := time.Now()

	var userWithCreds *model.UserWithCredentials
	var authUser *model.AuthUser
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		var err error
		authUser, err = s.users.CreateUser(ctx)
		if err != nil {
			return fmt.Errorf("error creating auth user: %w", err)
		}

		budget, err := s.budgets.Create(ctx, demoBudgetName, authUser.ID)
		if err != nil {
			return fmt.Errorf("error creating demo budget: %w", err)
		}

		categoryIDs, metadata, err := s.seedCategories(ctx, budget.ID)
		if err != nil {
			return err
		}
		payeeIDs, accountIDs, err := s.seedAccountsAndPayees(ctx, budget.ID, metadata)
		if err != nil {
			return err
		}
		if err := s.seedPayeeRules(ctx, budget.ID, payeeIDs, categoryIDs); err != nil {
			return err
		}

		err = s.budgets.UpdateById(ctx, budget.ID, model.Budget{
			Name:       demoBudgetName,
			IsSelected: true, // first budget for this user
			Metadata:   *metadata,
		})
		if err != nil {
			return fmt.Errorf("error updating budget metadata: %w", err)
		}

		if err := s.seedHistory(ctx, budget.ID, payeeIDs, accountIDs, categoryIDs); err != nil {
			return err
		}

		userWithCreds, err = s.providers.Create(
			ctx, authUser.ID,
			demoGoogleID, model.GoogleOAuthClientTypeWeb, demoUserName, "", demoUserEmail,
		)
		if err != nil {
			return fmt.Errorf("error creating demo provider: %w", err)
		}
		return nil
	})
	if err != nil {
		// a concurrent login may have won the auth_providers unique
		// constraint; our transaction rolled back, use the winner's user
		existing, lookupErr := s.providers.GetUserByGoogleIDAndClientType(
			ctx,
			demoGoogleID,
			model.GoogleOAuthClientTypeWeb,
		)
		if lookupErr != nil {
			return nil, fmt.Errorf("demoService.seedDemoUser; %w", err)
		}
		return existing, nil
	}
	userWithCreds.AuthUser = authUser

	log.Info("demo user seeded",
		"authUserId", authUser.ID,
		"durationMs", time.Since(start).Milliseconds(),
	)
	return userWithCreds, nil
}

// seedHistory adds a year of transactions, with the messages, statements,
// budgets and predictions that go with them.
func (s demoSeeder) seedHistory(
	ctx context.Context,
	budgetID uuid.UUID,
	payeeIDs, accountIDs, categoryIDs map[string]uuid.UUID,
) error {
	now := time.Now()
	txnRows, err := buildDemoSeedRows(now, payeeIDs, accountIDs, categoryIDs)
	if err != nil {
		return err
	}
	txnCopy := make([][]any, len(txnRows))
	for i, r := range txnRows {
		txnCopy[i] = []any{
			r.id, budgetID, r.date, r.payeeID, r.categoryID,
			r.accountID, r.amount, "", r.transferAccountID, r.transferTransactionID,
		}
	}
	_, err = s.bulk.BulkInsert(ctx, "transactions",
		[]string{
			"id", "budget_id", "date", "payee_id", "category_id",
			"account_id", "amount", "note", "transfer_account_id", "transfer_transaction_id",
		},
		txnCopy,
	)
	if err != nil {
		return fmt.Errorf("error bulk inserting transactions: %w", err)
	}

	if err := s.seedEvidence(ctx, budgetID, txnRows, payeeIDs, accountIDs); err != nil {
		return err
	}
	if err := s.seedMonthlyBudgets(ctx, budgetID, now, categoryIDs); err != nil {
		return err
	}
	return s.seedPredictions(ctx, budgetID, txnRows, payeeIDs, accountIDs, categoryIDs)
}

func (s demoSeeder) seedEvidence(
	ctx context.Context,
	budgetID uuid.UUID,
	txnRows []seedTxnRow,
	payeeIDs, accountIDs map[string]uuid.UUID,
) error {
	sourceRows, statementRows, err := buildDemoEvidenceRows(budgetID, txnRows, payeeIDs, accountIDs)
	if err != nil {
		return err
	}
	_, err = s.bulk.BulkInsert(ctx, "statement_imports",
		[]string{"id", "budget_id", "file_name", "file_hash", "status", "page_count", "pages_processed", "default_account_id", "sections", "dropped_rows", "source_text"},
		statementRows,
	)
	if err != nil {
		return fmt.Errorf("error bulk inserting demo statements: %w", err)
	}
	_, err = s.bulk.BulkInsert(ctx, "transaction_sources",
		[]string{"id", "budget_id", "transaction_id", "kind", "raw_text", "channel", "merchant", "vpa", "ref", "account_hint", "direction", "amount", "currency", "occurred_on", "occurred_at", "rewards_points", "statement_import_id", "origin"},
		sourceRows,
	)
	if err != nil {
		return fmt.Errorf("error bulk inserting demo transaction sources: %w", err)
	}
	return nil
}

func (s demoSeeder) seedMonthlyBudgets(
	ctx context.Context,
	budgetID uuid.UUID,
	now time.Time,
	categoryIDs map[string]uuid.UUID,
) error {
	monthlyRows, err := buildDemoMonthlyRows(now, categoryIDs)
	if err != nil {
		return err
	}
	monthlyCopy := make([][]any, len(monthlyRows))
	for i, r := range monthlyRows {
		monthlyCopy[i] = []any{r.month, budgetID, r.categoryID, r.budgeted}
	}
	_, err = s.bulk.BulkInsert(ctx, "monthly_budgets",
		[]string{"month", "budget_id", "category_id", "budgeted"},
		monthlyCopy,
	)
	if err != nil {
		return fmt.Errorf("error bulk inserting monthly budgets: %w", err)
	}
	return nil
}

func (s demoSeeder) seedPredictions(
	ctx context.Context,
	budgetID uuid.UUID,
	txnRows []seedTxnRow,
	payeeIDs, accountIDs, categoryIDs map[string]uuid.UUID,
) error {
	predictionRows, err := buildDemoPredictionRows(txnRows, payeeIDs, accountIDs, categoryIDs)
	if err != nil {
		return err
	}
	predictionCopy := make([][]any, len(predictionRows))
	for i, r := range predictionRows {
		predictionCopy[i] = []any{
			budgetID, r.txnID, r.emailText, r.reasoning, r.metadata,
			r.amount, r.extractedAccount, r.extractedMerchant,
			r.predictedPayeeID, r.predictedCategoryID,
			r.payeeConf, r.catConf, string(r.source),
			r.hasUserCorrected, r.actualPayeeID, r.actualCategoryID, r.createdAt,
		}
	}
	_, err = s.bulk.BulkInsert(ctx, "cipher_predictions",
		[]string{
			"budget_id", "transaction_id", "email_text", "llm_reasoning", "metadata",
			"amount", "extracted_account", "extracted_payee",
			"predicted_payee_id", "predicted_category_id",
			"payee_confidence", "category_confidence", "source",
			"has_user_corrected", "actual_payee_id", "actual_category_id", "created_at",
		},
		predictionCopy,
	)
	if err != nil {
		return fmt.Errorf("error bulk inserting cipher predictions: %w", err)
	}
	return nil
}

// seedCategories creates the system groups (internal master + inflow, credit
// card payments) and the demo template groups, mirroring budgetService.Create.
func (s demoSeeder) seedCategories(
	ctx context.Context,
	budgetID uuid.UUID,
) (map[string]uuid.UUID, *model.BudgetMetadata, error) {
	masterGroup, err := s.groups.Create(ctx, model.CategoryGroup{
		Name: "Internal Master Category", BudgetID: budgetID, IsSystem: true,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("error creating internal master category group: %w", err)
	}
	ccGroup, err := s.groups.Create(ctx, model.CategoryGroup{
		Name: "Credit Card Payments", BudgetID: budgetID, IsSystem: true,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("error creating credit card category group: %w", err)
	}
	inflowCat, err := s.categories.Create(ctx, model.Category{
		Name: demoInflowCategory, BudgetID: budgetID, CategoryGroupID: masterGroup.ID, IsSystem: true,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("error creating inflow category: %w", err)
	}

	categoryIDs := map[string]uuid.UUID{demoInflowCategory: inflowCat.ID}
	for _, templateGroup := range demoTemplateGroups() {
		group, err := s.groups.Create(ctx, model.CategoryGroup{
			Name: templateGroup.Name, BudgetID: budgetID,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("error creating category group %q: %w", templateGroup.Name, err)
		}
		for _, templateCategory := range templateGroup.Categories {
			category, err := s.categories.Create(ctx, model.Category{
				Name: templateCategory.Name, BudgetID: budgetID, CategoryGroupID: group.ID,
			})
			if err != nil {
				return nil, nil, fmt.Errorf("error creating category %q: %w", templateCategory.Name, err)
			}
			categoryIDs[category.Name] = category.ID
		}
	}

	metadata := &model.BudgetMetadata{
		InflowCategoryID: inflowCat.ID,
		CCGroupID:        ccGroup.ID,
		// StartingBalPayeeID is filled in by seedAccountsAndPayees
	}
	return categoryIDs, metadata, nil
}

// seedPayeeRules maps UPI handles / bank narration strings to seeded payees
// and categories so the demo shows rule-based classification in action.
func (s demoSeeder) seedPayeeRules(
	ctx context.Context,
	budgetID uuid.UUID,
	payeeIDs, categoryIDs map[string]uuid.UUID,
) error {
	for _, rule := range demoPayeeRules() {
		payeeID, ok := payeeIDs[rule.payee]
		if !ok {
			return fmt.Errorf("demo seed; rule payee %q not found", rule.payee)
		}
		categoryID, ok := categoryIDs[rule.category]
		if !ok {
			return fmt.Errorf("demo seed; rule category %q not found", rule.category)
		}
		err := s.rules.CreatePayeeRule(ctx, model.PayeeRule{
			BudgetID:    budgetID,
			PayeeID:     payeeID,
			CategoryID:  &categoryID,
			MatchString: rule.matchString,
			MatchType:   rule.matchType,
		})
		if err != nil {
			return fmt.Errorf("error creating payee rule %q: %w", rule.matchString, err)
		}
	}
	return nil
}

// seedAccountsAndPayees creates the demo accounts with their transfer payees
// (mirroring accountService.Create), the starting balance payee, and the
// regular demo payees.
func (s demoSeeder) seedAccountsAndPayees(
	ctx context.Context,
	budgetID uuid.UUID,
	metadata *model.BudgetMetadata,
) (payeeIDs, accountIDs map[string]uuid.UUID, err error) {
	startingPayee, err := s.payees.Create(ctx, model.Payee{
		Name: demoStartingBal, BudgetID: budgetID,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("error creating starting balance payee: %w", err)
	}
	metadata.StartingBalPayeeID = startingPayee.ID
	payeeIDs = map[string]uuid.UUID{demoStartingBal: startingPayee.ID}

	accountIDs = make(map[string]uuid.UUID)
	for _, account := range demoAccounts() {
		account.BudgetID = budgetID
		created, err := s.accounts.Create(ctx, account)
		if err != nil {
			return nil, nil, fmt.Errorf("error creating account %q: %w", account.Name, err)
		}
		transferPayee, err := s.payees.Create(ctx, model.Payee{
			Name:              "Transfer : " + account.Name,
			BudgetID:          budgetID,
			TransferAccountID: &created.ID,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("error creating transfer payee for %q: %w", account.Name, err)
		}
		if err := s.accounts.UpdateTransferPayee(ctx, created.ID, transferPayee.ID); err != nil {
			return nil, nil, fmt.Errorf("error linking transfer payee for %q: %w", account.Name, err)
		}
		accountIDs[account.Name] = created.ID
		payeeIDs[transferPayee.Name] = transferPayee.ID
	}

	for _, name := range demoPayeeNames() {
		payee, err := s.payees.Create(ctx, model.Payee{Name: name, BudgetID: budgetID})
		if err != nil {
			return nil, nil, fmt.Errorf("error creating payee %q: %w", name, err)
		}
		payeeIDs[name] = payee.ID
	}
	return payeeIDs, accountIDs, nil
}

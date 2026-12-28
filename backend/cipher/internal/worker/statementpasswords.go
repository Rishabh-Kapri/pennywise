package worker

import (
	"context"
	"sort"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// StatementPasswords are the passwords to try on a statement: the one typed at
// upload and the accounts' saved ones. They are opened with Box
// (LLM_CREDENTIALS_KEY, the key the API sealed them with). Without Repo no saved
// one is tried, and without Box only one typed in plain text.
type StatementPasswords struct {
	Repo repository.StatementPasswordRepository
	Box  *utils.SecretBox
}

// typed returns the password typed at upload. The API seals it; jobs
// queued before that carry it in plain text. One that can't be opened
// (no key, or a different one) is logged and skipped, so the saved passwords
// still get their turn.
func (s StatementPasswords) typed(ctx context.Context, p model.StatementInput) string {
	if len(p.SealedPassword) == 0 {
		return p.Password
	}
	log := logger.Logger(ctx)
	if s.Box == nil {
		log.Warn("statement has a typed password, but LLM_CREDENTIALS_KEY isn't set on cipher")
		return ""
	}
	password, err := s.Box.Open(p.SealedPassword)
	if err != nil {
		log.Warn("couldn't open the typed statement password", "error", err)
		return ""
	}
	return password
}

type savedStatementPassword struct {
	accountID uuid.UUID
	password  string
}

// saved opens the budget's saved statement passwords, in account
// order so retries try them the same way. One that won't open (the
// key changed) is skipped: the PDF may not need it. Only counts are logged.
func (s StatementPasswords) saved(ctx context.Context, budgetID uuid.UUID) []savedStatementPassword {
	if s.Repo == nil || s.Box == nil {
		logger.Logger(ctx).Warn("saved statement passwords unavailable (no repository or LLM_CREDENTIALS_KEY)")
		return nil
	}
	sealed, err := s.Repo.ListByBudget(ctx, budgetID)
	if err != nil {
		logger.Logger(ctx).Warn("saved statement passwords not loaded", "error", err)
		return nil
	}
	out := make([]savedStatementPassword, 0, len(sealed))
	for accountID, box := range sealed {
		pw, err := s.Box.Open(box)
		if err != nil {
			logger.Logger(ctx).Warn("saved statement password not opened", "accountId", accountID, "error", err)
			continue
		}
		out = append(out, savedStatementPassword{accountID, pw})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].accountID.String() < out[b].accountID.String() })
	logger.Logger(ctx).Info("saved statement passwords loaded", "saved", len(sealed), "opened", len(out))
	return out
}

// onlyOwner reports whether saved[i]'s password belongs to no other account.
func onlyOwner(saved []savedStatementPassword, i int) bool {
	for k, c := range saved {
		if k != i && c.password == saved[i].password {
			return false
		}
	}
	return true
}

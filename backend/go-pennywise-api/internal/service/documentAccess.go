package service

import (
	"context"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

type DocumentAccessPolicy struct {
	repo   repository.DocumentSharing
	mail   repository.MailConnectionRepository
	writes repository.AuditedTxn
}

func NewDocumentAccessPolicy(repo repository.DocumentSharing, mail repository.MailConnectionRepository, writes repository.AuditedTxn) *DocumentAccessPolicy {
	return &DocumentAccessPolicy{repo, mail, writes}
}

// One snapshot per request. Never cache a grant across requests or budgets.
type accessKey struct{}
type documentAccess struct {
	user, owner uuid.UUID
	mailOwners  map[string]uuid.UUID
	grants      map[uuid.UUID]map[string]bool
}

func (p *DocumentAccessPolicy) Load(ctx context.Context) (context.Context, error) {
	user, _ := utils.UserIDFromContext(ctx)
	if utils.VerifiedInternalFromContext(ctx) || utils.APIKeyFromContext(ctx) != nil {
		user = uuid.Nil
	}
	return p.As(ctx, user)
}

// As gives ctx what user may open, uuid.Nil being no one. Load is for requests;
// this is for work a user asked for that a service carries out.
func (p *DocumentAccessPolicy) As(ctx context.Context, user uuid.UUID) (context.Context, error) {
	a := documentAccess{}
	if user != uuid.Nil {
		owner, grants, err := p.repo.Shared(ctx, utils.MustBudgetID(ctx))
		if err != nil {
			return ctx, err
		}
		owners, err := p.repo.MailOwners(ctx, utils.MustBudgetID(ctx))
		if err != nil {
			return ctx, err
		}
		a = documentAccess{user, owner, owners, grants}
	}
	ids := []uuid.UUID{}
	if a.user != uuid.Nil {
		ids = append(ids, a.user)
		for id, g := range a.grants {
			if g[""] {
				ids = append(ids, id)
			}
		}
	}
	ctx = utils.WithOriginalReaders(ctx, ids)
	mailboxes := []string{}
	for account := range a.mailOwners {
		if a.email(account) {
			mailboxes = append(mailboxes, account)
		}
	}
	ctx = utils.WithReadableMailboxes(ctx, mailboxes)
	return context.WithValue(ctx, accessKey{}, a), nil
}

func access(ctx context.Context) documentAccess {
	a, _ := ctx.Value(accessKey{}).(documentAccess)
	return a
}
func (a documentAccess) statement(importer *uuid.UUID) bool {
	return a.user != uuid.Nil && importer != nil && *importer != uuid.Nil && (a.user == *importer || a.grants[*importer][""])
}

// Mailbox ownership survives disconnect. Unattributed legacy alerts predate editor connections.
func (a documentAccess) email(account string) bool {
	if a.user == uuid.Nil {
		return false
	}
	if account == "" {
		return a.user == a.owner
	}
	account = strings.ToLower(account)
	u, ok := a.mailOwners[account]
	return ok && (a.user == u || a.grants[u][account])
}
func (a documentAccess) sms(origin *model.SMSOrigin) bool {
	return a.user != uuid.Nil && origin != nil && origin.UserID != uuid.Nil && (origin.UserID == a.user || a.grants[origin.UserID]["sms"])
}
func (a documentAccess) message(m *model.InboundMessage) bool {
	if m.Source == model.MessageSourceSMS {
		return a.sms(m.SMSOrigin)
	}
	return m.Source != model.MessageSourceEmail || a.email(m.MailAccount)
}

func (p *DocumentAccessPolicy) Preference(ctx context.Context, connection *uuid.UUID, sms bool, share *bool) (bool, error) {
	a := access(ctx)
	if a.user == uuid.Nil {
		return false, ErrUndoDenied
	}
	b := utils.MustBudgetID(ctx)
	mailbox, kind := "", "SET_STATEMENT_SHARING"
	if sms {
		mailbox, kind = "sms", "SET_SMS_SHARING"
	} else if connection != nil {

		list, err := p.mail.ListByBudget(ctx, b)
		if err != nil {
			return false, err
		}
		for _, c := range list {
			if c.ID == *connection && c.ConnectedBy != nil && *c.ConnectedBy == a.user {
				mailbox = strings.ToLower(c.Account)
				break
			}
		}
		if mailbox == "" {
			return false, repository.ErrNotFound
		}
		kind = "SET_EMAIL_SHARING"
	}
	if share == nil {
		return a.grants[a.user][mailbox], nil
	}
	err := p.writes.Do(ctx, operation(ctx, kind), func(ctx context.Context) error {
		return p.repo.SetShared(ctx, b, a.user, mailbox, *share)
	})
	return *share, err
}

// Only sanitize response objects, after reconciliation and source recording.
func PresentStatement(ctx context.Context, imp *model.StatementImport) {
	if access(ctx).statement(imp.ImportedBy) {
		return
	}
	imp.OriginalPrivate = true
	imp.HasFile = false
	imp.FileName = "Private statement"
	imp.Error = nil
	imp.Stage = ""
	for i := range imp.Sections {
		for j := range imp.Sections[i].Rows {
			imp.Sections[i].Rows[j].RawDescription = ""
		}
	}
}
func PresentReconciliation(ctx context.Context, rec *model.StatementReconciliation) {
	PresentStatement(ctx, &rec.Import)
	if !rec.Import.OriginalPrivate {
		return
	}
	clearRows := func(rows []model.StatementRow) {
		for i := range rows {
			rows[i].RawDescription = ""
		}
	}
	for i := range rec.Sections {
		section := &rec.Sections[i]
		clearRows(section.Missing)
		clearRows(section.Covered)
		for j := range section.Matched {
			match := &section.Matched[j]
			match.Row.RawDescription = ""
			clearRows(match.OtherRows)
		}
		for _, f := range section.Findings {
			if f.Row != nil {
				f.Row.RawDescription = ""
			}
		}
	}
}

// Old prediction snapshots have no reliable mailbox key. Shared readers use
// the permission-filtered sources endpoint for the message itself.
func PresentPrediction(ctx context.Context, old *model.Prediction, current *model.CipherPredictionRecord) {

	if old != nil {
		old.EmailText = ""
	}
	if current != nil {
		current.EmailText = nil
		current.LLMReasoning = nil
		current.Metadata = nil
		current.LearnError = nil
	}
}

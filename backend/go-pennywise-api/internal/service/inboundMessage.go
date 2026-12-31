package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

const (
	defaultMessageListLimit = 50
	maxMessageListLimit     = 200
)

// MessageList is GET /api/messages: the budget's messages in one status, and
// how many it has in each.
type MessageList struct {
	Status model.InboundMessageStatus         `json:"status"`
	Items  []model.InboundMessage             `json:"items"`
	Counts map[model.InboundMessageStatus]int `json:"counts"`
}

// pageLimit is the asked limit, capped, or fallback when none was asked for.
func pageLimit(limit, fallback, most int) int {
	if limit <= 0 {
		return fallback
	}
	return min(limit, most)
}

// InboundMessageService answers where the budget's bank messages stand. The
// budget comes from ctx.
type InboundMessageService struct {
	messages repository.InboundMessageRepository
}

func NewInboundMessageService(messages repository.InboundMessageRepository) *InboundMessageService {
	return &InboundMessageService{messages: messages}
}

// List returns up to limit messages in status, newest change first.
// CodeInvalidArgument for an unknown status.
func (s *InboundMessageService) List(
	ctx context.Context,
	status model.InboundMessageStatus,
	limit int,
) (MessageList, error) {
	if !status.Valid() {
		return MessageList{}, errs.New(errs.CodeInvalidArgument, "unknown message status %q", status)
	}
	limit = pageLimit(limit, defaultMessageListLimit, maxMessageListLimit)
	budgetID := utils.MustBudgetID(ctx)

	a := access(ctx)
	mailboxes := []string{}
	if a.user != uuid.Nil {
		mailboxes = append(mailboxes, "sms:"+a.user.String())
		for id, grant := range a.grants {
			if grant["sms"] {
				mailboxes = append(mailboxes, "sms:"+id.String())
			}
		}
	}
	if a.email("") {
		mailboxes = append(mailboxes, "")
	}
	for account := range a.mailOwners {
		if a.email(account) {
			mailboxes = append(mailboxes, account)
		}
	}
	items, err := s.messages.List(ctx, budgetID, status, limit, mailboxes)
	if err != nil {
		return MessageList{}, errs.Wrap(errs.CodeInternalError, "list messages", err)
	}
	counts, err := s.messages.CountByStatus(ctx, budgetID, mailboxes)
	if err != nil {
		return MessageList{}, errs.Wrap(errs.CodeInternalError, "count messages", err)
	}
	visible := make([]model.InboundMessage, 0, len(items))
	for _, item := range items {
		if a.message(&item) {
			visible = append(visible, item)
		}
	}
	return MessageList{Status: status, Items: visible, Counts: counts}, nil
}

// waitingShown is how many waiting messages are described.
const waitingShown = 20

// Waiting lists what is parked for the user, without a word of the messages.
func (s *InboundMessageService) Waiting(ctx context.Context) (model.WaitingMessages, error) {
	list, err := s.List(ctx, model.InboundMessageNeedsReview, waitingShown)
	if err != nil {
		return model.WaitingMessages{}, err
	}
	out := model.WaitingMessages{Count: list.Counts[model.InboundMessageNeedsReview], Items: []model.WaitingMessage{}}
	for _, m := range list.Items {
		item := model.WaitingMessage{ID: m.ID, Source: m.Source, ReceivedOn: m.CreatedAt.Format(time.DateOnly)}
		if r := m.Review; r != nil {
			item.Reason = r.Reason
			entities := r.Entities
			if r.Draft != nil {
				entities, item.Direction = &r.Draft.Entities, r.Draft.Verdict.Type
			}
			if entities != nil {
				item.Merchant, item.Amount, item.Currency = entities.Merchant, entities.Amount, entities.Currency
				if !entities.Date.IsZero() {
					item.Date = entities.Date.Format(time.DateOnly)
				}
			}
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

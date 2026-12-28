package service

import (
	"context"
	"encoding/json"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSourceMessage(t *testing.T) {
	f := newParkedAtPredict(t)
	owner, other := uuid.New(), uuid.New()
	msg := model.ReceivedMessage{Source: "email", Provider: "gmail", ExternalID: "m1", MailAccount: "bills@example.com", Subject: "Your bill", Body: "It is due soon"}
	payload, err := json.Marshal(msg)
	require.NoError(t, err)
	f.store.jobs[f.received.ID].Payload = payload
	f.messages.rows[msg.Key(f.budget)].MailAccount = msg.MailAccount
	as := func(budget, user uuid.UUID, shared bool) context.Context {
		return context.WithValue(utils.WithBudgetID(t.Context(), budget), accessKey{}, documentAccess{
			user: user, owner: owner, mailOwners: map[string]uuid.UUID{msg.MailAccount: owner},
			grants: map[uuid.UUID]map[string]bool{owner: {msg.MailAccount: shared}},
		})
	}
	withoutStore := NewJobs(JobDeps{Messages: f.messages})
	_, err = withoutStore.Review.SourceMessage(as(f.budget, owner, false), "email:gmail:m1")
	require.True(t, errs.HasCode(err, errs.CodeJobNotFound))

	got, err := f.svc.SourceMessage(as(f.budget, owner, false), "email:gmail:m1")
	require.NoError(t, err)
	require.Equal(t, msg, got)
	_, err = f.svc.SourceMessage(as(f.budget, other, true), "email:gmail:m1")
	require.NoError(t, err, "shared with the budget")

	for name, tc := range map[string]struct {
		ctx context.Context
		key string
	}{
		"another member's private mail": {as(f.budget, other, false), "email:gmail:m1"},
		"no access loaded":              {utils.WithBudgetID(t.Context(), f.budget), "email:gmail:m1"},
		"another budget":                {as(uuid.New(), owner, false), "email:gmail:m1"},
		"another message":               {as(f.budget, owner, false), "email:gmail:m2"},
		"not a message":                 {as(f.budget, owner, false), "m1"},
		"no source":                     {as(f.budget, owner, false), ""},
	} {
		_, err := f.svc.SourceMessage(tc.ctx, tc.key)
		require.True(t, errs.HasCode(err, errs.CodeJobNotFound), "%s: %v", name, err)
	}
}

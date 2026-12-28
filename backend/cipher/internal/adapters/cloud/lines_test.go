package cloud

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
)

type seen struct {
	ports.CheckTransaction
	body string
}

func (s *seen) Check(_ context.Context, msg ports.Message) (ports.TxnVerdict, error) {
	s.body = msg.Body
	return ports.TxnVerdict{}, nil
}

// An email's Body joins its lines, which once made "Verma," and "Rs.640.00" one
// word and hid the amount with the name.
func TestAmountAfterANameReachesTheModel(t *testing.T) {
	model := &seen{}
	_, err := Checker{Next: model}.Check(context.Background(), ports.Message{
		Subject: "Alert",
		Body:    "Dear Asha Verma,Rs.640.00 has been debited from account 4321on 25-12-26.Ref 743091621322",
		Lines:   "Dear Asha Verma,\nRs.640.00 has been debited from account 4321\non 25-12-26.\nRef 743091621322",
	})
	require.NoError(t, err)
	require.Equal(t, "Subject: Alert\nDear [name 1]\nRs.640.00 has been debited from account 4321\non 25-12-26.\nRef [number 2]", model.body)
}

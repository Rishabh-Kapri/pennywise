package resolver

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"syscall"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// ownServer is a model on the owner's own server. When that server doesn't
// answer at all, the call fails with CodeAIModelUnreachable, so a job can wait
// for it to come back.
type ownServer struct{ llm.LLM }

func (s ownServer) Chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) (*sharedModel.ChatResponse, error) {
	res, err := s.LLM.Chat(ctx, req, conversationID)
	if err != nil && ctx.Err() == nil && unreachable(err) {
		return res, errs.Wrap(errs.CodeAIModelUnreachable, "your AI server isn't answering", err)
	}
	return res, err
}

// gatewayStatuses are what a proxy or tunnel says when the server behind it is off.
var gatewayStatuses = []int{502, 503, 504, 521, 522, 523, 524, 530}

func unreachable(err error) bool {
	var dns *net.DNSError
	var dial *net.OpError
	switch {
	case errors.As(err, &dns):
		return true
	case errors.As(err, &dial):
		// A refused address (see transport.NewUserURLClient) isn't a server
		// that is off: waiting won't help.
		return dial.Timeout() || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) ||
			errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH) ||
			errors.Is(err, syscall.EHOSTDOWN)
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return true
	}
	return slices.Contains(gatewayStatuses, errs.StatusOf(err))
}

package providers

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
)

// newProviderClient calls a third party, so internal headers (service tokens,
// budget IDs) never go with its requests.
func newProviderClient(provider string, engine transport.Transport, headers map[string][]string) *transport.Client {
	return transport.NewClient(
		provider,
		engine,
		transport.WithDefaultHeaders(headers),
		transport.WithPropagateInternalHeaders(false),
	)
}

// eventReader turns one provider event into chunks and says whether the
// stream is over.
type eventReader func(event transport.SSEEvent, emit func(sharedModel.StreamChunk)) (done bool)

// streamChunks posts a streaming request and runs read over its events. The
// channel closes when the reader is done, the provider stops or ctx ends.
func streamChunks(
	ctx context.Context,
	client *transport.Client,
	path string,
	payload any,
	read eventReader,
) <-chan sharedModel.StreamChunk {
	ctx, cancel := context.WithCancel(ctx)
	chunks := make(chan sharedModel.StreamChunk, 1)

	headers := map[string][]string{"Accept": {"text/event-stream"}}
	res, err := transport.StreamPost(ctx, client, path, headers, payload)
	if err != nil {
		cancel()
		logger.Logger(ctx).Error("error while sending streaming " + path)
		chunks <- errorChunk(err.Error())
		close(chunks)
		return chunks
	}

	emit := func(chunk sharedModel.StreamChunk) {
		sendStreamChunk(ctx, chunks, chunk)
	}
	go func() {
		defer close(chunks)
		defer cancel() // stop the HTTP reader even when the provider keeps the connection open
		for event := range res.Events {
			if read(event, emit) || ctx.Err() != nil {
				return
			}
		}
	}()
	return chunks
}

func errorChunk(message string) sharedModel.StreamChunk {
	return sharedModel.StreamChunk{Type: sharedModel.ChunkEventError, Text: message}
}

func sendStreamChunk(
	ctx context.Context,
	events chan<- sharedModel.StreamChunk,
	chunk sharedModel.StreamChunk,
) bool {
	select {
	case events <- chunk:
		return true
	case <-ctx.Done():
		return false
	}
}

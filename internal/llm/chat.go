package llm

import "context"

type Chat struct {
	Events         <-chan StreamEvent
	Protocol       string
	Model          string
	UpstreamStatus int
}

func OpenChat(ctx context.Context, root string, messages []Message) (Chat, *Error) {
	snap, apiErr := ReadSnapshot(root)
	if apiErr != nil {
		return Chat{}, apiErr
	}
	client := UpstreamClient()
	var up Upstream
	if snap.Protocol == ProtocolAnthropic {
		up, apiErr = StreamAnthropic(ctx, client, snap.BaseURL, snap.Key, snap.DefaultModel, messages)
	} else {
		up, apiErr = StreamOpenAI(ctx, client, snap.BaseURL, snap.Key, snap.DefaultModel, messages)
	}
	if apiErr != nil {
		return Chat{}, apiErr
	}
	return Chat{
		Events:         up.Events,
		Protocol:       snap.Protocol,
		Model:          snap.DefaultModel,
		UpstreamStatus: up.Status,
	}, nil
}

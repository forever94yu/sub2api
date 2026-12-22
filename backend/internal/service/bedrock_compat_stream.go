package service

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
)

// Adapt runtime frames lazily so the shared stream consumer retains its timeout,
// cancellation, usage-draining and terminal-event checks.
func adaptBedrockResponseForAnthropicCompat(resp *http.Response) {
	resp.Header.Set("x-request-id", resp.Header.Get("x-amzn-requestid"))
	resp.Header.Set("Content-Type", "text/event-stream")
	resp.Body = &bedrockCompatReader{body: resp.Body, decoder: newBedrockEventStreamDecoder(resp.Body)}
}

type bedrockCompatReader struct {
	body    io.ReadCloser
	decoder *bedrockEventStreamDecoder
	pending bytes.Buffer
}

func (r *bedrockCompatReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for r.pending.Len() == 0 {
		payload, err := r.decoder.Decode()
		if err != nil {
			return 0, err
		}
		data := extractBedrockChunkData(payload)
		if len(data) == 0 {
			return 0, fmt.Errorf("invalid Bedrock chunk payload")
		}
		data = transformBedrockInvocationMetrics(data)
		_, _ = r.pending.WriteString("data: ")
		_, _ = r.pending.Write(data)
		_, _ = r.pending.WriteString("\n\n")
	}
	return r.pending.Read(p)
}

func (r *bedrockCompatReader) Close() error { return r.body.Close() }

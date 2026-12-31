package gollmfaultserver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

const createdUnix int64 = 1700000000

const doneEvent = "data: [DONE]\n\n"

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatChoice struct {
	Index        int         `json:"index"`
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type chatCompletion struct {
	ID      string       `json:"id"`
	Object  string       `json:"object"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Choices []chatChoice `json:"choices"`
	Usage   chatUsage    `json:"usage"`
}

type chunkDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

type chunkChoice struct {
	Index        int        `json:"index"`
	Delta        chunkDelta `json:"delta"`
	FinishReason *string    `json:"finish_reason"`
}

type chunk struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Created int64         `json:"created"`
	Model   string        `json:"model"`
	Choices []chunkChoice `json:"choices"`
}

type errorDetail struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

type errorEnvelope struct {
	Error errorDetail `json:"error"`
}

type modelEntry struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

type modelList struct {
	Object string       `json:"object"`
	Data   []modelEntry `json:"data"`
}

func marshal(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// requestID derives a stable id from the seed and the request number.
func requestID(seed int64, n uint64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%d", seed, n)))
	return "chatcmpl-" + hex.EncodeToString(sum[:12])
}

func splitTokens(answer string) []string {
	parts := strings.Split(answer, " ")
	tokens := make([]string, 0, len(parts))
	for i, p := range parts {
		if i < len(parts)-1 {
			p += " "
		}
		if p != "" {
			tokens = append(tokens, p)
		}
	}
	return tokens
}

func completionBody(id, model, answer string, promptTokens int) []byte {
	completion := len(splitTokens(answer))
	doc := chatCompletion{ID: id, Object: "chat.completion", Created: createdUnix, Model: model}
	doc.Choices = []chatChoice{{Index: 0, Message: chatMessage{Role: "assistant", Content: answer}, FinishReason: "stop"}}
	doc.Usage = chatUsage{PromptTokens: promptTokens, CompletionTokens: completion, TotalTokens: promptTokens + completion}
	return marshal(doc)
}

func newChunk(id, model string, d chunkDelta, finish *string) chunk {
	return chunk{ID: id, Object: "chat.completion.chunk", Created: createdUnix, Model: model, Choices: []chunkChoice{{Index: 0, Delta: d, FinishReason: finish}}}
}

func sseEvent(payload []byte) []byte {
	event := make([]byte, 0, len(payload)+8)
	event = append(event, "data: "...)
	event = append(event, payload...)
	return append(event, '\n', '\n')
}

func streamEvents(id, model, answer string) [][]byte {
	tokens := splitTokens(answer)
	events := make([][]byte, 0, len(tokens)+3)
	events = append(events, sseEvent(marshal(newChunk(id, model, chunkDelta{Role: "assistant"}, nil))))
	for _, tok := range tokens {
		events = append(events, sseEvent(marshal(newChunk(id, model, chunkDelta{Content: tok}, nil))))
	}
	stop := "stop"
	events = append(events, sseEvent(marshal(newChunk(id, model, chunkDelta{}, &stop))))
	return append(events, []byte(doneEvent))
}

func invalidBody(id string) []byte {
	return []byte(`{"id":"` + id + `","object":"chat.completion","choices":[{"index":0,"message":{"role":"assi`)
}

func invalidStreamEvents(id string) [][]byte {
	broken := []byte(`data: {"id":"` + id + `","choices":[{"delta":` + "\n\n")
	return [][]byte{broken, []byte(doneEvent)}
}

func errorBody(typ, code, message string) []byte {
	return marshal(errorEnvelope{Error: errorDetail{Message: message, Type: typ, Code: code}})
}

func modelsBody() []byte {
	return marshal(modelList{Object: "list", Data: []modelEntry{{ID: DefaultModel, Object: "model", Created: createdUnix, OwnedBy: "llm-fault-server"}}})
}

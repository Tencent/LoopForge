package runtime

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// The protocol translator lets a fixed-protocol harness drive a backend that
// speaks the other wire protocol:
//
//   - Anthropic-facing  POST /v1/messages         → OpenAI Chat Completions
//   - OpenAI-facing    POST /v1/chat/completions  → Anthropic Messages
//
// It also rewrites the model name so a harness-side model-catalog check never
// blocks a non-Anthropic model. The platform records the real backend model for
// cost accounting, independent of the alias the harness sees.

// TranslateTarget is the upstream backend the translator forwards to.
type TranslateTarget struct {
	BaseURL  string // already protocol-normalized service address
	Protocol string // AgentCLIProtocolChat or AgentCLIProtocolMessages
	APIKey   string
	// Model overrides the model in every incoming request; empty forwards the
	// request's own model.
	Model string
}

// Translator handles the two protocol edges and owns the upstream target.
type Translator struct {
	target      TranslateTarget
	client      *http.Client
	harnessAuth string // optional bearer token the harness must present
}

// NewTranslator builds a translator for target. harnessAuth, when non-empty,
// requires the harness to send `Authorization: Bearer <harnessAuth>`.
func NewTranslator(target TranslateTarget, harnessAuth string) *Translator {
	return &Translator{target: target, harnessAuth: harnessAuth, client: &http.Client{}}
}

func (t *Translator) authorized(r *http.Request) bool {
	if t.harnessAuth == "" {
		return true
	}
	return r.Header.Get("Authorization") == "Bearer "+t.harnessAuth
}

// ServeHTTP routes the harness-facing endpoints.
func (t *Translator) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !t.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/v1/messages", "/messages":
		t.serveAnthropicMessages(w, r)
	case "/v1/chat/completions", "/chat/completions":
		t.serveOpenAIChatCompletions(w, r)
	default:
		http.NotFound(w, r)
	}
}

// ---------- Anthropic Messages → OpenAI Chat Completions ----------

func (t *Translator) serveAnthropicMessages(w http.ResponseWriter, r *http.Request) {
	if t.target.Protocol != AgentCLIProtocolChat {
		http.Error(w, "translator target is not Chat Completions", http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var req anthropicMessagesRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid Messages request: "+err.Error(), http.StatusBadRequest)
		return
	}
	openAIReq := anthropicToOpenAI(req, t.target.Model)
	openAIReq.Stream = req.Stream
	t.forwardOpenAI(w, r, openAIReq, anthropicStreamAdapter{wantStream: req.Stream})
}

// ---------- OpenAI Chat Completions → Anthropic Messages ----------

func (t *Translator) serveOpenAIChatCompletions(w http.ResponseWriter, r *http.Request) {
	if t.target.Protocol != AgentCLIProtocolMessages {
		http.Error(w, "translator target is not Messages", http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var req openAIChatRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid Chat Completions request: "+err.Error(), http.StatusBadRequest)
		return
	}
	anthropicReq := openAIToAnthropic(req, t.target.Model)
	anthropicReq.Stream = req.Stream
	t.forwardAnthropic(w, r, anthropicReq, openAIStreamAdapter{wantStream: req.Stream})
}

// ---------- upstream forwarding ----------

func (t *Translator) upstreamURL(suffix string) (string, error) {
	base := strings.TrimRight(t.target.BaseURL, "/")
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/") + suffix
	u.RawPath = ""
	u.RawQuery = ""
	return u.String(), nil
}

func (t *Translator) forwardOpenAI(w http.ResponseWriter, r *http.Request, req openAIChatRequest, adapter streamAdapter) {
	endpoint, err := t.upstreamURL("/v1/chat/completions")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	t.forward(w, r, endpoint, "Authorization", "Bearer", req, adapter)
}

func (t *Translator) forwardAnthropic(w http.ResponseWriter, r *http.Request, req anthropicMessagesRequest, adapter streamAdapter) {
	endpoint, err := t.upstreamURL("/v1/messages")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	t.forward(w, r, endpoint, "x-api-key", "", req, adapter)
}

func (t *Translator) forward(w http.ResponseWriter, r *http.Request, endpoint, authHeader, authScheme string, payload any, adapter streamAdapter) {
	raw, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set(authHeader, authScheme+t.target.APIKey)

	resp, err := t.client.Do(req)
	if err != nil {
		http.Error(w, "upstream: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		http.Error(w, fmt.Sprintf("upstream HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), resp.StatusCode)
		return
	}
	if !adapter.streaming() {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		if err != nil {
			http.Error(w, "read upstream: "+err.Error(), http.StatusBadGateway)
			return
		}
		out, err := adapter.convertBody(body)
		if err != nil {
			http.Error(w, "convert upstream: "+err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(out)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	adapter.stream(w, resp.Body)
}

// streamAdapter converts one upstream wire format into the harness format.
type streamAdapter interface {
	streaming() bool
	// convertBody converts a complete non-streaming response.
	convertBody([]byte) ([]byte, error)
	// stream writes the harness-format SSE stream from the upstream body.
	stream(http.ResponseWriter, io.Reader)
}

// flushWriter flushes after every write when the ResponseWriter supports it.
type flushWriter struct {
	http.ResponseWriter
}

func (f flushWriter) Write(p []byte) (int, error) {
	n, err := f.ResponseWriter.Write(p)
	if fw, ok := f.ResponseWriter.(http.Flusher); ok {
		fw.Flush()
	}
	return n, err
}

// ---------- Anthropic request/response types ----------

type anthropicMessagesRequest struct {
	Model      string             `json:"model"`
	MaxTokens  int                `json:"max_tokens"`
	System     json.RawMessage    `json:"system"`
	Messages   []anthropicMessage `json:"messages"`
	Tools      []anthropicTool    `json:"tools"`
	ToolChoice json.RawMessage    `json:"tool_choice"`
	Stream     bool               `json:"stream"`
}

type anthropicMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type anthropicTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

type anthropicContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
}

// ---------- OpenAI request/response types ----------

type openAIChatRequest struct {
	Model      string          `json:"model"`
	Messages   []openAIMessage `json:"messages"`
	Tools      []openAITool    `json:"tools,omitempty"`
	ToolChoice json.RawMessage `json:"tool_choice,omitempty"`
	MaxTokens  int             `json:"max_tokens,omitempty"`
	Stream     bool            `json:"stream"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    json.RawMessage  `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type openAIToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function openAIToolCallFn `json:"function"`
}

type openAIToolCallFn struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAITool struct {
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}

type openAIFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type openAIChatResponse struct {
	ID      string             `json:"id"`
	Choices []openAIChatChoice `json:"choices"`
	Usage   openAIUsage        `json:"usage"`
}

type openAIChatChoice struct {
	Message      openAIMessage `json:"message"`
	FinishReason string        `json:"finish_reason"`
}

type openAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type anthropicMessageResponse struct {
	ID         string                  `json:"id"`
	Type       string                  `json:"type"`
	Role       string                  `json:"role"`
	Content    []anthropicContentBlock `json:"content"`
	StopReason string                  `json:"stop_reason"`
	Usage      anthropicUsage          `json:"usage"`
}

type anthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// ---------- Anthropic → OpenAI ----------

func anthropicToOpenAI(req anthropicMessagesRequest, modelOverride string) openAIChatRequest {
	out := openAIChatRequest{Model: req.Model, MaxTokens: req.MaxTokens}
	if modelOverride != "" {
		out.Model = modelOverride
	}
	if len(req.System) > 0 {
		if sys := anthropicSystemText(req.System); sys != "" {
			out.Messages = append(out.Messages, openAIMessage{Role: "system", Content: json.RawMessage(jstr(sys))})
		}
	}
	for _, m := range req.Messages {
		out.Messages = append(out.Messages, anthropicMessageToOpenAI(m)...)
	}
	for _, tool := range req.Tools {
		out.Tools = append(out.Tools, openAITool{Type: "function", Function: openAIFunction{
			Name: tool.Name, Description: tool.Description, Parameters: tool.InputSchema,
		}})
	}
	out.ToolChoice = anthropicToolChoiceToOpenAI(req.ToolChoice)
	return out
}

func anthropicSystemText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []anthropicContentBlock
	if json.Unmarshal(raw, &blocks) == nil {
		var text []string
		for _, b := range blocks {
			if b.Type == "text" {
				text = append(text, b.Text)
			}
		}
		return strings.Join(text, "\n")
	}
	return ""
}

func anthropicMessageToOpenAI(m anthropicMessage) []openAIMessage {
	var blocks []anthropicContentBlock
	if json.Unmarshal(m.Content, &blocks) == nil && len(blocks) > 0 {
		return anthropicBlocksToOpenAI(m.Role, blocks)
	}
	var plain string
	if json.Unmarshal(m.Content, &plain) == nil {
		return []openAIMessage{{Role: m.Role, Content: json.RawMessage(jstr(plain))}}
	}
	return []openAIMessage{{Role: m.Role, Content: m.Content}}
}

func anthropicBlocksToOpenAI(role string, blocks []anthropicContentBlock) []openAIMessage {
	if role == "assistant" {
		msg := openAIMessage{Role: "assistant"}
		var texts []string
		for _, b := range blocks {
			switch b.Type {
			case "text":
				texts = append(texts, b.Text)
			case "tool_use":
				msg.ToolCalls = append(msg.ToolCalls, openAIToolCall{
					ID: b.ID, Type: "function",
					Function: openAIToolCallFn{Name: b.Name, Arguments: string(b.Input)},
				})
			}
		}
		if len(texts) > 0 {
			msg.Content = json.RawMessage(jstr(strings.Join(texts, "\n")))
		}
		return []openAIMessage{msg}
	}
	var out []openAIMessage
	for _, b := range blocks {
		switch b.Type {
		case "text":
			out = append(out, openAIMessage{Role: role, Content: json.RawMessage(jstr(b.Text))})
		case "tool_result":
			out = append(out, openAIMessage{Role: "tool", ToolCallID: b.ToolUseID, Content: json.RawMessage(jstr(anthropicToolResultText(b)))})
		case "image":
			out = append(out, anthropicImageToOpenAI(b))
		}
	}
	if len(out) == 0 {
		out = append(out, openAIMessage{Role: role, Content: json.RawMessage(jstr(""))})
	}
	return out
}

func anthropicToolResultText(b anthropicContentBlock) string {
	if b.Content == nil {
		return ""
	}
	var s string
	if json.Unmarshal(b.Content, &s) == nil {
		return s
	}
	var sub []anthropicContentBlock
	if json.Unmarshal(b.Content, &sub) == nil {
		var parts []string
		for _, x := range sub {
			if x.Type == "text" {
				parts = append(parts, x.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func anthropicImageToOpenAI(b anthropicContentBlock) openAIMessage {
	var src struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"`
		URL       string `json:"url"`
	}
	_ = json.Unmarshal(b.Content, &src)
	_ = json.Unmarshal(b.Input, &src)
	imageURL := src.URL
	if src.Data != "" {
		imageURL = "data:" + src.MediaType + ";base64," + src.Data
	}
	payload, _ := json.Marshal([]struct {
		Type     string `json:"type"`
		ImageURL struct {
			URL string `json:"url"`
		} `json:"image_url"`
	}{{Type: "image_url", ImageURL: struct {
		URL string `json:"url"`
	}{URL: imageURL}}})
	return openAIMessage{Role: "user", Content: payload}
}

func anthropicToolChoiceToOpenAI(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var tc struct {
		Type string `json:"type"`
		Name string `json:"name,omitempty"`
	}
	if json.Unmarshal(raw, &tc) != nil {
		return nil
	}
	switch tc.Type {
	case "auto":
		return json.RawMessage(`"auto"`)
	case "any", "required":
		return json.RawMessage(`"required"`)
	case "tool":
		if tc.Name == "" {
			return json.RawMessage(`"required"`)
		}
		choice, _ := json.Marshal(map[string]any{"type": "function", "function": map[string]string{"name": tc.Name}})
		return choice
	case "none":
		return json.RawMessage(`"none"`)
	}
	return nil
}

// ---------- OpenAI → Anthropic ----------

func openAIToAnthropic(req openAIChatRequest, modelOverride string) anthropicMessagesRequest {
	out := anthropicMessagesRequest{Model: req.Model, MaxTokens: req.MaxTokens}
	if modelOverride != "" {
		out.Model = modelOverride
	}
	var sysParts []string
	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			if s := openAIContentString(m.Content); s != "" {
				sysParts = append(sysParts, s)
			}
		case "assistant":
			var blocks []anthropicContentBlock
			for _, tc := range m.ToolCalls {
				blocks = append(blocks, anthropicContentBlock{Type: "tool_use", ID: tc.ID, Name: tc.Function.Name, Input: json.RawMessage(tc.Function.Arguments)})
			}
			if s := openAIContentString(m.Content); s != "" {
				blocks = append([]anthropicContentBlock{{Type: "text", Text: s}}, blocks...)
			}
			if len(blocks) == 0 {
				blocks = []anthropicContentBlock{{Type: "text", Text: ""}}
			}
			raw, _ := json.Marshal(blocks)
			out.Messages = append(out.Messages, anthropicMessage{Role: "assistant", Content: raw})
		case "tool":
			raw, _ := json.Marshal([]anthropicContentBlock{{Type: "tool_result", ToolUseID: m.ToolCallID, Content: json.RawMessage(jstr(openAIContentString(m.Content)))}})
			out.Messages = append(out.Messages, anthropicMessage{Role: "user", Content: raw})
		default:
			if s := openAIContentString(m.Content); s != "" || len(m.Content) > 0 {
				out.Messages = append(out.Messages, anthropicMessage{Role: "user", Content: json.RawMessage(jstr(s))})
			}
		}
	}
	if len(sysParts) > 0 {
		out.System = json.RawMessage(jstr(strings.Join(sysParts, "\n")))
	}
	for _, tool := range req.Tools {
		out.Tools = append(out.Tools, anthropicTool{Name: tool.Function.Name, Description: tool.Function.Description, InputSchema: tool.Function.Parameters})
	}
	out.ToolChoice = openAIToolChoiceToAnthropic(req.ToolChoice)
	return out
}

func openAIToolChoiceToAnthropic(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	if s := strings.TrimSpace(string(raw)); strings.HasPrefix(s, `"`) {
		switch strings.Trim(s, `"`) {
		case "auto":
			return json.RawMessage(`{"type":"auto"}`)
		case "none":
			return json.RawMessage(`{"type":"none"}`)
		case "required":
			return json.RawMessage(`{"type":"any"}`)
		}
		return nil
	}
	var tc struct {
		Type     string `json:"type"`
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if json.Unmarshal(raw, &tc) != nil {
		return nil
	}
	if tc.Type == "function" && tc.Function.Name != "" {
		choice, _ := json.Marshal(map[string]any{"type": "tool", "name": tc.Function.Name})
		return choice
	}
	return json.RawMessage(`{"type":"auto"}`)
}

func openAIContentString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var out []string
		for _, p := range parts {
			if p.Type == "text" && p.Text != "" {
				out = append(out, p.Text)
			}
		}
		return strings.Join(out, "\n")
	}
	return ""
}

// ---------- Anthropic stream adapter (OpenAI SSE → Anthropic SSE) ----------

type anthropicStreamAdapter struct{ wantStream bool }

func (a anthropicStreamAdapter) streaming() bool { return a.wantStream }

func (anthropicStreamAdapter) convertBody(body []byte) ([]byte, error) {
	var resp openAIChatResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	return marshalAnthropicMessageResponse(resp)
}

type openAIStreamChunk struct {
	ID      string `json:"id"`
	Choices []struct {
		Index        int               `json:"index"`
		Delta        openAIStreamDelta `json:"delta"`
		FinishReason *string           `json:"finish_reason"`
	} `json:"choices"`
	Usage *openAIUsage `json:"usage"`
}

type openAIStreamDelta struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	ToolCalls []struct {
		Index    int    `json:"index"`
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

func (anthropicStreamAdapter) stream(w http.ResponseWriter, body io.Reader) {
	fw := flushWriter{w}
	emit := func(event, data string) { _, _ = fmt.Fprintf(fw, "event: %s\ndata: %s\n\n", event, data) }
	emit("message_start", `{"type":"message_start","message":{"id":"msg_translated","type":"message","role":"assistant","model":"","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":0,"output_tokens":0}}}`)

	blockIndex := 0
	current := "" // "text" | "tool_use" | ""
	var toolID, toolName string
	outputTokens := 0

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk openAIStreamChunk
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if chunk.Usage != nil && chunk.Usage.CompletionTokens > 0 {
			outputTokens = chunk.Usage.CompletionTokens
		}
		for _, choice := range chunk.Choices {
			delta := choice.Delta
			if len(delta.ToolCalls) > 0 {
				tc := delta.ToolCalls[0]
				if current != "tool_use" {
					if current != "" {
						emit("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, blockIndex))
						blockIndex++
					}
					toolID, toolName = tc.ID, tc.Function.Name
					if toolID == "" {
						toolID = fmt.Sprintf("toolu_%d", blockIndex)
					}
					emit("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","id":%s,"name":%s,"input":{}}}`, blockIndex, jstr(toolID), jstr(toolName)))
					current = "tool_use"
				}
				if tc.Function.Arguments != "" {
					emit("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"input_json_delta","partial_json":%s}}`, blockIndex, jstr(tc.Function.Arguments)))
				}
			} else if delta.Content != "" {
				if current != "text" {
					if current != "" {
						emit("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, blockIndex))
						blockIndex++
					}
					emit("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"text","text":""}}`, blockIndex))
					current = "text"
				}
				emit("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"text_delta","text":%s}}`, blockIndex, jstr(delta.Content)))
			}
			if choice.FinishReason != nil && *choice.FinishReason != "" {
				if current != "" {
					emit("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, blockIndex))
					current = ""
					blockIndex++
				}
				stop := openAIFinishToAnthropicFinish(*choice.FinishReason)
				emit("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%s,"stop_sequence":null},"usage":{"output_tokens":%d}}`, jstr(stop), outputTokens))
			}
		}
	}
	if current != "" {
		emit("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, blockIndex))
	}
	emit("message_stop", `{"type":"message_stop"}`)
}

func openAIFinishToAnthropicFinish(finish string) string {
	switch finish {
	case "stop":
		return "end_turn"
	case "tool_calls", "function_call":
		return "tool_use"
	case "length":
		return "max_tokens"
	default:
		return "end_turn"
	}
}

// ---------- OpenAI stream adapter (Anthropic SSE → OpenAI SSE) ----------

type openAIStreamAdapter struct{ wantStream bool }

func (a openAIStreamAdapter) streaming() bool { return a.wantStream }

func (openAIStreamAdapter) convertBody(body []byte) ([]byte, error) {
	var resp anthropicMessageResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	return marshalOpenAIChatResponse(resp)
}

type anthropicStreamEvent struct {
	Type  string          `json:"type"`
	Index int             `json:"index"`
	Delta json.RawMessage `json:"delta"`
}

type anthropicStreamDelta struct {
	Type        string `json:"type"`
	Text        string `json:"text"`
	PartialJSON string `json:"partial_json"`
	StopReason  string `json:"stop_reason"`
}

func (openAIStreamAdapter) stream(w http.ResponseWriter, body io.Reader) {
	fw := flushWriter{w}
	writeChunk := func(content, finish string, toolCall *openAIToolCall) {
		delta := map[string]any{}
		if content != "" {
			delta["content"] = content
		}
		if toolCall != nil {
			delta["tool_calls"] = []map[string]any{{"index": 0, "id": toolCall.ID, "type": "function", "function": map[string]string{"name": toolCall.Function.Name, "arguments": toolCall.Function.Arguments}}}
		}
		choice := map[string]any{"index": 0, "delta": delta}
		if finish != "" {
			choice["finish_reason"] = finish
		}
		payload, _ := json.Marshal(map[string]any{"id": "chatcmpl-translated", "object": "chat.completion.chunk", "choices": []any{choice}})
		_, _ = fmt.Fprintf(fw, "data: %s\n\n", string(payload))
	}

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var event anthropicStreamEvent
		if json.Unmarshal([]byte(data), &event) != nil {
			continue
		}
		switch event.Type {
		case "content_block_start":
			var block struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			_ = json.Unmarshal(event.Delta, &block) // delta carries the content_block
			_ = block
		case "content_block_delta":
			var d anthropicStreamDelta
			if json.Unmarshal(event.Delta, &d) != nil {
				continue
			}
			switch d.Type {
			case "text_delta":
				writeChunk(d.Text, "", nil)
			case "input_json_delta":
				writeChunk("", "", &openAIToolCall{ID: "call_stream", Type: "function", Function: openAIToolCallFn{Name: "", Arguments: d.PartialJSON}})
			}
		case "message_delta":
			var d struct {
				StopReason string `json:"stop_reason"`
			}
			if json.Unmarshal(event.Delta, &d) == nil && d.StopReason != "" {
				writeChunk("", anthropicStopToOpenAI(d.StopReason), nil)
			}
		case "message_stop":
			_, _ = fmt.Fprintf(fw, "data: [DONE]\n\n")
			return
		}
	}
	_, _ = fmt.Fprintf(fw, "data: [DONE]\n\n")
}

// ---------- non-streaming response conversion ----------

func marshalAnthropicMessageResponse(resp openAIChatResponse) ([]byte, error) {
	out := anthropicMessageResponse{ID: resp.ID, Type: "message", Role: "assistant"}
	var texts []string
	var toolUses []anthropicContentBlock
	for _, c := range resp.Choices {
		for _, tc := range c.Message.ToolCalls {
			toolUses = append(toolUses, anthropicContentBlock{Type: "tool_use", ID: tc.ID, Name: tc.Function.Name, Input: json.RawMessage(tc.Function.Arguments)})
		}
		if s := openAIContentString(c.Message.Content); s != "" {
			texts = append(texts, s)
		}
	}
	if len(texts) > 0 {
		out.Content = append(out.Content, anthropicContentBlock{Type: "text", Text: strings.Join(texts, "\n")})
	}
	out.Content = append(out.Content, toolUses...)
	out.StopReason = openAIFinishToAnthropic(resp.Choices)
	out.Usage = anthropicUsage{InputTokens: resp.Usage.PromptTokens, OutputTokens: resp.Usage.CompletionTokens}
	return json.Marshal(out)
}

func marshalOpenAIChatResponse(resp anthropicMessageResponse) ([]byte, error) {
	out := openAIChatResponse{ID: resp.ID}
	msg := openAIMessage{Role: "assistant"}
	var texts []string
	for _, b := range resp.Content {
		switch b.Type {
		case "text":
			texts = append(texts, b.Text)
		case "tool_use":
			msg.ToolCalls = append(msg.ToolCalls, openAIToolCall{ID: b.ID, Type: "function", Function: openAIToolCallFn{Name: b.Name, Arguments: string(b.Input)}})
		}
	}
	if len(texts) > 0 {
		msg.Content = json.RawMessage(jstr(strings.Join(texts, "\n")))
	}
	out.Choices = []openAIChatChoice{{Message: msg, FinishReason: anthropicStopToOpenAI(resp.StopReason)}}
	out.Usage = openAIUsage{PromptTokens: resp.Usage.InputTokens, CompletionTokens: resp.Usage.OutputTokens, TotalTokens: resp.Usage.InputTokens + resp.Usage.OutputTokens}
	return json.Marshal(out)
}

func openAIFinishToAnthropic(choices []openAIChatChoice) string {
	for _, c := range choices {
		switch c.FinishReason {
		case "stop":
			return "end_turn"
		case "tool_calls", "function_call":
			return "tool_use"
		case "length":
			return "max_tokens"
		}
	}
	return "end_turn"
}

func anthropicStopToOpenAI(stop string) string {
	switch stop {
	case "tool_use":
		return "tool_calls"
	case "max_tokens":
		return "length"
	default:
		return "stop"
	}
}

// jstr returns the JSON string encoding of s.
func jstr(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

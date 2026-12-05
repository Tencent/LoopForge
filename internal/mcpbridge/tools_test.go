package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestToolSessionKeepsResultsAndTerminatesLegacyHandshake(t *testing.T) {
	session := ToolSession{Name: "test", Version: "1"}
	calls := 0
	input := `{"jsonrpc":"2.0","id":"before","method":"tools/list"}
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"ping"}
{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"cursor":"opaque+cursor"}}
{"jsonrpc":"2.0","id":4,"method":"resources/list"}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"write"}}
{"jsonrpc":"2.0","id":{},"method":"tools/list"}
`
	var output bytes.Buffer
	err := Serve(context.Background(), strings.NewReader(input), &output, func(ctx context.Context, request Message) (json.RawMessage, error) {
		return session.Handle(ctx, request, func(_ context.Context, request Message) (json.RawMessage, error) {
			calls++
			if request.Method == "tools/call" {
				return nil, errors.New("upstream failed")
			}
			if !bytes.Contains(request.Params, []byte("opaque+cursor")) {
				t.Errorf("cursor lost: %s", request.Params)
			}
			return json.RawMessage(`{"tools":[{"name":"write","inputSchema":{"type":"object"}}],"nextCursor":"next/opaque","structuredContent":{"id":1125383019005091841}}`), nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || !strings.Contains(output.String(), `"protocolVersion":"2025-11-25"`) || !strings.Contains(output.String(), `1125383019005091841`) || !strings.Contains(output.String(), `upstream failed`) {
		t.Fatalf("calls=%d output=%s", calls, &output)
	}
	var replies []Message
	decoder := json.NewDecoder(&output)
	for {
		var response Message
		if err := decoder.Decode(&response); err != nil {
			if err != io.EOF {
				t.Fatal(err)
			}
			break
		}
		replies = append(replies, response)
	}
	if len(replies) != 7 {
		t.Fatalf("bad reply count: %+v", replies)
	}
	byID := make(map[string]Message, len(replies))
	for _, reply := range replies {
		byID[string(reply.ID)] = reply
	}
	for _, id := range []string{`"before"`, "4", "5", "null"} {
		if byID[id].Error == nil {
			t.Errorf("missing error for ID %s: %+v", id, byID[id])
		}
	}
	for _, id := range []string{"1", "2", "3"} {
		if byID[id].Error != nil || len(byID[id].Result) == 0 {
			t.Errorf("bad successful reply for ID %s: %+v", id, byID[id])
		}
	}
}

func TestServeCancellationNotificationCancelsOnlyMatchingActiveCall(t *testing.T) {
	input, writer := io.Pipe()
	started := make(chan struct{})
	finished := make(chan error, 1)
	var output bytes.Buffer
	go func() {
		finished <- Serve(context.Background(), input, &output, func(ctx context.Context, _ Message) (json.RawMessage, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		})
	}()
	_, _ = io.WriteString(writer, `{"jsonrpc":"2.0","id":"slow","method":"tools/call"}`+"\n")
	<-started
	_, _ = io.WriteString(writer, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"different"}}`+"\n")
	select {
	case err := <-finished:
		t.Fatalf("unrelated cancellation ended server: %v", err)
	default:
	}
	_, _ = io.WriteString(writer, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"slow"}}`+"\n")
	_ = writer.Close()
	select {
	case err := <-finished:
		if err != nil || !strings.Contains(output.String(), "context canceled") {
			t.Fatalf("err=%v out=%s", err, &output)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation did not release call")
	}
}

func TestToolSessionPreservesNegotiatedResourcesAndPrompts(t *testing.T) {
	session := ToolSession{Name: "managed", Version: "1", Initialize: func(context.Context) (json.RawMessage, error) {
		return json.RawMessage(`{"capabilities":{"tools":{"listChanged":true},"resources":{"subscribe":true},"prompts":{},"logging":{}},"instructions":"Use the published catalog"}`), nil
	}}
	raw, err := session.Handle(t.Context(), Message{Method: "initialize"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"resources":{}`)) || !bytes.Contains(raw, []byte(`"prompts":{}`)) || bytes.Contains(raw, []byte("subscribe")) || bytes.Contains(raw, []byte("listChanged")) || bytes.Contains(raw, []byte("logging")) || !bytes.Contains(raw, []byte("Use the published catalog")) {
		t.Fatalf("incorrect capabilities: %s", raw)
	}
	for _, method := range []string{"resources/list", "resources/templates/list", "resources/read", "prompts/list", "prompts/get"} {
		result := json.RawMessage(`{"contents":[{"text":"original"}],"id":1125383019005091841}`)
		got, err := session.Handle(t.Context(), Message{Method: method}, func(_ context.Context, request Message) (json.RawMessage, error) {
			if request.Method != method {
				t.Fatalf("method changed: %s", request.Method)
			}
			return result, nil
		})
		if err != nil || !bytes.Equal(got, result) {
			t.Fatalf("%s: %s, %v", method, got, err)
		}
	}
	if _, err := session.Handle(t.Context(), Message{Method: "resources/subscribe"}, nil); err == nil {
		t.Fatal("advertised unsupported subscriptions")
	}
}

func TestServeContextCancellationReleasesPipeAndHandler(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	input, writer := io.Pipe()
	defer writer.Close()
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, input, io.Discard, func(context.Context, Message) (json.RawMessage, error) { return json.RawMessage(`{}`), nil })
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled input pipe stayed blocked")
	}
}

func TestServeKeepsCancellationReadableWhenQueueIsFull(t *testing.T) {
	input, writer := io.Pipe()
	defer writer.Close()
	var output bytes.Buffer
	done := make(chan error, 1)
	started := make(chan struct{})
	go func() {
		done <- Serve(context.Background(), input, &output, func(ctx context.Context, request Message) (json.RawMessage, error) {
			if string(request.ID) == "1" {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return json.RawMessage(`{}`), nil
		})
	}()
	go func() {
		_, _ = io.WriteString(writer, `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`+"\n")
		<-started
		for id := 2; id <= 66; id++ {
			_, _ = fmt.Fprintf(writer, "{\"jsonrpc\":\"2.0\",\"id\":%d,\"method\":\"tools/call\"}\n", id)
		}
		_, _ = io.WriteString(writer, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`+"\n")
		_ = writer.Close()
	}()
	select {
	case err := <-done:
		if err != nil || !strings.Contains(output.String(), "context canceled") || !strings.Contains(output.String(), "请求队列已满") {
			t.Fatalf("queue blocked cancellation: %v %s", err, &output)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("full queue hid cancellation notification")
	}
}

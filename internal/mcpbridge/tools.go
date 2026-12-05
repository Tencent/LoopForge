// Package mcpbridge provides a stdio compatibility boundary for managed
// runtime helpers and resource connectors. Asset selection and authorization
// remain the responsibility of its caller; HTTP wire protocols belong to
// mcpclient.
package mcpbridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
)

type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type Handler func(context.Context, Message) (json.RawMessage, error)

// Serve exchanges newline-delimited JSON-RPC without decoding result payloads.
// A cancelled process context releases a blocking stdin read when it is a pipe.
func Serve(ctx context.Context, input io.Reader, output io.Writer, handle Handler) error {
	ctx, stopServe := context.WithCancel(ctx)
	defer stopServe()
	if closer, ok := input.(io.Closer); ok {
		stop := context.AfterFunc(ctx, func() { _ = closer.Close() })
		defer stop()
	}
	type frame struct {
		request Message
		err     error
		eof     bool
	}
	frames := make(chan frame)
	go func() {
		scanner := bufio.NewScanner(input)
		scanner.Buffer(make([]byte, 64<<10), 8<<20)
		for scanner.Scan() {
			var request Message
			item := frame{}
			if json.Unmarshal(scanner.Bytes(), &request) != nil || request.JSONRPC != "2.0" || request.Method == "" || !validID(request.ID) {
				item.err = errors.New("无效的 MCP 请求")
			} else {
				item.request = request
			}
			select {
			case frames <- item:
			case <-ctx.Done():
				return
			}
		}
		select {
		case frames <- frame{eof: true, err: scanner.Err()}:
		case <-ctx.Done():
		}
	}()
	encoder := json.NewEncoder(output)
	type completion struct {
		result json.RawMessage
		err    error
	}
	var active Message
	var cancelCall context.CancelFunc
	var done chan completion
	var pending []Message
	var readErr error
	eof := false
	defer func() {
		if cancelCall != nil {
			cancelCall()
			<-done // finish the serialized handler before its owner closes upstream
		}
	}()
	for {
		if done == nil && len(pending) != 0 {
			active, pending = pending[0], pending[1:]
			callCtx, cancel := context.WithCancel(ctx)
			cancelCall = cancel
			done = make(chan completion, 1)
			request, resultChannel := active, done
			go func() { result, err := handle(callCtx, request); resultChannel <- completion{result, err} }()
		}
		if eof && done == nil && len(pending) == 0 {
			return readErr
		}
		incoming := frames
		if eof {
			incoming = nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case item := <-incoming:
			if item.eof {
				eof, readErr = true, item.err
				continue
			}
			if item.err != nil {
				if err := encoder.Encode(Message{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &RPCError{-32600, item.err.Error()}}); err != nil {
					return err
				}
				continue
			}
			request := item.request
			if len(request.ID) == 0 {
				if request.Method == "notifications/cancelled" && done != nil {
					var cancellation struct {
						RequestID json.RawMessage `json:"requestId"`
					}
					if json.Unmarshal(request.Params, &cancellation) == nil && bytes.Equal(bytes.TrimSpace(cancellation.RequestID), bytes.TrimSpace(active.ID)) {
						cancelCall()
					}
				}
				continue
			}
			if len(pending) >= 64 {
				if err := encoder.Encode(Message{JSONRPC: "2.0", ID: request.ID, Error: &RPCError{-32000, "MCP 请求队列已满，请稍后重试"}}); err != nil {
					return err
				}
				continue
			}
			pending = append(pending, request)
		case finished := <-done:
			cancelCall()
			cancelCall = nil
			done = nil
			reply := Message{JSONRPC: "2.0", ID: active.ID}
			if finished.err != nil {
				reply.Error = &RPCError{-32000, finished.err.Error()}
			} else if len(finished.result) == 0 || !json.Valid(finished.result) {
				reply.Error = &RPCError{-32603, "MCP 服务未返回有效结果"}
			} else {
				reply.Result = finished.result
			}
			if err := encoder.Encode(reply); err != nil {
				return err
			}
		}
	}
}

func validID(id json.RawMessage) bool {
	if len(id) == 0 {
		return true
	}
	var value any
	d := json.NewDecoder(bytes.NewReader(id))
	d.UseNumber()
	if d.Decode(&value) != nil {
		return false
	}
	switch value.(type) {
	case string, json.Number:
		return true
	}
	return false
}

// ToolSession terminates the legacy handshake locally. It defaults to tools
// and can expose basic resources and prompts negotiated by a managed helper.
// An old client's ping never becomes a modern upstream ping.
type ToolSession struct {
	Name         string
	Version      string
	Initialize   func(context.Context) (json.RawMessage, error)
	initialized  bool
	capabilities map[string]json.RawMessage
}

func (s *ToolSession) Handle(ctx context.Context, request Message, upstream Handler) (json.RawMessage, error) {
	switch request.Method {
	case "initialize":
		version := "2024-11-05"
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(request.Params) != 0 && json.Unmarshal(request.Params, &params) != nil {
			return nil, errors.New("无效的 MCP 初始化参数")
		}
		switch params.ProtocolVersion {
		case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
			version = params.ProtocolVersion
		}
		capabilities := map[string]json.RawMessage{"tools": json.RawMessage(`{}`)}
		instructions := ""
		if s.Initialize != nil {
			raw, err := s.Initialize(ctx)
			if err != nil {
				return nil, err
			}
			var info struct {
				Capabilities map[string]json.RawMessage `json:"capabilities"`
				Instructions string                     `json:"instructions"`
			}
			if err := json.Unmarshal(raw, &info); err != nil {
				return nil, err
			}
			capabilities = map[string]json.RawMessage{}
			// This request/response bridge cannot deliver upstream subscriptions
			// or list-changed notifications, so never advertise those flags.
			for _, name := range []string{"tools", "resources", "prompts", "completions"} {
				if _, ok := info.Capabilities[name]; ok {
					capabilities[name] = json.RawMessage(`{}`)
				}
			}
			instructions = info.Instructions
		}
		s.capabilities = capabilities
		s.initialized = true
		result := map[string]any{"protocolVersion": version, "capabilities": capabilities, "serverInfo": map[string]string{"name": s.Name, "version": s.Version}}
		if instructions != "" {
			result["instructions"] = instructions
		}
		return json.Marshal(result)
	case "ping", "tools/list", "tools/call", "resources/list", "resources/templates/list", "resources/read", "prompts/list", "prompts/get", "completion/complete":
		if !s.initialized {
			return nil, errors.New("请先初始化 MCP 连接")
		}
		if request.Method == "ping" {
			return json.RawMessage(`{}`), nil
		}
		capability := ""
		switch request.Method {
		case "tools/list", "tools/call":
			capability = "tools"
		case "resources/list", "resources/templates/list", "resources/read":
			capability = "resources"
		case "prompts/list", "prompts/get":
			capability = "prompts"
		case "completion/complete":
			capability = "completions"
		}
		if _, ok := s.capabilities[capability]; !ok {
			return nil, errors.New("MCP 服务未声明此能力")
		}
		return upstream(ctx, request)
	default:
		return nil, errors.New("此资产代理不支持该方法")
	}
}

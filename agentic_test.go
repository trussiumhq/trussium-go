package trussium

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExecuteToolAndWorkflowAndMultimodalChat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tools/executions":
			if r.Header.Get("X-Request-ID") != "req-tool" {
				t.Fatalf("unexpected request id: %s", r.Header.Get("X-Request-ID"))
			}
			_ = json.NewEncoder(w).Encode(ToolExecutionResponse{
				ExecutionID: "exec-1",
				Tool:        "read_file",
				Status:      "completed",
				Result:      map[string]any{"content": "hello"},
			})
		case "/v1/workflows/executions":
			_ = json.NewEncoder(w).Encode(WorkflowResult{
				ExecutionID: "wf-1",
				Status:      "completed",
				Steps:       []WorkflowStepResult{{ID: "s1", Status: "completed"}},
			})
		case "/v1/chat/completions":
			var req ChatCompletionRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode chat request: %v", err)
			}
			if len(req.Tools) != 1 || req.Tools[0].Name != "screenshot" {
				t.Fatalf("unexpected tools: %+v", req.Tools)
			}
			_ = json.NewEncoder(w).Encode(ChatCompletion{
				ID:       "chat-1",
				Provider: "gemini",
				Model:    req.Model,
				Choices: []ChatChoice{{
					Index:        0,
					FinishReason: "tool_call",
					Message: Message{
						Role: "assistant",
						ToolCalls: []ChatToolCall{{
							ID:        "call-1",
							Name:      "screenshot",
							Arguments: map[string]any{"full_page": true},
						}},
					},
				}},
				Usage: TokenUsage{InputTokens: 5, OutputTokens: 3, TotalTokens: 8},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL, server.Client())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	toolRes, err := client.ExecuteTool(context.Background(), ToolExecutionRequest{
		Name:      "read_file",
		Arguments: map[string]any{"path": "README.md"},
	}, "req-tool")
	if err != nil || toolRes.Status != "completed" {
		t.Fatalf("ExecuteTool: res=%+v err=%v", toolRes, err)
	}

	wfRes, err := client.ExecuteWorkflow(context.Background(), WorkflowRequest{
		Name: "audit",
		Steps: []WorkflowStep{{
			ID:        "s1",
			Tool:      "read_file",
			Arguments: map[string]any{"path": "README.md"},
		}},
	}, "req-wf")
	if err != nil || wfRes.Status != "completed" {
		t.Fatalf("ExecuteWorkflow: res=%+v err=%v", wfRes, err)
	}

	chatRes, err := client.Complete(context.Background(), ChatCompletionRequest{
		Model: "gemini-2.5-pro",
		Tools: []ChatToolDefinition{{
			Name:       "screenshot",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
		}},
		Messages: []Message{{
			Role: "user",
			Content: []ChatContentPart{
				{Type: "text", Text: "Inspect screen"},
				{Type: "image", Data: "aGVsbG8=", MediaType: "image/png"},
			},
		}},
	}, "req-chat")
	if err != nil || len(chatRes.Choices) != 1 || len(chatRes.Choices[0].Message.ToolCalls) != 1 {
		t.Fatalf("Complete: res=%+v err=%v", chatRes, err)
	}
}

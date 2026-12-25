package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/packages/go/config"
)

// chatServer is an OpenAI-compatible API that answers each request with
// the next of its answers, and records the requests.
type chatServer struct {
	t       *testing.T
	answers []string

	mu       sync.Mutex
	requests []map[string]any
	headers  []http.Header
}

func newChatServer(t *testing.T, answers ...string) (*chatServer, *httptest.Server) {
	t.Helper()
	cs := &chatServer{t: t, answers: answers}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request isn't JSON: %v", err)
		}
		cs.mu.Lock()
		n := len(cs.requests)
		cs.requests = append(cs.requests, body)
		cs.headers = append(cs.headers, r.Header.Clone())
		cs.mu.Unlock()
		if n >= len(cs.answers) {
			t.Errorf("unexpected request %d", n+1)
			http.Error(w, `{"error":{"message":"no more answers"}}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(cs.answers[n]))
	}))
	t.Cleanup(srv.Close)
	return cs, srv
}

func (cs *chatServer) request(i int) map[string]any {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if i >= len(cs.requests) {
		cs.t.Fatalf("only %d requests", len(cs.requests))
	}
	return cs.requests[i]
}

func textAnswer(text string) string {
	b, _ := json.Marshal(map[string]any{
		"model":   "test-model",
		"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": text}, "finish_reason": "stop"}},
		"usage":   map[string]any{"prompt_tokens": 12, "completion_tokens": 3, "total_tokens": 15},
	})
	return string(b)
}

func newTestOpenAI(t *testing.T, url string, key string) *OpenAI {
	t.Helper()
	m, err := NewOpenAI(OpenAIConfig{Provider: "ollama", BaseURL: url + "/v1", Model: "test-model", APIKey: config.NewSecret(key), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func generate(t *testing.T, m model.LLM, req *model.LLMRequest) (*model.LLMResponse, error) {
	t.Helper()
	var got *model.LLMResponse
	var gotErr error
	n := 0
	for resp, err := range m.GenerateContent(context.Background(), req, false) {
		got, gotErr = resp, err
		n++
	}
	if n != 1 {
		t.Fatalf("got %d responses, want 1", n)
	}
	return got, gotErr
}

func TestNewOllama(t *testing.T) {
	m, err := New(context.Background(), Config{Model: "ollama/qwen3:8b", OllamaURL: "http://localhost:11434/"})
	if err != nil {
		t.Fatal(err)
	}
	o, ok := m.(*OpenAI)
	if !ok {
		t.Fatalf("got %T, want *OpenAI", m)
	}
	if o.Name() != "qwen3:8b" || o.cfg.BaseURL != "http://localhost:11434/v1" {
		t.Errorf("name %q, url %q", o.Name(), o.cfg.BaseURL)
	}
	if _, err := New(context.Background(), Config{Model: "ollama/qwen3:8b"}); err == nil {
		t.Error("no url: got no error")
	}
}

func TestOpenAISendsTheConversation(t *testing.T) {
	cs, srv := newChatServer(t, textAnswer("Hello there."))
	m := newTestOpenAI(t, srv.URL, "")
	req := &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)},
		Config: &genai.GenerateContentConfig{
			SystemInstruction: genai.NewContentFromText("Be brief.", genai.RoleUser),
			Temperature:       genai.Ptr[float32](0.2),
			MaxOutputTokens:   100,
		},
	}
	resp, err := generate(t, m, req)
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Content.Parts[0].Text; got != "Hello there." || resp.Content.Role != genai.RoleModel {
		t.Errorf("answer = %q (%s)", got, resp.Content.Role)
	}
	if !resp.TurnComplete || resp.FinishReason != genai.FinishReasonStop || resp.UsageMetadata.TotalTokenCount != 15 {
		t.Errorf("response = %+v", resp)
	}

	body := cs.request(0)
	if body["model"] != "test-model" || body["stream"] != false || body["max_tokens"] != float64(100) {
		t.Errorf("body = %v", body)
	}
	if temp, _ := body["temperature"].(float64); temp < 0.19 || temp > 0.21 {
		t.Errorf("temperature = %v", body["temperature"])
	}
	msgs := body["messages"].([]any)
	want := []map[string]any{{"role": "system", "content": "Be brief."}, {"role": "user", "content": "hi"}}
	if len(msgs) != len(want) {
		t.Fatalf("messages = %v", msgs)
	}
	for i, w := range want {
		got := msgs[i].(map[string]any)
		if got["role"] != w["role"] || got["content"] != w["content"] {
			t.Errorf("message %d = %v, want %v", i, got, w)
		}
	}
	if h := cs.headers[0].Get("Authorization"); h != "" {
		t.Errorf("sent Authorization %q with no key", h)
	}
}

func TestOpenAISendsTheKeyAsABearerToken(t *testing.T) {
	cs, srv := newChatServer(t, textAnswer("ok"))
	if _, err := generate(t, newTestOpenAI(t, srv.URL, "worker-token"), &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)},
	}); err != nil {
		t.Fatal(err)
	}
	if h := cs.headers[0].Get("Authorization"); h != "Bearer worker-token" {
		t.Errorf("Authorization = %q", h)
	}
}

func TestOpenAIToolCalls(t *testing.T) {
	answer := `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[
		{"id":"call_a","type":"function","function":{"name":"read_website","arguments":"{\"url\":\"https://acme.test\"}"}},
		{"id":"call_b","type":"function","function":{"name":"save_lead","arguments":"not json"}}
	]},"finish_reason":"tool_calls"}]}`
	cs, srv := newChatServer(t, answer)
	m := newTestOpenAI(t, srv.URL, "")
	req := &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("find leads", genai.RoleUser)},
		Config: &genai.GenerateContentConfig{Tools: []*genai.Tool{{FunctionDeclarations: []*genai.FunctionDeclaration{
			{Name: "read_website", Description: "Reads a page.", ParametersJsonSchema: map[string]any{
				"type": "object", "properties": map[string]any{"url": map[string]any{"type": "string"}}, "required": []string{"url"},
			}},
			{Name: "save_lead", Description: "Saves a lead.", Parameters: &genai.Schema{
				Type: genai.TypeObject, Properties: map[string]*genai.Schema{"name": {Type: genai.TypeString, Description: "The company."}},
				Required: []string{"name"},
			}},
			{Name: "finish"},
		}}}},
	}
	resp, err := generate(t, m, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Content.Parts) != 2 {
		t.Fatalf("parts = %+v", resp.Content.Parts)
	}
	read, save := resp.Content.Parts[0].FunctionCall, resp.Content.Parts[1].FunctionCall
	if read == nil || read.ID != "call_a" || read.Name != "read_website" || read.Args["url"] != "https://acme.test" {
		t.Errorf("first call = %+v", read)
	}
	// Arguments that aren't JSON become none, so the tool refuses the call.
	if save == nil || save.Name != "save_lead" || len(save.Args) != 0 {
		t.Errorf("second call = %+v", save)
	}

	tools := cs.request(0)["tools"].([]any)
	if len(tools) != 3 {
		t.Fatalf("tools = %v", tools)
	}
	readFn := tools[0].(map[string]any)["function"].(map[string]any)
	if readFn["name"] != "read_website" || readFn["parameters"].(map[string]any)["required"].([]any)[0] != "url" {
		t.Errorf("read_website = %v", readFn)
	}
	// A genai schema becomes a JSON Schema, with lower-case types.
	saveParams := tools[1].(map[string]any)["function"].(map[string]any)["parameters"].(map[string]any)
	name := saveParams["properties"].(map[string]any)["name"].(map[string]any)
	if saveParams["type"] != "object" || name["type"] != "string" || name["description"] != "The company." {
		t.Errorf("save_lead parameters = %v", saveParams)
	}
	finishParams := tools[2].(map[string]any)["function"].(map[string]any)["parameters"].(map[string]any)
	if finishParams["type"] != "object" {
		t.Errorf("a tool with no arguments has parameters %v", finishParams)
	}
}

func TestOpenAISendsToolResultsAfterTheirCalls(t *testing.T) {
	cs, srv := newChatServer(t, textAnswer("Done."))
	m := newTestOpenAI(t, srv.URL, "")
	call := func(id, name string) *genai.Part {
		return &genai.Part{FunctionCall: &genai.FunctionCall{ID: id, Name: name, Args: map[string]any{"url": "https://acme.test"}}}
	}
	result := func(id, name string) *genai.Part {
		return &genai.Part{FunctionResponse: &genai.FunctionResponse{ID: id, Name: name, Response: map[string]any{"text": name + " result"}}}
	}
	req := &model.LLMRequest{Contents: []*genai.Content{
		genai.NewContentFromText("find leads", genai.RoleUser),
		// The model's own IDs.
		{Role: genai.RoleModel, Parts: []*genai.Part{call("call_x", "read_website")}},
		{Role: genai.RoleUser, Parts: []*genai.Part{result("call_x", "read_website")}},
		// No IDs, as when ADK removed the ones it made up: matched by name.
		{Role: genai.RoleModel, Parts: []*genai.Part{genai.NewPartFromText("Checking two more."), call("", "read_website"), call("", "save_lead")}},
		{Role: genai.RoleUser, Parts: []*genai.Part{result("", "save_lead"), result("", "read_website")}},
	}}
	if _, err := generate(t, m, req); err != nil {
		t.Fatal(err)
	}
	msgs := cs.request(0)["messages"].([]any)
	if len(msgs) != 6 {
		t.Fatalf("messages = %v", msgs)
	}
	get := func(i int) map[string]any { return msgs[i].(map[string]any) }
	callIDs := func(i int) []string {
		var ids []string
		for _, c := range get(i)["tool_calls"].([]any) {
			ids = append(ids, c.(map[string]any)["id"].(string))
		}
		return ids
	}
	if get(1)["role"] != "assistant" || get(1)["content"] != nil || callIDs(1)[0] != "call_x" {
		t.Errorf("first call = %v", get(1))
	}
	if get(2)["role"] != "tool" || get(2)["tool_call_id"] != "call_x" || get(2)["content"] != `{"text":"read_website result"}` {
		t.Errorf("first result = %v", get(2))
	}
	ids := callIDs(3)
	if get(3)["content"] != "Checking two more." || len(ids) != 2 || ids[0] == "" || ids[0] == ids[1] {
		t.Fatalf("second turn = %v", get(3))
	}
	if get(4)["tool_call_id"] != ids[1] || !strings.Contains(get(4)["content"].(string), "save_lead") {
		t.Errorf("save_lead result = %v, want call %s", get(4), ids[1])
	}
	if get(5)["tool_call_id"] != ids[0] || !strings.Contains(get(5)["content"].(string), "read_website") {
		t.Errorf("read_website result = %v, want call %s", get(5), ids[0])
	}
}

func TestOpenAIAsksForTheOutputSchema(t *testing.T) {
	cs, srv := newChatServer(t, textAnswer(`{"fit": true}`))
	req := &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("Does it fit?", genai.RoleUser)},
		Config: &genai.GenerateContentConfig{ResponseMIMEType: "application/json", ResponseSchema: &genai.Schema{
			Type: genai.TypeObject, Properties: map[string]*genai.Schema{"fit": {Type: genai.TypeBoolean, Nullable: genai.Ptr(true)}},
		}},
	}
	if _, err := generate(t, newTestOpenAI(t, srv.URL, ""), req); err != nil {
		t.Fatal(err)
	}
	format := cs.request(0)["response_format"].(map[string]any)
	schema := format["json_schema"].(map[string]any)["schema"].(map[string]any)
	fit := schema["properties"].(map[string]any)["fit"].(map[string]any)
	if format["type"] != "json_schema" || schema["type"] != "object" || fit["type"].([]any)[1] != "null" {
		t.Errorf("response_format = %v", format)
	}
}

func TestOpenAIRefusesBuiltInTools(t *testing.T) {
	cs, srv := newChatServer(t)
	_, err := generate(t, newTestOpenAI(t, srv.URL, ""), &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("search", genai.RoleUser)},
		Config:   &genai.GenerateContentConfig{Tools: []*genai.Tool{{GoogleSearch: &genai.GoogleSearch{}}}},
	})
	if err == nil || !strings.Contains(err.Error(), "only function tools") {
		t.Errorf("err = %v", err)
	}
	if len(cs.requests) != 0 {
		t.Errorf("sent %d requests", len(cs.requests))
	}
}

func TestOpenAIReportsTheAPIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"message":"model \"qwen3:8b\" not found, try pulling it first"}}`))
	}))
	t.Cleanup(srv.Close)
	_, err := generate(t, newTestOpenAI(t, srv.URL, ""), &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)},
	})
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") || !strings.Contains(err.Error(), "try pulling it first") {
		t.Errorf("err = %v", err)
	}
}

func TestOpenAIFailsFastWhenNothingIsListening(t *testing.T) {
	// A port that was free a moment ago: nothing listens on it.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + l.Addr().String()
	_ = l.Close()

	start := time.Now()
	_, err = generate(t, newTestOpenAI(t, url, ""), &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)},
	})
	if err == nil || !strings.Contains(err.Error(), "is it running?") {
		t.Errorf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("took %s", time.Since(start))
	}
}

func TestOpenAIGivesUpOnAnAPIThatNeverAnswers(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	m, err := NewOpenAI(OpenAIConfig{Provider: "ollama", BaseURL: srv.URL + "/v1", Model: "m", Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = generate(t, m, &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}})
	if err == nil {
		t.Fatal("got no error")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("took %s", time.Since(start))
	}
}

func TestLimitCapsTheOpenAIModel(t *testing.T) {
	cs, srv := newChatServer(t, textAnswer("one"))
	m := Limit(newTestOpenAI(t, srv.URL, ""), 0, 1)
	req := &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}}
	if _, err := generate(t, m, req); err != nil {
		t.Fatal(err)
	}
	if _, err := generate(t, m, req); !errors.Is(err, ErrDailyCap) {
		t.Errorf("second call: err = %v, want ErrDailyCap", err)
	}
	if len(cs.requests) != 1 {
		t.Errorf("the API got %d requests, want 1", len(cs.requests))
	}
}

func TestNewHostedOpenAI(t *testing.T) {
	cs, srv := newChatServer(t, textAnswer("ok"))
	key := config.NewSecret("hosted-key")
	m, err := New(context.Background(), Config{
		Model: "openai/qwen/qwen3-14b", OpenAIURL: srv.URL + "/v1/", OpenAIAPIKey: key, OpenAITimeout: DefaultOpenAITimeout,
		// Ollama's address is always there (it has a default) and must not be used.
		OllamaURL: "http://127.0.0.1:1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := generate(t, m, &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)},
	}); err != nil {
		t.Fatal(err)
	}
	if got := cs.request(0)["model"]; got != "qwen/qwen3-14b" {
		t.Errorf("model = %v", got)
	}
	if h := cs.headers[0].Get("Authorization"); h != "Bearer hosted-key" {
		t.Errorf("Authorization = %q", h)
	}
}

func TestNewHostedOpenAINeverShowsTheKey(t *testing.T) {
	key := config.NewSecret("hosted-key")
	for name, cfg := range map[string]Config{
		"no url":   {Model: "openai/gpt-6-luna", OpenAIAPIKey: key},
		"no model": {Model: "openai", OpenAIURL: DefaultOpenAIURL, OpenAIAPIKey: key},
	} {
		_, err := New(context.Background(), cfg)
		if err == nil {
			t.Errorf("%s: got no error", name)
			continue
		}
		if strings.Contains(err.Error(), "hosted-key") {
			t.Errorf("%s: the error shows the key: %v", name, err)
		}
	}
}

func TestOpenAISendsTheThinkingSetting(t *testing.T) {
	for _, tt := range []struct {
		cfg  *genai.ThinkingConfig
		want any
	}{
		{nil, nil},
		{&genai.ThinkingConfig{IncludeThoughts: true}, nil},
		{&genai.ThinkingConfig{ThinkingBudget: genai.Ptr[int32](0)}, "none"},
		{&genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelLow}, "low"},
		{&genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelMedium}, "medium"},
		{&genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelHigh}, "high"},
	} {
		cs, srv := newChatServer(t, textAnswer("ok"))
		if _, err := generate(t, newTestOpenAI(t, srv.URL, ""), &model.LLMRequest{
			Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)},
			Config:   &genai.GenerateContentConfig{ThinkingConfig: tt.cfg},
		}); err != nil {
			t.Fatal(err)
		}
		if got := cs.request(0)["reasoning_effort"]; got != tt.want {
			t.Errorf("%+v: reasoning_effort = %v, want %v", tt.cfg, got, tt.want)
		}
	}
}

// parseFailure is Ollama's answer when gpt-oss writes its reasoning into a
// tool call (#573).
const parseFailure = `{"error":{"message":"error parsing tool call: raw='We need to search again. {\"query\":\"solar panel makers in Columbus OH\"}', err=invalid character 'W' looking for beginning of value","type":"api_error"}}`

// flakyServer answers its first failures requests with status and body,
// and every later one with answer (as an event stream when stream is set).
func flakyServer(t *testing.T, failures, status int, body, answer string, stream bool) (*httptest.Server, *int) {
	t.Helper()
	var mu sync.Mutex
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		mu.Lock()
		requests++
		n := requests
		mu.Unlock()
		if n <= failures {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
			return
		}
		if stream {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: "+answer+"\n\ndata: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return srv, &requests
}

func TestOpenAIAsksAgainWhenItCantReadAToolCall(t *testing.T) {
	req := &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}}

	t.Run("a retry works", func(t *testing.T) {
		srv, requests := flakyServer(t, 2, http.StatusInternalServerError, parseFailure, textAnswer("Searched dentists."), false)
		resp, err := generate(t, newTestOpenAI(t, srv.URL, ""), req)
		if err != nil || textOf(resp.Content) != "Searched dentists." || *requests != 3 {
			t.Errorf("resp = %v, err = %v, requests = %d", resp, err, *requests)
		}
	})
	t.Run("a streamed call too", func(t *testing.T) {
		chunk := `{"choices":[{"delta":{"content":"Searched dentists."},"finish_reason":"stop"}]}`
		srv, requests := flakyServer(t, 1, http.StatusInternalServerError, parseFailure, chunk, true)
		_, final, err := streamAll(t, srv.URL)
		if err != nil || final == nil || textOf(final.Content) != "Searched dentists." || *requests != 2 {
			t.Errorf("final = %v, err = %v, requests = %d", final, err, *requests)
		}
	})
	t.Run("it gives up after 2 retries", func(t *testing.T) {
		srv, requests := flakyServer(t, 10, http.StatusInternalServerError, parseFailure, textAnswer("never"), false)
		_, err := generate(t, newTestOpenAI(t, srv.URL, ""), req)
		if err == nil || !strings.Contains(err.Error(), "HTTP 500: error parsing tool call") || *requests != 3 {
			t.Errorf("err = %v, requests = %d", err, *requests)
		}
	})
	t.Run("other errors aren't retried", func(t *testing.T) {
		srv, requests := flakyServer(t, 10, http.StatusInternalServerError, `{"error":{"message":"out of memory"}}`, textAnswer("never"), false)
		_, err := generate(t, newTestOpenAI(t, srv.URL, ""), req)
		if err == nil || !strings.Contains(err.Error(), "out of memory") || *requests != 1 {
			t.Errorf("err = %v, requests = %d", err, *requests)
		}
	})
}

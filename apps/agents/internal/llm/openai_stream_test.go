package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

// streamServer answers every request with the given chunks, as server-sent
// events, and records the last request's body.
func streamServer(t *testing.T, chunks ...string) (*httptest.Server, *string) {
	t.Helper()
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, c := range chunks {
			_, _ = io.WriteString(w, "data: "+c+"\n\n")
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &body
}

func streamAll(t *testing.T, url string) (partial []*model.LLMResponse, final *model.LLMResponse, err error) {
	t.Helper()
	req := &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}}
	for resp, e := range newTestOpenAI(t, url, "").GenerateContent(context.Background(), req, true) {
		switch {
		case e != nil:
			err = e
		case resp.Partial:
			partial = append(partial, resp)
		case final != nil:
			t.Error("got two final responses")
		default:
			final = resp
		}
	}
	return partial, final, err
}

// The chunks are in the format Ollama 0.30 sends for qwen3:14b.
func TestOpenAIStreamsTextAndThinking(t *testing.T) {
	srv, body := streamServer(t,
		`{"model":"qwen3:14b","choices":[{"index":0,"delta":{"role":"assistant","content":"","reasoning":"Greet"},"finish_reason":null}]}`,
		`{"model":"qwen3:14b","choices":[{"index":0,"delta":{"content":"","reasoning_content":" them."},"finish_reason":null}]}`,
		`{"model":"qwen3:14b","choices":[{"index":0,"delta":{"content":"Hel"},"finish_reason":null}]}`,
		`{"model":"qwen3:14b","choices":[{"index":0,"delta":{"content":"lo"},"finish_reason":null}]}`,
		`{"model":"qwen3:14b","choices":[{"index":0,"delta":{"content":""},"finish_reason":"stop"}]}`,
		`{"model":"qwen3:14b","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}`,
		`[DONE]`)
	partial, final, err := streamAll(t, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range partial {
		part := p.Content.Parts[0]
		s := part.Text
		if part.Thought {
			s = "(" + s + ")"
		}
		got = append(got, s)
	}
	if want := "(Greet)|( them.)|Hel|lo"; strings.Join(got, "|") != want {
		t.Errorf("pieces = %q, want %q", got, want)
	}
	if final == nil || len(final.Content.Parts) != 1 || final.Content.Parts[0].Text != "Hello" || final.Content.Parts[0].Thought {
		t.Fatalf("final = %+v", final)
	}
	if final.FinishReason != genai.FinishReasonStop || final.UsageMetadata.TotalTokenCount != 15 || final.ModelVersion != "qwen3:14b" || !final.TurnComplete {
		t.Errorf("final = %+v", final)
	}
	if !strings.Contains(*body, `"stream":true`) || !strings.Contains(*body, `"include_usage":true`) {
		t.Errorf("request = %s", *body)
	}
}

func TestOpenAIStreamsToolCalls(t *testing.T) {
	tests := map[string][]string{
		"whole calls": {
			`{"choices":[{"delta":{"tool_calls":[{"id":"a","index":0,"type":"function","function":{"name":"one","arguments":"{\"n\":1}"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"id":"b","index":1,"type":"function","function":{"name":"two","arguments":"{\"n\":2}"}}]}}]}`,
		},
		"arguments in pieces": {
			`{"choices":[{"delta":{"tool_calls":[{"id":"a","index":0,"function":{"name":"one","arguments":"{\"n\""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":":1}"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"id":"b","index":1,"function":{"name":"two","arguments":""}},{"index":1,"function":{"arguments":"{\"n\":2}"}}]}}]}`,
		},
		"the same index twice": {
			`{"choices":[{"delta":{"tool_calls":[{"id":"a","index":0,"function":{"name":"one","arguments":"{\"n\":1}"}},{"id":"b","index":0,"function":{"name":"two","arguments":"{\"n\":2}"}}]}}]}`,
		},
	}
	for name, chunks := range tests {
		t.Run(name, func(t *testing.T) {
			srv, _ := streamServer(t, append(chunks, `{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`, `[DONE]`)...)
			partial, final, err := streamAll(t, srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			if len(partial) != 0 || len(final.Content.Parts) != 2 {
				t.Fatalf("partial = %v, final = %+v", partial, final.Content)
			}
			for i, want := range []struct {
				id, name string
				n        float64
			}{{"a", "one", 1}, {"b", "two", 2}} {
				c := final.Content.Parts[i].FunctionCall
				if c == nil || c.ID != want.id || c.Name != want.name || c.Args["n"] != want.n {
					t.Errorf("call %d = %+v, want %+v", i, c, want)
				}
			}
		})
	}
}

func TestOpenAIStreamErrors(t *testing.T) {
	text := `{"choices":[{"delta":{"content":"Hel"}}]}`
	for name, tt := range map[string]struct {
		chunks []string
		want   string
	}{
		"cut off":           {[]string{text}, "cut off"},
		"error halfway":     {[]string{text, `{"error":{"message":"out of memory"}}`}, "out of memory"},
		"not JSON":          {[]string{text, `oops`}, "isn't JSON"},
		"nothing at all":    {nil, "cut off"},
		"only a tool piece": {[]string{`{"choices":[{"delta":{"tool_calls":[{"id":"a","index":0,"function":{"name":"one","arguments":"{\"n\""}}]}}]}`}, "cut off"},
	} {
		srv, _ := streamServer(t, tt.chunks...)
		_, final, err := streamAll(t, srv.URL)
		if err == nil || !strings.Contains(err.Error(), tt.want) || final != nil {
			t.Errorf("%s: final = %v, err = %v, want %q", name, final, err, tt.want)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"message":"no such model"}}`, http.StatusNotFound)
	}))
	defer srv.Close()
	if _, _, err := streamAll(t, srv.URL); err == nil || !strings.Contains(err.Error(), "HTTP 404: no such model") {
		t.Errorf("err = %v", err)
	}
}

func TestOpenAIStreamStopsWhenTheCallerDoes(t *testing.T) {
	srv, _ := streamServer(t, `{"choices":[{"delta":{"content":"a"}}]}`, `{"choices":[{"delta":{"content":"b"}}]}`, `[DONE]`)
	n := 0
	for range newTestOpenAI(t, srv.URL, "").GenerateContent(context.Background(), &model.LLMRequest{}, true) {
		n++
		break
	}
	if n != 1 {
		t.Errorf("got %d responses", n)
	}
}

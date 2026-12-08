package parser

import (
	"strings"
	"testing"
)

// assertImageUsage 逐字段比对用量，并允许期望 nil（无 usage 的接口 / 全失败流）。
func assertImageUsage(t *testing.T, got *Usage, want *Usage) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("usage = %+v, want nil", got)
		}
		return
	}
	if got == nil {
		t.Fatalf("usage = nil, want %+v", *want)
	}
	if *got != *want {
		t.Fatalf("usage = %+v, want %+v", *got, *want)
	}
}

func TestImageGenerationParser_GetParser(t *testing.T) {
	if got := GetParser(FormatImageGeneration); got != ImageGeneration {
		t.Fatalf("GetParser(%q) = %v, want ImageGeneration", FormatImageGeneration, got)
	}
}

func TestImageGenerationParser_ParseModel(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"standard", `{"model":"MiniMax-H3-Image","prompt":"a cat"}`, "MiniMax-H3-Image"},
		{"highspeed", `{"model":"MiniMax-H3-Image-Highspeed","prompt":"a cat"}`, "MiniMax-H3-Image-Highspeed"},
		{"empty body", ``, ""},
		{"missing model", `{"prompt":"a cat"}`, ""},
		{"invalid json", `{not-json`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ImageGeneration.ParseModel([]byte(tc.body)); got != tc.want {
				t.Fatalf("ParseModel(%q) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}

func TestImageGenerationParser_ParseApiKey(t *testing.T) {
	cases := []struct {
		name    string
		headers map[string][]string
		want    string
	}{
		{"bearer", map[string][]string{"Authorization": {"Bearer sk-image"}}, "sk-image"},
		{"lowercase bearer", map[string][]string{"authorization": {"bearer sk-image"}}, "sk-image"},
		{"raw token", map[string][]string{"Authorization": {"sk-image"}}, "sk-image"},
		{"ignore x-api-key", map[string][]string{"x-api-key": {"sk-other"}}, ""},
		{"empty", map[string][]string{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ImageGeneration.ParseApiKey(tc.headers); got != tc.want {
				t.Fatalf("ParseApiKey = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestImageGenerationParser_ReplaceModel(t *testing.T) {
	// 无需改写：原样返回入参 body（字节零变动）
	body := []byte(`{"model":"MiniMax-H3-Image","prompt":"cat","images":[{"image_url":"data:image/png;base64,AAAA"}]}`)
	got, err := ImageGeneration.ReplaceModel(body, "MiniMax-H3-Image")
	if err != nil {
		t.Fatalf("ReplaceModel no-op err = %v", err)
	}
	assertSameBody(t, body, got)

	// 需要改写：只改顶层 model，其余字段语义不变
	rewritten, err := ImageGeneration.ReplaceModel(body, "MiniMax-H3-Image-upstream")
	if err != nil {
		t.Fatalf("ReplaceModel err = %v", err)
	}
	if !strings.Contains(string(rewritten), `"model":"MiniMax-H3-Image-upstream"`) {
		t.Fatalf("model not rewritten: %s", rewritten)
	}
	assertJSONEqualExcept(t, body, rewritten, "model")

	// 非法 JSON：定位不到 model，原样返回
	invalid := []byte(`{not-json`)
	got, err = ImageGeneration.ReplaceModel(invalid, "x")
	if err != nil {
		t.Fatalf("ReplaceModel invalid err = %v", err)
	}
	assertSameBody(t, invalid, got)
}

func TestImageGenerationParser_ParseUsage(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		want      *Usage
		wantError bool
	}{
		{
			name: "h3 generation",
			body: `{"created":1792308678,"data":[{"url":"https://example.com/a.jpg","size":"2720x1536"},{"error":{"code":"1027","message":"blocked"}}],"output_format":"jpeg","usage":{"generated_images":1,"total_tokens":7254,"input_tokens":3174,"output_tokens":4080,"input_tokens_details":{"text_tokens":3174,"image_tokens":0},"output_tokens_details":{"image_tokens":4080}},"request_id":"req-1"}`,
			want: &Usage{Provider: FormatImageGeneration, RequestID: "req-1", InputTokens: 3174, OutputTokens: 4080, TotalTokens: 7254},
		},
		{
			name: "h3 edit",
			body: `{"created":1,"data":[{"url":"https://example.com/b.jpg"}],"usage":{"generated_images":1,"total_tokens":40225,"input_tokens":23905,"output_tokens":16320},"request_id":"req-2"}`,
			want: &Usage{Provider: FormatImageGeneration, RequestID: "req-2", InputTokens: 23905, OutputTokens: 16320, TotalTokens: 40225},
		},
		{
			name: "total missing fallback",
			body: `{"usage":{"input_tokens":11,"output_tokens":22},"request_id":"req-3"}`,
			want: &Usage{Provider: FormatImageGeneration, RequestID: "req-3", InputTokens: 11, OutputTokens: 22, TotalTokens: 33},
		},
		{
			name: "response without usage",
			body: `{"created":1,"data":[{"url":"https://example.com/a.jpg"}],"output_format":"jpeg"}`,
			want: nil,
		},
		{
			name: "error body without usage",
			body: `{"type":"error","error":{"type":"bad_request_error","message":"invalid params"}}`,
			want: nil,
		},
		{name: "empty body", body: ``, want: nil},
		{name: "invalid json", body: `{not-json`, wantError: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ImageGeneration.ParseUsage([]byte(tc.body))
			if tc.wantError {
				if err == nil {
					t.Fatalf("ParseUsage() err = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseUsage() err = %v", err)
			}
			assertImageUsage(t, got, tc.want)
		})
	}
}

func TestImageGenerationParser_ParseStreamUsage(t *testing.T) {
	cases := []struct {
		name string
		body string
		want *Usage
	}{
		{
			name: "generation completed",
			body: "event: image_generation.partial_succeeded\n" +
				`data: {"type":"image_generation.partial_succeeded","image_index":0,"url":"https://example.com/a.jpg"}` + "\n\n" +
				"event: image_generation.completed\n" +
				`data: {"type":"image_generation.completed","usage":{"generated_images":2,"total_tokens":13022,"input_tokens":4862,"output_tokens":8160},"request_id":"req-s1"}` + "\n\n",
			want: &Usage{Provider: FormatImageGeneration, RequestID: "req-s1", InputTokens: 4862, OutputTokens: 8160, TotalTokens: 13022},
		},
		{
			name: "edit completed",
			body: "event: image_edit.partial_succeeded\n" +
				`data: {"type":"image_edit.partial_succeeded","image_index":1,"url":"https://example.com/b.jpg"}` + "\n\n" +
				"event: image_edit.completed\n" +
				`data: {"type":"image_edit.completed","usage":{"total_tokens":80450,"input_tokens":47810,"output_tokens":32640},"request_id":"req-s2"}` + "\n\n",
			want: &Usage{Provider: FormatImageGeneration, RequestID: "req-s2", InputTokens: 47810, OutputTokens: 32640, TotalTokens: 80450},
		},
		{
			name: "keepalive before completed",
			body: ": keepalive\n\n" +
				"event: image_generation.completed\n" +
				`data: {"type":"image_generation.completed","usage":{"input_tokens":1,"output_tokens":2},"request_id":"req-s3"}` + "\n\n",
			want: &Usage{Provider: FormatImageGeneration, RequestID: "req-s3", InputTokens: 1, OutputTokens: 2, TotalTokens: 3},
		},
		{
			name: "all failed error event",
			body: "event: image_generation.partial_failed\n" +
				`data: {"type":"image_generation.partial_failed","image_index":0,"code":"1027","message":"blocked"}` + "\n\n" +
				"event: error\n" +
				`data: {"type":"error","error":{"type":"server_error","message":"no image generated"},"usage":{"total_tokens":0,"input_tokens":0,"output_tokens":0},"request_id":"req-s4"}` + "\n\n",
			want: nil,
		},
		{
			name: "only partial events",
			body: "event: image_generation.partial_succeeded\n" +
				`data: {"type":"image_generation.partial_succeeded","image_index":0,"url":"https://example.com/a.jpg"}` + "\n\n",
			want: nil,
		},
		{
			name: "completed all zero usage",
			body: "event: image_generation.completed\n" +
				`data: {"type":"image_generation.completed","usage":{"total_tokens":0,"input_tokens":0,"output_tokens":0}}` + "\n\n",
			want: nil,
		},
		{
			name: "empty body",
			body: ``,
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ImageGeneration.ParseStreamUsage([]byte(tc.body))
			if err != nil {
				t.Fatalf("ParseStreamUsage() err = %v", err)
			}
			assertImageUsage(t, got, tc.want)
		})
	}
}

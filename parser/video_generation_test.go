package parser

import "testing"

func TestVideoGenerationParser_GetParser(t *testing.T) {
	if got := GetParser(FormatVideoGeneration); got != VideoGeneration {
		t.Fatalf("GetParser(%q) = %v, want VideoGeneration", FormatVideoGeneration, got)
	}
}

func TestVideoGenerationParser_ParseModel(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"standard", `{"model":"kling-4.0","prompt":"a cat"}`, "kling-4.0"},
		{"empty body", ``, ""},
		{"missing model", `{"prompt":"a cat"}`, ""},
		{"invalid json", `{not-json`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := VideoGeneration.ParseModel([]byte(tc.body)); got != tc.want {
				t.Fatalf("ParseModel(%q) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}

func TestVideoGenerationParser_ParseApiKey(t *testing.T) {
	cases := []struct {
		name    string
		headers map[string][]string
		want    string
	}{
		{"bearer", map[string][]string{"Authorization": {"Bearer sk-video"}}, "sk-video"},
		{"lowercase bearer", map[string][]string{"authorization": {"bearer sk-video"}}, "sk-video"},
		{"raw token", map[string][]string{"Authorization": {"sk-video"}}, "sk-video"},
		{"ignore x-api-key", map[string][]string{"x-api-key": {"sk-other"}}, ""},
		{"empty", map[string][]string{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := VideoGeneration.ParseApiKey(tc.headers); got != tc.want {
				t.Fatalf("ParseApiKey = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestVideoGenerationParser_ParseUsageReturnsNil(t *testing.T) {
	if u, err := VideoGeneration.ParseUsage([]byte(`{"id":"task_1"}`)); err != nil || u != nil {
		t.Fatalf("ParseUsage = (%+v, %v), want (nil, nil)", u, err)
	}
	if u, err := VideoGeneration.ParseStreamUsage([]byte("data: {}\n\n")); err != nil || u != nil {
		t.Fatalf("ParseStreamUsage = (%+v, %v), want (nil, nil)", u, err)
	}
}

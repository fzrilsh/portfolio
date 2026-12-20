package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSystemInstructionIncludesAntislopRules(t *testing.T) {
	sys := SystemInstruction("")
	for _, must := range []string{
		"NEVER INVENT FACTS",
		"ZERO EM DASHES",
		"unlock",
		"seamless",
		"In conclusion",
		"Let's dive in",
	} {
		if !strings.Contains(sys, must) {
			t.Fatalf("system instruction missing %q", must)
		}
	}
}

func TestSanitizeNoEmDashPreservesCodeFences(t *testing.T) {
	input := "First sentence — second part.\n\n```go\n// keep — inside code\nconst x = \"a -- b\"\n```\n\nClosing — line -- here."
	got := SanitizeNoEmDash(input)
	if !strings.Contains(got, "First sentence, second part.") {
		t.Fatalf("expected em dash replaced outside code: %q", got)
	}
	if !strings.Contains(got, "// keep — inside code") {
		t.Fatalf("expected code block preserved verbatim: %q", got)
	}
	if !strings.Contains(got, "Closing, line, here.") {
		t.Fatalf("expected trailing line cleaned: %q", got)
	}
}

func TestClientGenerateAndTestConnectionWithMockServer(t *testing.T) {
	var gotHeader string
	var gotPath string
	var gotBody geminiRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("x-goog-api-key")
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]any{
							{"text": "Built a fast Go SSR app — zero JavaScript bloat."},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	client := NewClient(srv.URL)

	out, model, err := client.Generate(context.Background(), "AIzaTestKey1234", "gemini-2.5-flash", CopywriteRequest{
		Context:      "project_summary",
		Action:       "polish",
		Language:     "en",
		Title:        "Portfolio SSR",
		Instructions: "Keep it factual",
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if model != "gemini-2.5-flash" {
		t.Fatalf("unexpected model %q", model)
	}
	if gotHeader != "AIzaTestKey1234" {
		t.Fatalf("expected x-goog-api-key header, got %q", gotHeader)
	}
	if gotPath != "/v1beta/models/gemini-2.5-flash:generateContent" {
		t.Fatalf("unexpected path %q", gotPath)
	}
	if gotBody.SystemInstruction == nil || len(gotBody.SystemInstruction.Parts) == 0 {
		t.Fatal("expected systemInstruction in Gemini payload")
	}
	if strings.Contains(out, "—") {
		t.Fatalf("expected em dash stripped from output, got %q", out)
	}
	if out != "Built a fast Go SSR app, zero JavaScript bloat." {
		t.Fatalf("unexpected cleaned output: %q", out)
	}

	used, err := client.TestConnection(context.Background(), "AIzaTestKey1234", "gemini-2.5-pro")
	if err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}
	if used != "gemini-2.5-pro" || gotPath != "/v1beta/models/gemini-2.5-pro:generateContent" {
		t.Fatalf("unexpected test connection path=%q model=%q", gotPath, used)
	}
}

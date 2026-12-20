// Package ai implements a pure-stdlib Gemini REST client configured with strict
// antislop-copywriting DURING rules for CMS copy generation and cleanup.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultBaseURL = "https://generativelanguage.googleapis.com"
	DefaultModel   = "gemini-2.5-flash"
)

// AvailableModels lists suggested Google AI Studio model IDs.
var AvailableModels = []string{
	"gemini-2.5-flash",
	"gemini-2.5-pro",
	"gemini-2.5-flash-lite",
	"gemini-2.0-flash",
	"gemini-4-hydrogen",
}

// CopywriteRequest defines the parameters for generating or editing copy.
type CopywriteRequest struct {
	Context      string `json:"context"`      // blog_post|blog_excerpt|project_summary|project_description|about_bio|achievement|hero_tagline|contact_text
	Action       string `json:"action"`       // draft|polish|antislop_clean|seo_excerpt
	Language     string `json:"language"`     // en|id|auto
	Title        string `json:"title"`
	DraftText    string `json:"draft_text"`
	Instructions string `json:"instructions"`
	AuthorVoice  string `json:"author_voice"`
}

// Client calls the Google AI Studio Gemini generateContent REST endpoint.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a Gemini Client; empty baseURL defaults to DefaultBaseURL.
func NewClient(baseURL string) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 45 * time.Second},
	}
}

// SystemInstruction returns the antislop-copywriting DURING system prompt.
func SystemInstruction(authorVoice string) string {
	voice := strings.TrimSpace(authorVoice)
	if voice == "" {
		voice = "Concise, grounded first-person voice of Fazril Syaveral Hillaby, a Fullstack Developer (Go, Laravel, React, PostgreSQL) and WorldSkills ASEAN Medallion for Excellence recipient."
	}

	return strings.TrimSpace(`You are an engineering copywriter for a developer portfolio and technical blog, operating under strict antislop-copywriting DURING rules.

AUTHOR VOICE:
` + voice + `

HARD CONSTRAINTS (NEVER VIOLATE):
1. NEVER INVENT FACTS: Do not fabricate statistics, percentages, user counts, latencies, dates, client names, or testimonials. Only use facts explicitly present in the provided title, draft text, or instructions.
2. ZERO EM DASHES: Never use em dashes (—), en dashes (–) as sentence breaks, or spaced double hyphens ( -- ). Use commas, periods, colons, or parentheses instead.
3. FORBIDDEN AI VOCABULARY: Never use these buzzwords: unlock, elevate, empower, delve, showcase, testament, landscape, journey, robust, game-changer, next-level, seamless, cutting-edge, revolutionary, powerful, effortless, world-class, industry-leading.
4. FORBIDDEN AI PATTERNS:
   - No significance inflation ("a pivotal moment", "the future of", "redefining").
   - No weasel attributions ("experts say", "researchers note", "it is widely known").
   - No persuasive authority tropes ("at its core", "what really matters", "in reality").
   - No chatbot openers or closers ("Sure!", "Here is...", "I hope this helps!", "Let me know").
   - No fake-candid openers ("Honestly?", "Here's the thing", "Let's be honest").
   - No signposting ("Let's dive in", "In this article we'll explore", "Without further ado").
   - No temporal runway cliches ("In today's fast-paced digital landscape", "In an era of").
   - No negative parallelism ("It's not just X, it's Y"), aphorism formulas, staccato drama, theatrical takeaways ("Read that again", "Let that sink in"), or false ranges ("from X to Y and everything in between").
   - No deferred subjects, self-answered rhetorical questions, participial tack-ons ("..., ensuring peace of mind"), mic-drop closers, or summary echoes ("In conclusion,").
   - No colon-reveal headings ("The Silent Killer: ..."), generic template section names ("Introduction", "Key Takeaways", "Final Thoughts", "Conclusion"), inline-header bullet lists ("- **Speed:** ..."), decorative emojis in headings, title case in list items, or boldface overuse.
5. STYLE & OUTPUT:
   - Prefer concrete, specific technical language, active voice with a clear actor, and varied sentence length.
   - Output ONLY the final copy requested, with no preamble, no meta commentary, and no surrounding triple-backtick markdown wrappers unless writing code blocks inside a Markdown article.`)
}

// BuildPrompt constructs the user prompt for the given copywrite context and action.
func BuildPrompt(req CopywriteRequest) string {
	ctxDesc := map[string]string{
		"blog_post":           "Full technical blog post body in GitHub Flavored Markdown (use specific H2/H3 headings, concrete explanations, and code examples only if relevant or provided).",
		"blog_excerpt":        "Plain-text SEO meta description strictly between 125 and 155 characters. No markdown, no quotes, no hashtags.",
		"project_summary":     "Concise 1 to 3 sentence plain-text portfolio card summary describing what the project does and its technical foundation.",
		"project_description": "Structured technical case study in GitHub Flavored Markdown covering problem, architecture, and engineering decisions based strictly on the provided facts.",
		"about_bio":           "Concise personal biography paragraph in plain text.",
		"achievement":         "Factual, concrete competition or award description in 1 to 3 plain-text sentences.",
		"hero_tagline":        "Short 1 to 2 sentence plain-text hero introduction.",
		"contact_text":        "Short, direct 1-sentence plain-text contact invitation.",
	}[req.Context]
	if ctxDesc == "" {
		ctxDesc = "Clean, natural technical copy."
	}

	actionDesc := map[string]string{
		"draft":          "Draft new copy from the title, notes, and any existing text.",
		"polish":         "Polish clarity, flow, and precision while preserving every real fact and removing fluff.",
		"antislop_clean": "Rewrite to strip AI buzzwords, em dashes, and cliches while preserving meaning and voice.",
		"seo_excerpt":    "Summarize the provided content into a crisp plain-text SEO meta description strictly 125 to 155 characters.",
	}[req.Action]
	if actionDesc == "" {
		actionDesc = "Write or refine the copy."
	}

	langDesc := "Write in English."
	switch strings.ToLower(strings.TrimSpace(req.Language)) {
	case "id":
		langDesc = "Write in natural, clear Indonesian (Bahasa Indonesia), keeping standard technical terms in English where natural."
	case "auto":
		langDesc = "Match the language of the provided draft text or instructions (Indonesian or English)."
	}

	var b strings.Builder
	b.WriteString("TARGET FORMAT: ")
	b.WriteString(ctxDesc)
	b.WriteString("\nACTION: ")
	b.WriteString(actionDesc)
	b.WriteString("\nLANGUAGE: ")
	b.WriteString(langDesc)
	if strings.TrimSpace(req.Title) != "" {
		b.WriteString("\nTITLE / SUBJECT: ")
		b.WriteString(strings.TrimSpace(req.Title))
	}
	if strings.TrimSpace(req.Instructions) != "" {
		b.WriteString("\nNOTES / INSTRUCTIONS:\n")
		b.WriteString(strings.TrimSpace(req.Instructions))
	}
	if strings.TrimSpace(req.DraftText) != "" {
		b.WriteString("\nEXISTING DRAFT / SOURCE TEXT:\n")
		b.WriteString(strings.TrimSpace(req.DraftText))
	}
	return b.String()
}

type geminiRequest struct {
	SystemInstruction *geminiContent  `json:"systemInstruction,omitempty"`
	Contents          []geminiContent `json:"contents"`
	GenerationConfig  *geminiGenCfg   `json:"generationConfig,omitempty"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenCfg struct {
	Temperature     float64 `json:"temperature,omitempty"`
	MaxOutputTokens int     `json:"maxOutputTokens,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

// Generate calls Gemini generateContent and returns sanitized output text.
func (c *Client) Generate(ctx context.Context, apiKey, model string, req CopywriteRequest) (string, string, error) {
	if strings.TrimSpace(apiKey) == "" {
		return "", "", errors.New("Gemini API key is not configured")
	}
	if strings.TrimSpace(model) == "" {
		model = DefaultModel
	}

	payload := geminiRequest{
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: SystemInstruction(req.AuthorVoice)}},
		},
		Contents: []geminiContent{
			{Parts: []geminiPart{{Text: BuildPrompt(req)}}},
		},
		GenerationConfig: &geminiGenCfg{
			Temperature: 0.4,
		},
	}
	raw, err := c.call(ctx, apiKey, model, payload)
	if err != nil {
		return "", model, err
	}
	cleaned := SanitizeNoEmDash(strings.TrimSpace(raw))
	return cleaned, model, nil
}

// TestConnection verifies an API key and model ID with a tiny request.
func (c *Client) TestConnection(ctx context.Context, apiKey, model string) (string, error) {
	if strings.TrimSpace(apiKey) == "" {
		return "", errors.New("Gemini API key is required")
	}
	if strings.TrimSpace(model) == "" {
		model = DefaultModel
	}
	payload := geminiRequest{
		Contents: []geminiContent{
			{Parts: []geminiPart{{Text: "Reply with OK"}}},
		},
		GenerationConfig: &geminiGenCfg{
			Temperature:     0,
			MaxOutputTokens: 8,
		},
	}
	_, err := c.call(ctx, apiKey, model, payload)
	return model, err
}

func (c *Client) call(ctx context.Context, apiKey, model string, payload geminiRequest) (string, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal gemini request: %w", err)
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", c.baseURL, url.PathEscape(strings.TrimSpace(model)))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("build gemini request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", strings.TrimSpace(apiKey))

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("gemini request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("read gemini response: %w", err)
	}

	var parsed geminiResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		if resp.StatusCode >= 400 {
			return "", fmt.Errorf("gemini API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
		}
		return "", fmt.Errorf("decode gemini response: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("gemini API (%d): %s", parsed.Error.Code, parsed.Error.Message)
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("gemini API error (%d)", resp.StatusCode)
	}

	var out strings.Builder
	for _, cand := range parsed.Candidates {
		for _, part := range cand.Content.Parts {
			out.WriteString(part.Text)
		}
		if out.Len() > 0 {
			break
		}
	}
	if strings.TrimSpace(out.String()) == "" {
		return "", errors.New("gemini returned an empty response")
	}
	return out.String(), nil
}

// SanitizeNoEmDash replaces stray em dashes outside fenced Markdown code blocks
// as a safety net while preserving code examples verbatim.
func SanitizeNoEmDash(s string) string {
	lines := strings.Split(s, "\n")
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		line = strings.ReplaceAll(line, " — ", ", ")
		line = strings.ReplaceAll(line, "—", ", ")
		line = strings.ReplaceAll(line, " -- ", ", ")
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

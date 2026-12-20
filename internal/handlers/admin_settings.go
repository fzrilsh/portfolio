package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/fzrilsh/portfolio/internal/ai"
	"github.com/fzrilsh/portfolio/internal/view"
)

var curatedGeminiModels = []view.ModelOption{
	{ID: "gemini-2.5-flash", Label: "Gemini 2.5 Flash (Recommended)"},
	{ID: "gemini-2.5-pro", Label: "Gemini 2.5 Pro"},
	{ID: "gemini-2.5-flash-lite", Label: "Gemini 2.5 Flash-Lite"},
	{ID: "gemini-2.0-flash", Label: "Gemini 2.0 Flash"},
	{ID: "gemini-4-hydrogen", Label: "Gemini 4 Hydrogen"},
}

func settingsViewFromState(base view.Base, s AppSettings, errs map[string]string) view.AdminSettingsView {
	return view.AdminSettingsView{
		Base:            base,
		Action:          "/admin/settings",
		TestGeminiURL:   "/admin/settings/test-gemini",
		AvailableModels: curatedGeminiModels,
		Form: view.SettingsForm{
			HasGeminiKey:      strings.TrimSpace(s.GeminiAPIKey) != "",
			GeminiKeyMask:     MaskAPIKey(s.GeminiAPIKey),
			GeminiModel:       s.GeminiModel,
			AIDefaultLanguage: s.AIDefaultLanguage,
			AIAuthorVoice:     s.AIAuthorVoice,
		},
		Errors: errs,
	}
}

// AdminSettingsGET serves GET /admin/settings.
func (a *App) AdminSettingsGET(w http.ResponseWriter, r *http.Request) {
	s := a.settings.Get(r.Context())
	v := settingsViewFromState(a.adminBase(r, w, "settings", "Settings"), s, map[string]string{})
	a.render(w, r, http.StatusOK, "admin/settings.html", v)
}

// AdminSettingsPOST handles POST /admin/settings.
func (a *App) AdminSettingsPOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form submission", http.StatusBadRequest)
		return
	}
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}

	cur := a.settings.Get(r.Context())
	newKey := strings.TrimSpace(r.FormValue("gemini_api_key"))
	clearKey := isChecked(r.FormValue("clear_gemini_key"))
	effectiveKey := cur.GeminiAPIKey
	if clearKey {
		effectiveKey = ""
	} else if newKey != "" {
		effectiveKey = newKey
	}

	model := strings.TrimSpace(r.FormValue("gemini_model"))
	if model == "" {
		model = ai.DefaultModel
	}
	lang := strings.TrimSpace(r.FormValue("ai_default_language"))
	if lang != "en" && lang != "id" && lang != "auto" {
		lang = "en"
	}

	next := AppSettings{
		GeminiAPIKey:      effectiveKey,
		GeminiModel:       model,
		AIDefaultLanguage: lang,
		AIAuthorVoice:     strings.TrimSpace(r.FormValue("ai_author_voice")),
	}

	errs := map[string]string{}
	if err := a.settings.Save(r.Context(), next); err != nil {
		errs["_form"] = "Failed to save settings: " + err.Error()
		v := settingsViewFromState(a.adminBase(r, w, "settings", "Settings"), next, errs)
		a.render(w, r, http.StatusInternalServerError, "admin/settings.html", v)
		return
	}

	http.Redirect(w, r, "/admin/settings?flash=settings_updated", http.StatusSeeOther)
}

// AdminTestGemini handles POST /admin/settings/test-gemini.
func (a *App) AdminTestGemini(w http.ResponseWriter, r *http.Request) {
	if !a.auth.ValidateCSRF(r) {
		writeJSONError(w, http.StatusForbidden, "Invalid CSRF token.")
		return
	}

	var body struct {
		APIKey string `json:"api_key"`
		Model  string `json:"model"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)

	saved := a.settings.Get(r.Context())
	apiKey := strings.TrimSpace(body.APIKey)
	if apiKey == "" {
		apiKey = saved.GeminiAPIKey
	}
	model := strings.TrimSpace(body.Model)
	if model == "" {
		model = saved.GeminiModel
	}
	if apiKey == "" {
		writeTestGemini(w, http.StatusBadRequest, false, model, "", "No Gemini API key provided or saved yet.")
		return
	}

	usedModel, err := a.ai.TestConnection(r.Context(), apiKey, model)
	if err != nil {
		writeTestGemini(w, http.StatusBadGateway, false, usedModel, "", err.Error())
		return
	}
	writeTestGemini(w, http.StatusOK, true, usedModel, "Connected to Gemini API", "")
}

// AdminAICopywrite handles POST /admin/ai/copywrite.
func (a *App) AdminAICopywrite(w http.ResponseWriter, r *http.Request) {
	if !a.auth.ValidateCSRF(r) {
		writeJSONError(w, http.StatusForbidden, "Invalid CSRF token.")
		return
	}

	var req ai.CopywriteRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON request.")
		return
	}
	if strings.TrimSpace(req.Title) == "" && strings.TrimSpace(req.DraftText) == "" && strings.TrimSpace(req.Instructions) == "" {
		writeJSONError(w, http.StatusBadRequest, "Provide a title, existing text, or bullet notes first.")
		return
	}

	saved := a.settings.Get(r.Context())
	if strings.TrimSpace(saved.GeminiAPIKey) == "" {
		writeJSONError(w, http.StatusBadRequest, "Gemini API key is not configured. Open Settings to add your API key.")
		return
	}
	if strings.TrimSpace(req.Language) == "" {
		req.Language = saved.AIDefaultLanguage
	}
	if strings.TrimSpace(req.AuthorVoice) == "" {
		req.AuthorVoice = saved.AIAuthorVoice
	}

	text, model, err := a.ai.Generate(r.Context(), saved.GeminiAPIKey, saved.GeminiModel, req)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"text":  text,
		"model": model,
	})
}

func writeTestGemini(w http.ResponseWriter, status int, ok bool, model, msg, errMsg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	resp := map[string]any{
		"ok":    ok,
		"model": model,
	}
	if msg != "" {
		resp["message"] = msg
	}
	if errMsg != "" {
		resp["error"] = errMsg
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func isChecked(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "1" || v == "on" || v == "true"
}

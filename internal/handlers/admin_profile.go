package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/fzrilsh/portfolio/internal/data"
	"github.com/fzrilsh/portfolio/internal/models"
	"github.com/fzrilsh/portfolio/internal/view"
)

func (a *App) customCVStats() (bool, string, os.FileInfo) {
	p := filepath.Join(a.cfg.UploadsDir, customCVFilename)
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return false, "", nil
	}
	kb := float64(info.Size()) / 1024.0
	sizeStr := fmt.Sprintf("%.1f KB", kb)
	if kb >= 1024 {
		sizeStr = fmt.Sprintf("%.2f MB", kb/1024.0)
	}
	return true, sizeStr, info
}

func heroFormFromProfile(p data.Profile) view.HeroForm {
	return view.HeroForm{
		Name:           p.Name,
		Role:           p.Role,
		Availability:   p.Availability,
		Tagline:        p.Tagline,
		Highlights:     strings.Join(p.Highlights, "\n"),
		Email:          p.Email,
		Location:       p.Location,
		WhatsAppURL:    p.WhatsAppURL,
		GitHubURL:      p.SocialURL("github"),
		LinkedInURL:    p.SocialURL("linkedin"),
		ContactHeading: p.ContactHeading,
		ContactText:    p.ContactText,
		Avatar:         p.Avatar,
		Badges:         append([]data.Badge(nil), p.Badges...),
	}
}

func (a *App) buildHeroView(w http.ResponseWriter, r *http.Request, form view.HeroForm, errs map[string]string) view.AdminHeroView {
	hasCV, sizeStr, info := a.customCVStats()
	hv := view.AdminHeroView{
		Base:          a.adminBase(r, w, "hero", "Hero & CV"),
		Action:        "/admin/hero",
		ResetCVAction: "/admin/hero/cv/reset",
		Form:          form,
		HasCustomCV:   hasCV,
		CustomCVSize:  sizeStr,
		Errors:        errs,
	}
	if info != nil {
		hv.CustomCVUpdatedAt = info.ModTime()
	}
	return hv
}

// AdminHeroGET serves GET /admin/hero.
func (a *App) AdminHeroGET(w http.ResponseWriter, r *http.Request) {
	p := a.profiles.Get(r.Context())
	v := a.buildHeroView(w, r, heroFormFromProfile(p), map[string]string{})
	a.render(w, r, http.StatusOK, "admin/hero.html", v)
}

// AdminHeroPOST handles POST /admin/hero.
func (a *App) AdminHeroPOST(w http.ResponseWriter, r *http.Request) {
	if err := parseMultipartOrForm(w, r); err != nil {
		http.Error(w, "Invalid form request", http.StatusBadRequest)
		return
	}
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}

	p := a.profiles.Get(r.Context())
	form := view.HeroForm{
		Name:           strings.TrimSpace(r.FormValue("name")),
		Role:           strings.TrimSpace(r.FormValue("role")),
		Availability:   strings.TrimSpace(r.FormValue("availability")),
		Tagline:        strings.TrimSpace(r.FormValue("tagline")),
		Highlights:     r.FormValue("highlights"),
		Email:          strings.TrimSpace(r.FormValue("email")),
		Location:       strings.TrimSpace(r.FormValue("location")),
		WhatsAppURL:    strings.TrimSpace(r.FormValue("whatsapp_url")),
		GitHubURL:      strings.TrimSpace(r.FormValue("github_url")),
		LinkedInURL:    strings.TrimSpace(r.FormValue("linkedin_url")),
		ContactHeading: strings.TrimSpace(r.FormValue("contact_heading")),
		ContactText:    strings.TrimSpace(r.FormValue("contact_text")),
		Avatar:         strings.TrimSpace(r.FormValue("avatar")),
	}

	labels := r.Form["badge_label"]
	images := r.Form["badge_image"]
	for i := 0; i < len(labels); i++ {
		lbl := strings.TrimSpace(labels[i])
		var img string
		if i < len(images) {
			img = strings.TrimSpace(images[i])
		}
		if lbl == "" && img == "" {
			continue
		}
		form.Badges = append(form.Badges, data.Badge{Label: lbl, Image: img})
	}

	errs := map[string]string{}
	if form.Name == "" {
		errs["name"] = "Full name is required."
	}
	if form.Role == "" {
		errs["role"] = "Role / title is required."
	}
	if form.Tagline == "" {
		errs["tagline"] = "Hero tagline is required."
	}
	if form.Email == "" {
		errs["email"] = "Email address is required."
	}

	if uploadedAvatar, err := a.saveUploadedFormFile(r, "avatar_file"); err != nil {
		errs["avatar"] = err.Error()
	} else if uploadedAvatar != "" {
		form.Avatar = uploadedAvatar
	}
	if form.Avatar == "" {
		form.Avatar = data.Owner.Avatar
	}

	if err := a.saveUploadedCV(r); err != nil {
		errs["cv_file"] = err.Error()
	}

	if len(errs) > 0 {
		v := a.buildHeroView(w, r, form, errs)
		a.render(w, r, http.StatusUnprocessableEntity, "admin/hero.html", v)
		return
	}

	p.Name = form.Name
	p.Role = form.Role
	p.Availability = form.Availability
	p.Tagline = form.Tagline
	p.Highlights = parseLines(form.Highlights)
	p.Email = form.Email
	p.Location = form.Location
	p.WhatsAppURL = form.WhatsAppURL
	p.Avatar = form.Avatar
	if form.ContactHeading != "" {
		p.ContactHeading = form.ContactHeading
	}
	if form.ContactText != "" {
		p.ContactText = form.ContactText
	}
	p.Badges = form.Badges
	p.Socials = buildSocials(form.GitHubURL, form.LinkedInURL, form.Email, p.Socials)

	if err := a.profiles.Save(r.Context(), p); err != nil {
		errs["_form"] = "Failed to save hero settings: " + err.Error()
		v := a.buildHeroView(w, r, form, errs)
		a.render(w, r, http.StatusInternalServerError, "admin/hero.html", v)
		return
	}

	http.Redirect(w, r, "/admin/hero?flash=hero_updated", http.StatusSeeOther)
}

// AdminHeroCVReset handles POST /admin/hero/cv/reset to revert to embedded default CV.
func (a *App) AdminHeroCVReset(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}
	customPath := filepath.Join(a.cfg.UploadsDir, customCVFilename)
	if err := os.Remove(customPath); err != nil && !os.IsNotExist(err) {
		a.renderServerError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/hero?flash=cv_reset", http.StatusSeeOther)
}

func (a *App) saveUploadedCV(r *http.Request) error {
	if r.MultipartForm == nil {
		return nil
	}
	f, _, err := r.FormFile("cv_file")
	if err != nil {
		return nil // no file attached
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
	if err != nil {
		return fmt.Errorf("read CV upload: %w", err)
	}
	if len(raw) == 0 {
		return nil
	}
	if len(raw) > maxUploadBytes {
		return errors.New("CV PDF exceeds 10MB limit")
	}
	if !bytes.HasPrefix(raw, []byte("%PDF-")) {
		return errors.New("uploaded CV must be a valid PDF file")
	}
	if err := os.MkdirAll(a.cfg.UploadsDir, 0o755); err != nil {
		return fmt.Errorf("create uploads dir: %w", err)
	}

	tmp, err := os.CreateTemp(a.cfg.UploadsDir, "cv-*.pdf")
	if err != nil {
		return fmt.Errorf("create temp CV: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write CV: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("chmod CV: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close CV: %w", err)
	}
	dst := filepath.Join(a.cfg.UploadsDir, customCVFilename)
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("save CV: %w", err)
	}
	return nil
}

// ---------- Admin About Me ----------

func aboutViewFromProfile(base view.Base, p data.Profile, errs map[string]string) view.AdminAboutView {
	skills := make([]view.SkillGroupForm, 0, len(p.SkillGroups))
	for _, sg := range p.SkillGroups {
		skills = append(skills, view.SkillGroupForm{
			Category: sg.Category,
			Items:    strings.Join(sg.Items, ", "),
		})
	}
	exp := make([]view.ExperienceForm, 0, len(p.Experience))
	for _, e := range p.Experience {
		exp = append(exp, view.ExperienceForm{
			Company:          e.Company,
			Role:             e.Role,
			Type:             e.Type,
			Period:           e.Period,
			Location:         e.Location,
			Current:          e.Current,
			Responsibilities: strings.Join(e.Responsibilities, "\n"),
		})
	}
	edu := make([]view.EducationForm, 0, len(p.Education))
	for _, e := range p.Education {
		edu = append(edu, view.EducationForm{
			Degree:      e.Degree,
			Institution: e.Institution,
			Period:      e.Period,
			Ongoing:     e.Ongoing,
			StatusLabel: e.StatusLabel,
		})
	}
	return view.AdminAboutView{
		Base:           base,
		Action:         "/admin/about",
		About:          p.About,
		SkillGroups:    skills,
		Experience:     exp,
		Education:      edu,
		Certifications: append([]data.Certification(nil), p.Certifications...),
		Achievements:   append([]data.Achievement(nil), p.Achievements...),
		Errors:         errs,
	}
}

// AdminAboutGET serves GET /admin/about.
func (a *App) AdminAboutGET(w http.ResponseWriter, r *http.Request) {
	p := a.profiles.Get(r.Context())
	v := aboutViewFromProfile(a.adminBase(r, w, "about", "About Me"), p, map[string]string{})
	a.render(w, r, http.StatusOK, "admin/about.html", v)
}

// AdminAboutPOST handles POST /admin/about.
func (a *App) AdminAboutPOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form submission", http.StatusBadRequest)
		return
	}
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}

	p := a.profiles.Get(r.Context())
	aboutBio := strings.TrimSpace(r.FormValue("about"))

	// Skills
	skillCats := r.Form["skill_category"]
	skillItems := r.Form["skill_items"]
	var newSkillForms []view.SkillGroupForm
	var newSkills []data.SkillGroup
	for i := 0; i < len(skillCats); i++ {
		cat := strings.TrimSpace(skillCats[i])
		itemsRaw := strings.TrimSpace(sliceAt(skillItems, i))
		if cat == "" && itemsRaw == "" {
			continue
		}
		newSkillForms = append(newSkillForms, view.SkillGroupForm{Category: cat, Items: itemsRaw})
		newSkills = append(newSkills, data.SkillGroup{
			Category: cat,
			Items:    models.ParseCSVList(itemsRaw),
		})
	}

	// Experience
	expComp := r.Form["exp_company"]
	expRole := r.Form["exp_role"]
	expType := r.Form["exp_type"]
	expPeriod := r.Form["exp_period"]
	expLoc := r.Form["exp_location"]
	expCurr := r.Form["exp_current"]
	expResp := r.Form["exp_responsibilities"]
	var newExpForms []view.ExperienceForm
	var newExp []data.Experience
	for i := 0; i < len(expComp); i++ {
		comp := strings.TrimSpace(expComp[i])
		role := strings.TrimSpace(sliceAt(expRole, i))
		if comp == "" && role == "" {
			continue
		}
		cur := sliceAt(expCurr, i) == "1"
		respRaw := sliceAt(expResp, i)
		ef := view.ExperienceForm{
			Company:          comp,
			Role:             role,
			Type:             strings.TrimSpace(sliceAt(expType, i)),
			Period:           strings.TrimSpace(sliceAt(expPeriod, i)),
			Location:         strings.TrimSpace(sliceAt(expLoc, i)),
			Current:          cur,
			Responsibilities: respRaw,
		}
		newExpForms = append(newExpForms, ef)
		newExp = append(newExp, data.Experience{
			Company:          ef.Company,
			Role:             ef.Role,
			Type:             ef.Type,
			Period:           ef.Period,
			Location:         ef.Location,
			Current:          ef.Current,
			Responsibilities: parseLines(respRaw),
		})
	}

	// Education
	eduDeg := r.Form["edu_degree"]
	eduInst := r.Form["edu_institution"]
	eduPer := r.Form["edu_period"]
	eduOng := r.Form["edu_ongoing"]
	eduStat := r.Form["edu_status"]
	var newEduForms []view.EducationForm
	var newEdu []data.Education
	for i := 0; i < len(eduDeg); i++ {
		deg := strings.TrimSpace(eduDeg[i])
		inst := strings.TrimSpace(sliceAt(eduInst, i))
		if deg == "" && inst == "" {
			continue
		}
		ongoing := sliceAt(eduOng, i) == "1"
		statusLabel := strings.TrimSpace(sliceAt(eduStat, i))
		if statusLabel == "" {
			if ongoing {
				statusLabel = "In Progress"
			} else {
				statusLabel = "Completed"
			}
		}
		ef := view.EducationForm{
			Degree:      deg,
			Institution: inst,
			Period:      strings.TrimSpace(sliceAt(eduPer, i)),
			Ongoing:     ongoing,
			StatusLabel: statusLabel,
		}
		newEduForms = append(newEduForms, ef)
		newEdu = append(newEdu, data.Education{
			Degree:      ef.Degree,
			Institution: ef.Institution,
			Period:      ef.Period,
			Ongoing:     ef.Ongoing,
			StatusLabel: ef.StatusLabel,
		})
	}

	// Certifications
	certLbl := r.Form["cert_label"]
	certTit := r.Form["cert_title"]
	certFld := r.Form["cert_field"]
	var newCerts []data.Certification
	for i := 0; i < len(certTit); i++ {
		tit := strings.TrimSpace(certTit[i])
		lbl := strings.TrimSpace(sliceAt(certLbl, i))
		fld := strings.TrimSpace(sliceAt(certFld, i))
		if tit == "" && lbl == "" && fld == "" {
			continue
		}
		newCerts = append(newCerts, data.Certification{Label: lbl, Title: tit, Field: fld})
	}

	// Achievements (only overwrite if submitted in /admin/about; otherwise preserve existing!)
	_, hasAchField := r.Form["ach_title"]
	achTit := r.Form["ach_title"]
	achOrg := r.Form["ach_org"]
	achOrgr := r.Form["ach_organizer"]
	achLoc := r.Form["ach_location"]
	achDate := r.Form["ach_date"]
	achISO := r.Form["ach_date_iso"]
	achDisc := r.Form["ach_discipline"]
	achDesc := r.Form["ach_description"]
	newAch := append([]data.Achievement(nil), p.Achievements...)
	if hasAchField {
		newAch = parseAchievementsForm(achTit, achOrg, achOrgr, achLoc, achDate, achISO, achDisc, achDesc)
	}

	errs := map[string]string{}
	if aboutBio == "" {
		errs["about"] = "Biography paragraph is required."
	}

	if len(errs) > 0 {
		v := view.AdminAboutView{
			Base:           a.adminBase(r, w, "about", "About Me"),
			Action:         "/admin/about",
			About:          aboutBio,
			SkillGroups:    newSkillForms,
			Experience:     newExpForms,
			Education:      newEduForms,
			Certifications: newCerts,
			Achievements:   newAch,
			Errors:         errs,
		}
		a.render(w, r, http.StatusUnprocessableEntity, "admin/about.html", v)
		return
	}

	p.About = aboutBio
	p.SkillGroups = newSkills
	p.Experience = newExp
	p.Education = newEdu
	p.Certifications = newCerts
	if hasAchField {
		p.Achievements = newAch
	}

	if err := a.profiles.Save(r.Context(), p); err != nil {
		errs["_form"] = "Failed to save About Me content: " + err.Error()
		v := view.AdminAboutView{
			Base:           a.adminBase(r, w, "about", "About Me"),
			Action:         "/admin/about",
			About:          aboutBio,
			SkillGroups:    newSkillForms,
			Experience:     newExpForms,
			Education:      newEduForms,
			Certifications: newCerts,
			Achievements:   newAch,
			Errors:         errs,
		}
		a.render(w, r, http.StatusInternalServerError, "admin/about.html", v)
		return
	}

	http.Redirect(w, r, "/admin/about?flash=about_updated", http.StatusSeeOther)
}

func sliceAt(s []string, idx int) string {
	if idx < 0 || idx >= len(s) {
		return ""
	}
	return s[idx]
}

func parseLines(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func buildSocials(githubURL, linkedinURL, email string, existing []data.Link) []data.Link {
	out := make([]data.Link, 0, 4)
	if githubURL != "" {
		out = append(out, data.Link{Label: "GitHub", URL: githubURL, Icon: "github", External: true})
	}
	if linkedinURL != "" {
		out = append(out, data.Link{Label: "LinkedIn", URL: linkedinURL, Icon: "linkedin", External: true})
	}
	if email != "" {
		out = append(out, data.Link{Label: "Email", URL: "mailto:" + email, Icon: "mail", External: false})
	}
	for _, l := range existing {
		if l.Icon != "github" && l.Icon != "linkedin" && l.Icon != "mail" {
			out = append(out, l)
		}
	}
	return out
}

func parseAchievementsForm(titles, orgs, organizers, locs, dates, isos, disciplines, descs []string) []data.Achievement {
	out := make([]data.Achievement, 0, len(titles))
	for i := 0; i < len(titles); i++ {
		tit := strings.TrimSpace(titles[i])
		org := strings.TrimSpace(sliceAt(orgs, i))
		if tit == "" && org == "" {
			continue
		}
		out = append(out, data.Achievement{
			Title:        tit,
			Organization: org,
			Organizer:    strings.TrimSpace(sliceAt(organizers, i)),
			Location:     strings.TrimSpace(sliceAt(locs, i)),
			Date:         strings.TrimSpace(sliceAt(dates, i)),
			DateISO:      strings.TrimSpace(sliceAt(isos, i)),
			Discipline:   strings.TrimSpace(sliceAt(disciplines, i)),
			Description:  strings.TrimSpace(sliceAt(descs, i)),
		})
	}
	return out
}

// ---------- Dedicated Achievements CMS ----------

// AdminAchievementsGET serves GET /admin/achievements.
func (a *App) AdminAchievementsGET(w http.ResponseWriter, r *http.Request) {
	p := a.profiles.Get(r.Context())
	v := view.AdminAchievementsView{
		Base:         a.adminBase(r, w, "achievements", "Achievements"),
		Action:       "/admin/achievements",
		Achievements: append([]data.Achievement(nil), p.Achievements...),
		Errors:       map[string]string{},
	}
	a.render(w, r, http.StatusOK, "admin/achievements.html", v)
}

// AdminAchievementsPOST handles POST /admin/achievements.
func (a *App) AdminAchievementsPOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form submission", http.StatusBadRequest)
		return
	}
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}

	p := a.profiles.Get(r.Context())
	newAch := parseAchievementsForm(
		r.Form["ach_title"],
		r.Form["ach_org"],
		r.Form["ach_organizer"],
		r.Form["ach_location"],
		r.Form["ach_date"],
		r.Form["ach_date_iso"],
		r.Form["ach_discipline"],
		r.Form["ach_description"],
	)
	p.Achievements = newAch

	errs := map[string]string{}
	if err := a.profiles.Save(r.Context(), p); err != nil {
		errs["_form"] = "Failed to save achievements: " + err.Error()
		v := view.AdminAchievementsView{
			Base:         a.adminBase(r, w, "achievements", "Achievements"),
			Action:       "/admin/achievements",
			Achievements: newAch,
			Errors:       errs,
		}
		a.render(w, r, http.StatusInternalServerError, "admin/achievements.html", v)
		return
	}
	http.Redirect(w, r, "/admin/achievements?flash=achievements_updated", http.StatusSeeOther)
}

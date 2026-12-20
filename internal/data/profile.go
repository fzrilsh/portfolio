// Package data holds static profile content (bio, experience, education,
// achievements) extracted from the legacy React components, used as the
// initial seed for the database-backed site_profile table.
package data

// Link is a labelled hyperlink (social profile, contact channel).
type Link struct {
	Label    string `json:"label"`
	URL      string `json:"url"`
	Icon     string `json:"icon"` // github|linkedin|mail|whatsapp|rss|globe
	External bool   `json:"external"`
}

// Badge is a technology badge shown around the hero portrait.
type Badge struct {
	Label string `json:"label"`
	Image string `json:"image"`
}

// SkillGroup is one category of technical skills.
type SkillGroup struct {
	Category string   `json:"category"`
	Items    []string `json:"items"`
}

// Experience is one work-experience timeline entry.
type Experience struct {
	Company          string   `json:"company"`
	Role             string   `json:"role"`
	Type             string   `json:"type"`
	Period           string   `json:"period"`
	Location         string   `json:"location"`
	Current          bool     `json:"current"`
	Responsibilities []string `json:"responsibilities"`
}

// Education is one education / training entry.
type Education struct {
	Degree      string `json:"degree"`
	Institution string `json:"institution"`
	Period      string `json:"period"`
	Ongoing     bool   `json:"ongoing"`
	StatusLabel string `json:"status_label"` // "In Progress" | "Completed"
}

// Certification is a professional certification.
type Certification struct {
	Label string `json:"label"`
	Title string `json:"title"`
	Field string `json:"field"`
}

// Achievement is one award / competition result.
type Achievement struct {
	Title        string `json:"title"`
	Organization string `json:"organization"`
	Organizer    string `json:"organizer"`
	Location     string `json:"location"`
	Date         string `json:"date"`
	DateISO      string `json:"date_iso"`
	Discipline   string `json:"discipline"`
	Description  string `json:"description"`
}

// Profile is the full editable profile of the site owner.
type Profile struct {
	Name           string          `json:"name"`
	Role           string          `json:"role"`
	Tagline        string          `json:"tagline"`
	About          string          `json:"about"`
	Email          string          `json:"email"`
	Location       string          `json:"location"`
	WhatsAppURL    string          `json:"whatsapp_url"`
	Avatar         string          `json:"avatar"`
	AvatarWidth    int             `json:"avatar_width"`
	AvatarHeight   int             `json:"avatar_height"`
	CVURL          string          `json:"cv_url"`
	Availability   string          `json:"availability"`
	Highlights     []string        `json:"highlights"`
	Badges         []Badge         `json:"badges"`
	Socials        []Link          `json:"socials"`
	SkillGroups    []SkillGroup    `json:"skill_groups"`
	Experience     []Experience    `json:"experience"`
	Education      []Education     `json:"education"`
	Certifications []Certification `json:"certifications"`
	Achievements   []Achievement   `json:"achievements"`
	ContactHeading string          `json:"contact_heading"`
	ContactText    string          `json:"contact_text"`
}

// SameAs returns the public profile URLs for JSON-LD `sameAs`.
func (p Profile) SameAs() []string {
	out := []string{}
	for _, l := range p.Socials {
		if l.External && l.URL != "" {
			out = append(out, l.URL)
		}
	}
	return out
}

// SocialURL returns the URL of the first social link matching icon (e.g. "github", "linkedin").
func (p Profile) SocialURL(icon string) string {
	for _, l := range p.Socials {
		if l.Icon == icon {
			return l.URL
		}
	}
	return ""
}

// Owner is the default/seed profile content of Fazril Syaveral Hillaby.
var Owner = Profile{
	Name:         "Fazril Syaveral Hillaby",
	Role:         "Fullstack Developer",
	Tagline:      "A Fullstack Developer specializing in Laravel and React, building scalable web applications and software tools, recognized with multiple awards at national and international levels.",
	About:        "A Fullstack Developer specializing in Laravel, React.js, and Next.js, while expanding backend skills with Golang. Currently a Computer Science undergraduate at Bina Nusantara University. Experienced in building scalable web applications, software tools, and system architecture within startup environments. An accomplished competitor recognized with multiple awards at both national and international levels.",
	Email:        "fazril.hillaby@binus.ac.id",
	Location:     "Tangerang City, Banten",
	WhatsAppURL:  "https://wa.me/6285183180321",
	Avatar:       "/static/images/me.png",
	AvatarWidth:  353,
	AvatarHeight: 433,
	CVURL:        "/curriculum-vitae.pdf",
	Availability: "Open for opportunities",
	Highlights: []string{
		"Building Scalable Web Applications",
		"National & International Award Winner",
		"Tech Team Leader & Founder",
	},
	Badges: []Badge{
		{Label: "MongoDB", Image: "/static/images/icons/MongoDB.png"},
		{Label: "PostgreSQL", Image: "/static/images/icons/PostgreSQL.png"},
		{Label: "MySQL", Image: "/static/images/icons/MySQL.png"},
		{Label: "Laravel", Image: "/static/images/icons/Laravel.png"},
		{Label: "Docker", Image: "/static/images/icons/Docker.png"},
		{Label: "React", Image: "/static/images/icons/React.png"},
		{Label: "Next.js", Image: "/static/images/icons/Nextjs.webp"},
		{Label: "Golang", Image: "/static/images/icons/Golang.png"},
		{Label: "Prisma", Image: "/static/images/icons/Prisma.png"},
	},
	Socials: []Link{
		{Label: "GitHub", URL: "https://github.com/fzrilsh", Icon: "github", External: true},
		{Label: "LinkedIn", URL: "https://www.linkedin.com/in/fazrilsyaveralhillaby/", Icon: "linkedin", External: true},
		{Label: "Email", URL: "mailto:fazril.hillaby@binus.ac.id", Icon: "mail", External: false},
	},
	SkillGroups: []SkillGroup{
		{Category: "Programming Languages", Items: []string{"C", "Javascript", "PHP", "Python", "Go"}},
		{Category: "Frontend", Items: []string{"React.JS", "Next.JS"}},
		{Category: "Backend", Items: []string{"Laravel", "Expressjs", "Prisma"}},
		{Category: "Database", Items: []string{"MongoDB", "MySQL"}},
		{Category: "Tools & Others", Items: []string{"Arduino", "Raspberry Pi", "Git", "Docker"}},
	},
	Experience: []Experience{
		{
			Company: "UREEKA Club", Role: "Software Development", Type: "Team Leader",
			Period: "March 2026 - Present", Location: "Hybrid", Current: true,
			Responsibilities: []string{
				"Led the software development team in planning and executing technical initiatives for the club",
				"Participated in strategic decision-making to shape product direction and validate value propositions",
				"Designed and managed scalable server architecture, ensuring performance and reliability",
				"Evaluated and selected appropriate technologies to support efficient and sustainable development",
			},
		},
		{
			Company: "FreshVora", Role: "Backend Developer", Type: "Founding Member",
			Period: "Nov 2024 - Present", Location: "Hybrid", Current: true,
			Responsibilities: []string{
				"Initiated early-stage outreach by communicating with potential business partners and school leaders to build collaboration opportunities",
				"Contributed to identifying core problems, formulating solutions, and discovering potential business opportunities",
				"Participated in strategic discussions to define the startup's direction and validate its value proposition",
				"Managed server scalability and selected efficient technologies for application development",
				"Developed robust server-side logic, including RESTful APIs to support frontend integration and system functionality",
			},
		},
		{
			Company: "PT. Karya Edukasi & Teknologi Digital", Role: "Fullstack Web Developer", Type: "Internship",
			Period: "July 2024 - Dec 2024", Location: "Remote", Current: false,
			Responsibilities: []string{
				"Developed the commercial SaaS application Sekolahawan.id using the TALL stack (Tailwind CSS, Alpine.js, Laravel, Livewire) with Laravel Tenancy to enable multi-tenant architecture",
				"Implemented a robust authentication and authorization system with role-based access control for copywriters, super admins, school administrators, and other user roles",
				"Collaborated with a team using tools such as Slack, Azure DevOps, and other project management software",
			},
		},
		{
			Company: "Cursebyte", Role: "Fullstack Developer", Type: "Founding Member",
			Period: "Dec 2022 - Jan 2024", Location: "Remote", Current: false,
			Responsibilities: []string{
				"Managed internal team communication to ensure effective collaboration and project alignment",
				"Led the technological direction of the team, including stack decisions and development workflows",
				"Designed and maintained internal systems, processes, and standard operating procedures",
				"Contributed as an internal developer, building and maintaining internal tools and features",
				"Actively worked on client-acquired projects, taking part in both development and execution",
			},
		},
	},
	Education: []Education{
		{Degree: "Bachelor of Computer Science", Institution: "Bina Nusantara University", Period: "Expected Graduation: 2029", Ongoing: true, StatusLabel: "In Progress"},
		{Degree: "Intensive Training Web Technologies (WorldSkills ASEAN 2025 Preparation)", Institution: "BINUS University", Period: "4 Months", Ongoing: false, StatusLabel: "Completed"},
		{Degree: "Computer and Network Engineering", Institution: "SMKN 1 Kota Tangerang", Period: "Graduated: 2025", Ongoing: false, StatusLabel: "Completed"},
	},
	Certifications: []Certification{
		{Label: "Professional Certification", Title: "Certified KKNI Level II", Field: "Computer Network Engineering"},
	},
	Achievements: []Achievement{
		{
			Title: "Medallion For Excellence", Organization: "WorldSkills ASEAN Manila 2025", Organizer: "WorldSkills, TESDA",
			Location: "Manila, Philippines", Date: "July 7th 2025", DateISO: "2025-07-07", Discipline: "Web Technologies",
			Description: "Developing a product management website within 3 hours using Laravel and Bootstrap, focusing on eligibility, data management, and UI clarity. Building a mobile application using React.js, ensuring responsive functionality and smooth interactions.",
		},
		{
			Title: "Representative for Indonesia, K-STAR Programme", Organization: "Korea's Skills Transfer for Aspiring Region (K-STAR)", Organizer: "Human Resources Development Service of Korea (HRDK)",
			Location: "Incheon, Korea", Date: "July 7th 2025", DateISO: "2025-07-07", Discipline: "Web Technologies",
			Description: "Selected as a delegate of Indonesia for the Korea's Skills Transfer for Aspiring Regions (K-STAR) programme, a 20-day intensive capacity-building program in Web Technologies.",
		},
		{
			Title: "Silver Medal", Organization: "Indonesian Skills Competition", Organizer: "Ministry of Manpower (Kemenaker) RI",
			Location: "Jakarta, Indonesia", Date: "November 10th 2024", DateISO: "2024-11-10", Discipline: "Web Technologies",
			Description: "Developed a car installment platform that manages society data, including validating society eligibility, setting income thresholds to qualify for specific car types, and providing real-time updates on installments applications.",
		},
		{
			Title: "Top 10 Finalist", Organization: "Regional Skills Selection", Organizer: "Ministry of Manpower (Kemenaker) RI",
			Location: "Online Competition", Date: "August 29th 2024", DateISO: "2024-08-29", Discipline: "Web Technologies",
			Description: "Ranked 9th nationally in the regional selection for Web Technologies, serving as the initial stage to determine Indonesia's delegates for WorldSkills ASEAN Philippines 2025.",
		},
		{
			Title: "Gold Medal", Organization: "Student Skills Competition (LKS) National Level 2024", Organizer: "Ministry of Education (Kemendikbud) RI",
			Location: "Lampung, Indonesia", Date: "August 24th 2024", DateISO: "2024-08-24", Discipline: "Web Technologies",
			Description: "Developed an online course platform named WebTech Academy, featuring two interfaces: an admin panel (API-only) to manage lessons, and a user interface for participants to access and complete available lessons.",
		},
		{
			Title: "Gold Medal", Organization: "Student Skills Competition (LKS) Banten Province 2024", Organizer: "Association of School Principals (MKKS), Banten Province",
			Location: "Banten, Indonesia", Date: "August 24th 2024", DateISO: "2024-08-24", Discipline: "Web Technologies",
			Description: "Developed an online browser-based gaming platform that consists of a Developer Portal for game developers to upload their games, an Administrator Portal for managing users and game content, and a Gaming Portal where users can play games directly in the browser.",
		},
		{
			Title: "Gold Medal", Organization: "Student Skills Competition (LKS) Tangerang City 2024", Organizer: "Department of Education Tangerang City",
			Location: "Tangerang, Indonesia", Date: "February 27th 2024", DateISO: "2024-02-27", Discipline: "Web Technologies",
			Description: "Developed a dynamic recipe platform website with full CRUD functionality, allowing users to create, view, edit, and delete recipes. The platform also includes user rating features and a public API for accessing shared recipe data.",
		},
	},
	ContactHeading: "Get In Touch",
	ContactText:    "I'm always open to discussing new projects, creative ideas, or opportunities to be part of your vision.",
}

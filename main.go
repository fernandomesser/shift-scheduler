package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

// Data Models
type TimeInterval struct {
	StartMin int `json:"startMin"`
	EndMin   int `json:"endMin"`
}

type DaySchedule struct {
	Intervals []TimeInterval `json:"intervals"`
	Minutes   int            `json:"minutes"`
}

type WeekSchedule struct {
	ByDay        map[string]DaySchedule `json:"byDay"`
	TotalMinutes int                    `json:"totalMinutes"`
}

type SubmissionStatus string

const (
	StatusDraft    SubmissionStatus = "Draft"
	StatusPending  SubmissionStatus = "Pending"
	StatusApproved SubmissionStatus = "Approved"
	StatusRejected SubmissionStatus = "Rejected"
)

type Submission struct {
	Owner      string           `json:"owner"`
	Status     SubmissionStatus `json:"status"`
	Comment    string           `json:"comment"`
	LastUpdate time.Time        `json:"lastUpdate"`
	Schedule   WeekSchedule     `json:"schedule"`
}

// Global state
var (
	sessions    = make(map[string]string) // sessionID -> username
	submissions = make(map[string]*Submission)
	templates   *template.Template
)

// Initialize data
func init() {
	// Initialize student1's submission
	submissions["student1"] = &Submission{
		Owner:      "student1",
		Status:     StatusDraft,
		Comment:    "",
		LastUpdate: time.Now(),
		Schedule: WeekSchedule{
			ByDay: map[string]DaySchedule{
				"Monday":    {Intervals: []TimeInterval{}, Minutes: 0},
				"Tuesday":   {Intervals: []TimeInterval{}, Minutes: 0},
				"Wednesday": {Intervals: []TimeInterval{}, Minutes: 0},
				"Thursday":  {Intervals: []TimeInterval{}, Minutes: 0},
				"Friday":    {Intervals: []TimeInterval{}, Minutes: 0},
			},
			TotalMinutes: 0,
		},
	}
}

// Validation functions
func validateSchedule(schedule WeekSchedule) error {
	// Check weekly total (20-40 hours = 1200-2400 minutes)
	if schedule.TotalMinutes < 1200 {
		return fmt.Errorf("Weekly total must be at least 20 hours (currently %d minutes = %.1f hours)",
			schedule.TotalMinutes, float64(schedule.TotalMinutes)/60)
	}
	if schedule.TotalMinutes > 2400 {
		return fmt.Errorf("Weekly total cannot exceed 40 hours (currently %d minutes = %.1f hours)",
			schedule.TotalMinutes, float64(schedule.TotalMinutes)/60)
	}

	days := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"}
	for _, day := range days {
		daySchedule, exists := schedule.ByDay[day]
		if !exists {
			continue
		}

		// Check daily max (9 hours = 540 minutes)
		if daySchedule.Minutes > 540 {
			return fmt.Errorf("Daily total for %s cannot exceed 9 hours (currently %d minutes = %.1f hours)",
				day, daySchedule.Minutes, float64(daySchedule.Minutes)/60)
		}

		// Check each interval
		for _, interval := range daySchedule.Intervals {
			// Check bounds (8:00-18:00 = 480-1080 minutes)
			if interval.StartMin < 480 {
				return fmt.Errorf("Shifts cannot start before 08:00 on %s", day)
			}
			if interval.EndMin > 1080 {
				return fmt.Errorf("Shifts cannot end after 18:00 on %s", day)
			}
			if interval.StartMin >= interval.EndMin {
				return fmt.Errorf("Invalid time interval on %s", day)
			}

			// Check minimum block length (3 hours = 180 minutes)
			duration := interval.EndMin - interval.StartMin
			if duration < 180 {
				return fmt.Errorf("Each shift block must be at least 3 hours (block on %s is %d minutes = %.1f hours)",
					day, duration, float64(duration)/60)
			}
		}
	}

	return nil
}

func mergeIntervals(intervals []TimeInterval) []TimeInterval {
	if len(intervals) == 0 {
		return intervals
	}

	// Sort by start time
	sort.Slice(intervals, func(i, j int) bool {
		return intervals[i].StartMin < intervals[j].StartMin
	})

	merged := []TimeInterval{intervals[0]}
	for i := 1; i < len(intervals); i++ {
		last := &merged[len(merged)-1]
		current := intervals[i]

		if current.StartMin <= last.EndMin {
			// Overlapping or contiguous - merge
			if current.EndMin > last.EndMin {
				last.EndMin = current.EndMin
			}
		} else {
			// Non-overlapping - add new interval
			merged = append(merged, current)
		}
	}

	return merged
}

func calculateSchedule(rawIntervals map[string][]TimeInterval) WeekSchedule {
	schedule := WeekSchedule{
		ByDay:        make(map[string]DaySchedule),
		TotalMinutes: 0,
	}

	days := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"}
	for _, day := range days {
		intervals, exists := rawIntervals[day]
		if !exists {
			intervals = []TimeInterval{}
		}

		// Merge overlapping/contiguous intervals
		merged := mergeIntervals(intervals)

		// Calculate total minutes for the day
		dayMinutes := 0
		for _, interval := range merged {
			dayMinutes += interval.EndMin - interval.StartMin
		}

		schedule.ByDay[day] = DaySchedule{
			Intervals: merged,
			Minutes:   dayMinutes,
		}
		schedule.TotalMinutes += dayMinutes
	}

	return schedule
}

// Utility functions
func getCurrentUser(r *http.Request) string {
	cookie, err := r.Cookie("session")
	if err != nil {
		return ""
	}
	return sessions[cookie.Value]
}

func getUserRole(username string) string {
	if username == "admin1" {
		return "admin"
	}
	return "student"
}

func formatMinutesToTime(minutes int) string {
	hours := minutes / 60
	mins := minutes % 60
	return fmt.Sprintf("%02d:%02d", hours, mins)
}

func formatMinutesToDuration(minutes int) string {
	hours := minutes / 60
	mins := minutes % 60
	if mins == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh %dm", hours, mins)
}

// Handlers
func loginHandler(w http.ResponseWriter, r *http.Request) {
	as := r.URL.Query().Get("as")
	fmt.Printf("=== LOGIN HANDLER: as=%s ===\n", as)

	if as != "student1" && as != "admin1" {
		fmt.Printf("Invalid user: %s\n", as)
		http.Error(w, "Invalid user", http.StatusBadRequest)
		return
	}

	sessionID := fmt.Sprintf("session_%d", time.Now().UnixNano())
	sessions[sessionID] = as

	fmt.Printf("Created session: %s -> %s\n", sessionID, as)

	http.SetCookie(w, &http.Cookie{
		Name:  "session",
		Value: sessionID,
		Path:  "/",
	})

	if as == "admin1" {
		fmt.Println("Redirecting to /admin")
		http.Redirect(w, r, "/admin", http.StatusFound)
	} else {
		fmt.Println("Redirecting to /schedule")
		http.Redirect(w, r, "/schedule", http.StatusFound)
	}
}

func schedulePageHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == "" || getUserRole(user) != "student" {
		http.Redirect(w, r, "/login?as=student1", http.StatusFound)
		return
	}

	submission := submissions[user]
	data := map[string]interface{}{
		"User":       user,
		"Role":       getUserRole(user),
		"Submission": submission,
		"Days":       []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"},
		"Hours":      []int{8, 9, 10, 11, 12, 13, 14, 15, 16, 17},
	}

	if err := templates.ExecuteTemplate(w, "schedule.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func weekViewHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	submission := submissions[user]
	data := map[string]interface{}{
		"Submission":     submission,
		"Days":           []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"},
		"Hours":          []int{8, 9, 10, 11, 12, 13, 14, 15, 16, 17},
		"FormatDuration": formatMinutesToDuration,
	}

	// NO header setting here - template handles it
	if err := templates.ExecuteTemplate(w, "week_view.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func saveScheduleHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == "" || getUserRole(user) != "student" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	submission := submissions[user]
	if submission.Status == StatusApproved {
		http.Error(w, "Cannot modify approved schedule", http.StatusBadRequest)
		return
	}

	var rawIntervals map[string][]TimeInterval
	if err := json.NewDecoder(r.Body).Decode(&rawIntervals); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Calculate schedule and update
	schedule := calculateSchedule(rawIntervals)
	submission.Schedule = schedule
	submission.LastUpdate = time.Now()
	submission.Status = StatusDraft

	// Call weekViewHandler without setting headers
	weekViewHandler(w, r)
}

func submitScheduleHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == "" || getUserRole(user) != "student" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	submission := submissions[user]
	if submission.Status == StatusApproved {
		http.Error(w, "Cannot modify approved schedule", http.StatusBadRequest)
		return
	}

	var rawIntervals map[string][]TimeInterval
	if err := json.NewDecoder(r.Body).Decode(&rawIntervals); err != nil {
		log.Printf("JSON decode error: %v", err)
		http.Error(w, "Invalid schedule data", http.StatusBadRequest)
		return
	}

	log.Printf("Received schedule data for submission: %+v", rawIntervals)

	// Calculate and validate schedule
	schedule := calculateSchedule(rawIntervals)
	log.Printf("Calculated schedule total: %d minutes", schedule.TotalMinutes)

	if err := validateSchedule(schedule); err != nil {
		log.Printf("Validation error: %v", err)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<div class="banner error">%s</div>`, err.Error())
		return
	}

	// IMPORTANT: Save the schedule data AND change status
	submission.Schedule = schedule
	submission.Status = StatusPending
	submission.LastUpdate = time.Now()
	submission.Comment = ""

	log.Printf("Schedule submitted successfully for user: %s, total: %d minutes", user, schedule.TotalMinutes)

	// Return success banner
	w.Header().Set("Content-Type", "text/html")
	fmt.Fprintf(w, `<div class="banner success">Schedule submitted for approval!</div>`)
}

// buildAdminTemplate creates a fresh, isolated template set for the admin page.
// It reuses the same FuncMap your app uses globally, but parses ONLY base.html + approval.html.
func buildAdminTemplate() (*template.Template, error) {
	funcs := template.FuncMap{
		"formatMinutesToTime":     formatMinutesToTime,
		"formatMinutesToDuration": formatMinutesToDuration,
		"lower":                   strings.ToLower,
		"div":                     templateDiv,
		"mod":                     templateMod,
		"add":                     templateAdd,
		"mul":                     templateMul,
		"slice":                   templateSlice,
		"toJson":                  templateToJSON,
	}

	// Try typical template folder layout first…
	if t, err := template.New("").Funcs(funcs).
		ParseFiles("templates/base.html", "templates/approval.html"); err == nil {
		return t, nil
	}

	// …fall back to repo root (handy for local runs)
	return template.New("").Funcs(funcs).
		ParseFiles("base.html", "approval.html")
}

// renderAdminPage executes the isolated admin template
func renderAdminPage(w http.ResponseWriter, data any) error {
	t, err := buildAdminTemplate()
	if err != nil {
		http.Error(w, "Failed to load admin templates", http.StatusInternalServerError)
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return t.ExecuteTemplate(w, "approval.html", data)
}

func adminPageHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == "" || getUserRole(user) != "admin" {
		http.Redirect(w, r, "/login?as=admin1", http.StatusFound)
		return
	}

	data := map[string]interface{}{
		"User":           user,
		"Role":           "admin",
		"Submissions":    submissions,
		"FormatDuration": formatMinutesToDuration,
		"StatusDraft":    StatusDraft,
		"StatusPending":  StatusPending,
		"StatusApproved": StatusApproved,
		"StatusRejected": StatusRejected,
		"Days":           []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"},
	}

	if err := renderAdminPage(w, data); err != nil {
		log.Printf("adminPageHandler template error: %v", err)
	}
}

func approveHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == "" || getUserRole(user) != "admin" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	studentUser := r.FormValue("student")
	submission, ok := submissions[studentUser]
	if !ok {
		http.Error(w, "Student not found", http.StatusBadRequest)
		return
	}

	submission.Status = StatusApproved
	submission.LastUpdate = time.Now()
	submission.Comment = ""

	data := map[string]interface{}{
		"User":           user,
		"Role":           getUserRole(user),
		"Submissions":    submissions,
		"FormatDuration": formatMinutesToDuration,
		"StatusDraft":    StatusDraft,
		"StatusPending":  StatusPending,
		"StatusApproved": StatusApproved,
		"StatusRejected": StatusRejected,
		"Days":           []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"},
	}

	if err := renderAdminPage(w, data); err != nil {
		log.Printf("approveHandler template error: %v", err)
	}
}

func rejectHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == "" || getUserRole(user) != "admin" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	studentUser := r.FormValue("student")
	comment := r.FormValue("comment")

	submission, ok := submissions[studentUser]
	if !ok {
		http.Error(w, "Student not found", http.StatusBadRequest)
		return
	}

	submission.Status = StatusRejected
	submission.LastUpdate = time.Now()
	submission.Comment = comment

	data := map[string]interface{}{
		"User":           user,
		"Role":           getUserRole(user),
		"Submissions":    submissions,
		"FormatDuration": formatMinutesToDuration,
		"StatusDraft":    StatusDraft,
		"StatusPending":  StatusPending,
		"StatusApproved": StatusApproved,
		"StatusRejected": StatusRejected,
		"Days":           []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"},
	}

	if err := renderAdminPage(w, data); err != nil {
		log.Printf("rejectHandler template error: %v", err)
	}
	w.Header().Set("HX-Redirect", "/admin")
	w.WriteHeader(http.StatusNoContent)
}

func resetHandler(w http.ResponseWriter, r *http.Request) {
	user := getCurrentUser(r)
	if user == "" || getUserRole(user) != "admin" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	studentUser := r.FormValue("student")
	submission, ok := submissions[studentUser]
	if !ok {
		http.Error(w, "Student not found", http.StatusBadRequest)
		return
	}

	submission.Status = StatusDraft
	submission.LastUpdate = time.Now()
	submission.Comment = ""

	data := map[string]interface{}{
		"User":           user,
		"Role":           getUserRole(user),
		"Submissions":    submissions,
		"FormatDuration": formatMinutesToDuration,
		"StatusDraft":    StatusDraft,
		"StatusPending":  StatusPending,
		"StatusApproved": StatusApproved,
		"StatusRejected": StatusRejected,
		"Days":           []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"},
	}

	if err := renderAdminPage(w, data); err != nil {
		log.Printf("resetHandler template error: %v", err)
	}
	w.Header().Set("HX-Redirect", "/admin")
	w.WriteHeader(http.StatusNoContent)
}

// Template helper functions
func templateDiv(a, b int) int {
	return a / b
}

func templateMod(a, b int) int {
	return a % b
}

func templateAdd(a, b int) int {
	return a + b
}

func templateMul(a, b int) int {
	return a * b
}

func templateSlice(args ...int) []int {
	return args
}

// Template helper function for JSON encoding
func templateToJSON(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func main() {
	// Load templates
	var err error
	templates, err = template.New("").Funcs(template.FuncMap{
		"formatMinutesToTime":     formatMinutesToTime,
		"formatMinutesToDuration": formatMinutesToDuration,
		"lower": func(v interface{}) string {
			return strings.ToLower(fmt.Sprint(v))
		},
		"div":    templateDiv,
		"mod":    templateMod,
		"add":    templateAdd,
		"mul":    templateMul,
		"slice":  templateSlice,
		"toJson": templateToJSON,
	}).ParseGlob("templates/*.html")
	if err != nil {
		log.Fatal("Failed to load templates:", err)
	}

	// Setup routes
	r := mux.NewRouter()

	// Static files
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", http.FileServer(http.Dir("static/"))))

	// Auth
	r.HandleFunc("/login", loginHandler).Methods("GET")

	r.HandleFunc("/admin-direct", func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("=== DIRECT ADMIN ACCESS ===")

		// Force set admin session
		sessionID := fmt.Sprintf("session_%d", time.Now().UnixNano())
		sessions[sessionID] = "admin1"

		http.SetCookie(w, &http.Cookie{
			Name:  "session",
			Value: sessionID,
			Path:  "/",
		})

		// Call admin handler directly
		adminPageHandler(w, r)
	})

	// Student routes
	r.HandleFunc("/schedule", schedulePageHandler).Methods("GET")
	r.HandleFunc("/week-view", weekViewHandler).Methods("GET")
	r.HandleFunc("/save-schedule", saveScheduleHandler).Methods("POST")
	r.HandleFunc("/submit-schedule", submitScheduleHandler).Methods("POST")

	// Admin routes - THESE ARE THE IMPORTANT ONES
	r.HandleFunc("/admin", adminPageHandler).Methods("GET")
	r.HandleFunc("/approve", approveHandler).Methods("POST")
	r.HandleFunc("/reject", rejectHandler).Methods("POST")
	r.HandleFunc("/reset", resetHandler).Methods("POST")

	// Default redirect
	r.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login?as=student1", http.StatusFound)
	})

	log.Println("Server starting on http://localhost:8080")
	log.Println("Login as student: http://localhost:8080/login?as=student1")
	log.Println("Login as admin: http://localhost:8080/login?as=admin1")

	log.Fatal(http.ListenAndServe(":8080", r))
}

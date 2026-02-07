package app

import (
	"database/sql"
	"embed"
	"errors"
	"html/template"
	"log"
	"net/http"
	"time"

	"maptrix/internal/models"
)

//go:embed templates/*.html
var templateFS embed.FS

type Server struct {
	cfg       Config
	db        *sql.DB
	templates *template.Template
	stripePriceID string
}

type ViewData struct {
	Title string
	Now   time.Time
	User  *models.User
	Error string
	Subscription *SubscriptionView
}

func NewServer(cfg Config, db *sql.DB) (*Server, error) {
	tmpl, err := template.New("").ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}

	return &Server{
		cfg:       cfg,
		db:        db,
		templates: tmpl,
		stripePriceID: cfg.StripePriceID,
	}, nil
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/", s.handleLanding)
	mux.HandleFunc("/app", s.handleDashboard)
	mux.HandleFunc("/login", s.handleLogin)
	mux.HandleFunc("/signup", s.handleSignup)
	mux.HandleFunc("/settings", s.handleSettings)
	mux.HandleFunc("/billing", s.handleBilling)
	mux.HandleFunc("/billing/checkout", s.handleCheckout)
	mux.HandleFunc("/billing/success", s.handleBillingSuccess)
	mux.HandleFunc("/billing/cancel", s.handleBillingCancel)
	mux.HandleFunc("/billing/cancel-subscription", s.handleCancelSubscription)
	mux.HandleFunc("/stripe/webhook", s.handleStripeWebhook)
	mux.HandleFunc("/logout", s.handleLogout)
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))

	return mux
}

func (s *Server) render(w http.ResponseWriter, name string, data ViewData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
	}
}

func (s *Server) handleLanding(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	s.render(w, "landing.html", ViewData{Title: "Maptrix", Now: time.Now()})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	user, err := s.requireUser(w, r)
	if err != nil {
		return
	}

	s.render(w, "dashboard.html", ViewData{Title: "Dashboard", Now: time.Now(), User: user})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.render(w, "login.html", ViewData{Title: "Login", Now: time.Now()})
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			s.render(w, "login.html", ViewData{Title: "Login", Now: time.Now(), Error: "Invalid form data"})
			return
		}

		email := r.FormValue("email")
		password := r.FormValue("password")
		if email == "" || password == "" {
			s.render(w, "login.html", ViewData{Title: "Login", Now: time.Now(), Error: "Email and password required"})
			return
		}

		user, err := s.authenticateUser(r.Context(), email, password)
		if err != nil {
			s.render(w, "login.html", ViewData{Title: "Login", Now: time.Now(), Error: "Invalid credentials"})
			return
		}

		if err := s.startSession(w, r, user.ID); err != nil {
			http.Error(w, "session error", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/app", http.StatusSeeOther)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.render(w, "signup.html", ViewData{Title: "Sign Up", Now: time.Now()})
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			s.render(w, "signup.html", ViewData{Title: "Sign Up", Now: time.Now(), Error: "Invalid form data"})
			return
		}

		email := r.FormValue("email")
		password := r.FormValue("password")
		if email == "" || password == "" {
			s.render(w, "signup.html", ViewData{Title: "Sign Up", Now: time.Now(), Error: "Email and password required"})
			return
		}

		user, err := s.createUser(r.Context(), email, password)
		if err != nil {
			if errors.Is(err, errEmailExists) {
				s.render(w, "signup.html", ViewData{Title: "Sign Up", Now: time.Now(), Error: "Email already in use"})
				return
			}
			log.Printf("create user error: %v", err)
			s.render(w, "signup.html", ViewData{Title: "Sign Up", Now: time.Now(), Error: "Unable to create account"})
			return
		}

		if err := s.startSession(w, r, user.ID); err != nil {
			http.Error(w, "session error", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/billing", http.StatusSeeOther)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		user, err := s.requireUser(w, r)
		if err != nil {
			return
		}

		subView := s.buildSubscriptionView(r.Context(), user)
		s.render(w, "settings.html", ViewData{Title: "Settings", Now: time.Now(), User: user, Subscription: subView})
	case http.MethodPost:
		if _, err := s.requireUser(w, r); err != nil {
			return
		}

		http.Redirect(w, r, "/settings", http.StatusSeeOther)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	_ = s.endSession(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

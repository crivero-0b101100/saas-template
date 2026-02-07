package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"maptrix/internal/models"

	"golang.org/x/crypto/bcrypt"
	"github.com/jackc/pgconn"
)

const sessionCookieName = "maptrix_session"

var errNoSession = errors.New("no session")
var errEmailExists = errors.New("email already exists")

const sessionDuration = 7 * 24 * time.Hour

func (s *Server) createUser(ctx context.Context, email, password string) (*models.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	query := `INSERT INTO users (email, password_hash, status) VALUES ($1, $2, 'pending')
		RETURNING id, email, password_hash, status, stripe_customer_id, stripe_subscription_id, created_at, updated_at`
	user, err := scanUserRow(s.db.QueryRowContext(ctx, query, email, string(hash)))
	if err != nil {
		if isUniqueViolation(err) {
			return nil, errEmailExists
		}
		return nil, err
	}

	return user, nil
}

func (s *Server) authenticateUser(ctx context.Context, email, password string) (*models.User, error) {
	query := `SELECT id, email, password_hash, status, stripe_customer_id, stripe_subscription_id, created_at, updated_at FROM users WHERE email = $1`
	user, err := scanUserRow(s.db.QueryRowContext(ctx, query, email))
	if err != nil {
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, err
	}

	return user, nil
}

func (s *Server) userByStripeCustomerID(ctx context.Context, customerID string) (*models.User, error) {
	query := `SELECT id, email, password_hash, status, stripe_customer_id, stripe_subscription_id, created_at, updated_at
		FROM users WHERE stripe_customer_id = $1`
	return scanUserRow(s.db.QueryRowContext(ctx, query, customerID))
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	token, err := randomToken(32)
	if err != nil {
		return err
	}

	tokenHash := hashToken(token)
	expiresAt := time.Now().Add(sessionDuration)
	query := `INSERT INTO sessions_v2 (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`
	if _, err := s.db.ExecContext(r.Context(), query, userID, tokenHash, expiresAt); err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.SecureCookies,
	})

	return nil
}

func (s *Server) endSession(w http.ResponseWriter, r *http.Request) error {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return errNoSession
	}

	_, _ = s.db.ExecContext(r.Context(), `UPDATE sessions_v2 SET revoked_at = NOW() WHERE token_hash = $1`, hashToken(cookie.Value))

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.SecureCookies,
	})

	return nil
}

func (s *Server) currentUser(ctx context.Context, token string) (*models.User, error) {
	if token == "" {
		return nil, errNoSession
	}

	tokenHash := hashToken(token)
	query := `SELECT u.id, u.email, u.password_hash, u.status, u.stripe_customer_id, u.stripe_subscription_id, u.created_at, u.updated_at
		FROM users u
		JOIN sessions_v2 s ON s.user_id = u.id
		WHERE s.token_hash = $1 AND s.expires_at > NOW() AND s.revoked_at IS NULL`
	user, err := scanUserRow(s.db.QueryRowContext(ctx, query, tokenHash))
	if err != nil {
		return nil, err
	}

	_, _ = s.db.ExecContext(ctx, `UPDATE sessions_v2 SET last_seen = NOW(), expires_at = NOW() + $2 WHERE token_hash = $1`, tokenHash, sessionDuration)

	return user, nil
}

func (s *Server) requireUser(w http.ResponseWriter, r *http.Request) (*models.User, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return nil, errNoSession
	}

	user, err := s.currentUser(r.Context(), cookie.Value)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return nil, err
	}

	return user, nil
}

func randomToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func scanUserRow(row *sql.Row) (*models.User, error) {
	var user models.User
	var stripeCustomerID sql.NullString
	var stripeSubscriptionID sql.NullString
	if err := row.Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Status, &stripeCustomerID, &stripeSubscriptionID, &user.CreatedAt, &user.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if stripeCustomerID.Valid {
		user.StripeCustomerID = stripeCustomerID.String
	}
	if stripeSubscriptionID.Valid {
		user.StripeSubscriptionID = stripeSubscriptionID.String
	}
	return &user, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

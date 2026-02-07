package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"maptrix/internal/models"

	"github.com/stripe/stripe-go/v78"
	"github.com/stripe/stripe-go/v78/checkout/session"
	"github.com/stripe/stripe-go/v78/customer"
	"github.com/stripe/stripe-go/v78/price"
	"github.com/stripe/stripe-go/v78/product"
	"github.com/stripe/stripe-go/v78/subscription"
	"github.com/stripe/stripe-go/v78/webhook"
)

var errStripeNotConfigured = errors.New("stripe not configured")

type SubscriptionView struct {
	Status      string
	PriceLabel  string
	PeriodEnd   string
	CancelAtEnd bool
	Manageable  bool
}

func (s *Server) handleBilling(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	user, err := s.requireUser(w, r)
	if err != nil {
		return
	}

	s.render(w, "billing.html", ViewData{Title: "Billing", Now: time.Now(), User: user})
}

func (s *Server) handleCancelSubscription(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	user, err := s.requireUser(w, r)
	if err != nil {
		return
	}

	if s.cfg.StripeSecretKey == "" {
		http.Error(w, "stripe not configured", http.StatusInternalServerError)
		return
	}
	stripe.Key = s.cfg.StripeSecretKey

	if user.StripeSubscriptionID == "" {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	_, err = subscription.Update(user.StripeSubscriptionID, &stripe.SubscriptionParams{
		CancelAtPeriodEnd: stripe.Bool(true),
	})
	if err != nil {
		log.Printf("stripe cancel failed: sub=%s err=%v", user.StripeSubscriptionID, err)
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	_ = s.updateUserStatus(r.Context(), user.ID, "canceling")
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (s *Server) handleCheckout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	user, err := s.requireUser(w, r)
	if err != nil {
		return
	}

	if s.cfg.StripeSecretKey == "" {
		http.Error(w, "stripe not configured", http.StatusInternalServerError)
		return
	}
	stripe.Key = s.cfg.StripeSecretKey

	priceID, err := s.ensurePriceID(r.Context())
	if err != nil {
		http.Error(w, "stripe price error", http.StatusInternalServerError)
		return
	}

	custID, err := s.ensureStripeCustomer(r.Context(), user)
	if err != nil {
		http.Error(w, "stripe customer error", http.StatusInternalServerError)
		return
	}

	params := &stripe.CheckoutSessionParams{
		Mode:       stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		Customer:   stripe.String(custID),
		SuccessURL: stripe.String(s.cfg.AppBaseURL + "/billing/success?session_id={CHECKOUT_SESSION_ID}"),
		CancelURL:  stripe.String(s.cfg.AppBaseURL + "/billing/cancel"),
		LineItems: []*stripe.CheckoutSessionLineItemParams{{
			Price:    stripe.String(priceID),
			Quantity: stripe.Int64(1),
		}},
		AllowPromotionCodes: stripe.Bool(true),
	}

	sess, err := session.New(params)
	if err != nil {
		http.Error(w, "stripe checkout error", http.StatusInternalServerError)
		return
	}

	log.Printf("stripe checkout created: id=%s user_id=%d customer=%s", sess.ID, user.ID, custID)
	http.Redirect(w, r, sess.URL, http.StatusSeeOther)
}

func (s *Server) handleBillingSuccess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if s.cfg.StripeSecretKey == "" {
		http.Error(w, "stripe not configured", http.StatusInternalServerError)
		return
	}
	stripe.Key = s.cfg.StripeSecretKey

	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		http.Redirect(w, r, "/billing", http.StatusSeeOther)
		return
	}

	cs, err := session.Get(sessionID, nil)
	if err != nil {
		log.Printf("stripe checkout get failed: session_id=%s err=%v", sessionID, err)
		http.Redirect(w, r, "/billing", http.StatusSeeOther)
		return
	}

	log.Printf("stripe checkout success: session_id=%s customer=%s subscription=%s", cs.ID, cs.Customer.ID, cs.Subscription.ID)
	if cs.Customer != nil && cs.Subscription != nil {
		_ = s.updateUserByStripeCustomer(r.Context(), cs.Customer.ID, cs.Subscription.ID)
	}

	if cs.Customer != nil {
		if user, err := s.userByStripeCustomerID(r.Context(), cs.Customer.ID); err == nil {
			_ = s.startSession(w, r, user.ID)
		} else {
			log.Printf("stripe customer not linked: customer=%s err=%v", cs.Customer.ID, err)
		}
	}

	http.Redirect(w, r, "/app", http.StatusSeeOther)
}

func (s *Server) handleBillingCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	http.Redirect(w, r, "/billing", http.StatusSeeOther)
}

func (s *Server) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if s.cfg.StripeWebhookSecret == "" {
		http.Error(w, "stripe webhook not configured", http.StatusInternalServerError)
		return
	}

	payload, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sig := r.Header.Get("Stripe-Signature")
	event, err := webhook.ConstructEvent(payload, sig, s.cfg.StripeWebhookSecret)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	switch event.Type {
	case "checkout.session.completed":
		var cs stripe.CheckoutSession
		if err := json.Unmarshal(event.Data.Raw, &cs); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if cs.Subscription != nil && cs.Customer != nil {
			_ = s.updateUserByStripeCustomer(r.Context(), cs.Customer.ID, cs.Subscription.ID)
		}
	case "customer.subscription.updated":
		var sub stripe.Subscription
		if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if sub.Customer != nil {
			status := string(sub.Status)
			if sub.CancelAtPeriodEnd {
				status = "canceling"
			}
			_ = s.updateUserByStripeCustomerStatus(r.Context(), sub.Customer.ID, status)
		}
	case "customer.subscription.deleted":
		var sub stripe.Subscription
		if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if sub.Customer != nil {
			_ = s.clearUserSubscription(r.Context(), sub.Customer.ID)
		}
	}

	w.WriteHeader(http.StatusOK)
}

func (s *Server) ensurePriceID(ctx context.Context) (string, error) {
	if s.stripePriceID != "" {
		return s.stripePriceID, nil
	}

	prod, err := product.New(&stripe.ProductParams{
		Name:        stripe.String("Maptrix Subscription"),
		Description: stripe.String("Monthly access to Maptrix"),
	})
	if err != nil {
		return "", err
	}

	pr, err := price.New(&stripe.PriceParams{
		Currency: stripe.String(string(stripe.CurrencyUSD)),
		Product:  stripe.String(prod.ID),
		Recurring: &stripe.PriceRecurringParams{
			Interval: stripe.String("month"),
		},
		UnitAmount: stripe.Int64(4900),
	})
	if err != nil {
		return "", err
	}

	s.stripePriceID = pr.ID
	return pr.ID, nil
}

func (s *Server) ensureStripeCustomer(ctx context.Context, user *models.User) (string, error) {
	if user.StripeCustomerID != "" {
		return user.StripeCustomerID, nil
	}

	cust, err := customer.New(&stripe.CustomerParams{
		Email: stripe.String(user.Email),
	})
	if err != nil {
		return "", err
	}

	if err := s.updateUserStripeCustomer(ctx, user.ID, cust.ID); err != nil {
		return "", err
	}

	return cust.ID, nil
}

func (s *Server) updateUserStripeCustomer(ctx context.Context, userID int64, customerID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET stripe_customer_id = $1, updated_at = NOW() WHERE id = $2`, customerID, userID)
	return err
}

func (s *Server) updateUserSubscription(ctx context.Context, userID int64, customerID, subscriptionID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET stripe_customer_id = $1, stripe_subscription_id = $2, status = 'active', updated_at = NOW() WHERE id = $3`, customerID, subscriptionID, userID)
	return err
}

func (s *Server) updateUserByStripeCustomer(ctx context.Context, customerID, subscriptionID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET stripe_subscription_id = $1, status = 'active', updated_at = NOW() WHERE stripe_customer_id = $2`, subscriptionID, customerID)
	return err
}

func (s *Server) updateUserByStripeCustomerStatus(ctx context.Context, customerID, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET status = $1, updated_at = NOW() WHERE stripe_customer_id = $2`, status, customerID)
	return err
}

func (s *Server) clearUserSubscription(ctx context.Context, customerID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET stripe_subscription_id = NULL, status = 'canceled', updated_at = NOW() WHERE stripe_customer_id = $1`, customerID)
	return err
}

func (s *Server) updateUserStatus(ctx context.Context, userID int64, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET status = $1, updated_at = NOW() WHERE id = $2`, status, userID)
	return err
}

func (s *Server) buildSubscriptionView(ctx context.Context, user *models.User) *SubscriptionView {
	if user == nil || user.StripeSubscriptionID == "" || s.cfg.StripeSecretKey == "" {
		return &SubscriptionView{
			Status:     "inactive",
			PriceLabel: "$49/month",
			Manageable: false,
		}
	}

	stripe.Key = s.cfg.StripeSecretKey
	sub, err := subscription.Get(user.StripeSubscriptionID, nil)
	if err != nil {
		log.Printf("stripe subscription fetch failed: sub=%s err=%v", user.StripeSubscriptionID, err)
		return &SubscriptionView{
			Status:     user.Status,
			PriceLabel: "$49/month",
			Manageable: false,
		}
	}

	view := &SubscriptionView{
		Status:      string(sub.Status),
		PriceLabel:  "$49/month",
		CancelAtEnd: sub.CancelAtPeriodEnd,
		Manageable:  true,
	}
	if sub.CurrentPeriodEnd > 0 {
		view.PeriodEnd = time.Unix(sub.CurrentPeriodEnd, 0).Format("Jan 02, 2006")
	}
	return view
}

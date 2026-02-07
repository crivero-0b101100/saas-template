package models

import "time"

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	Status       string
	StripeCustomerID    string
	StripeSubscriptionID string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

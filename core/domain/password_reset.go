package domain

import "time"

const (
	// PasswordResetDuration is how long a reset link stays valid.
	PasswordResetDuration = 30 * time.Minute
	// PasswordResetCooldown is the minimum time between two reset emails to the same user.
	PasswordResetCooldown = time.Minute
)

// PasswordReset is the pending password reset of a user. Only the hash of the
// token is stored: the token itself travels in the email link.
type PasswordReset struct {
	TokenHash   string    `bson:"token_hash"`
	RequestedAt time.Time `bson:"requested_at"`
	ExpiresAt   time.Time `bson:"expires_at"`
}

// PasswordResetMail is the data needed to send the reset link.
type PasswordResetMail struct {
	Username  string
	UserEmail string
	Link      string
	Minutes   int
}

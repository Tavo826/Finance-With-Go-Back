package domain

import "time"

// FixedExpense is a recurring monthly expense (rent, internet, a subscription...)
// that the user checks off as paid. It is independent of the origins, transactions
// and debts: checking it off does not move any balance. Paid keeps the current
// state of the checklist; the user resets it (all to unpaid) whenever they want.
type FixedExpense struct {
	ID          string    `json:"_id" bson:"_id,omitempty"`
	UserId      string    `json:"user_id" bson:"user_id"`
	Name        string    `json:"name" bson:"name"`
	Amount      float64   `json:"amount" bson:"amount"`
	DueDay      int       `json:"due_day" bson:"due_day"` // day of the month it is due (1-31), 0 = no day
	Description string    `json:"description" bson:"description"`
	Paid        bool      `json:"paid" bson:"paid"`
	CreatedAt   time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt   time.Time `json:"updated_at,omitempty" bson:"updated_at"`
}

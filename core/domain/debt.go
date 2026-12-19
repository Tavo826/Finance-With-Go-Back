package domain

import "time"

// Debt directions.
const (
	DebtDirectionLent     = "Lent"     // the user lent money: someone owes the user
	DebtDirectionBorrowed = "Borrowed" // the user borrowed money: the user owes someone
)

// Debt statuses.
const (
	DebtStatusActive = "Active"
	DebtStatusPaid   = "Paid"
)

// Subjects of the transactions linked to a debt (Transaction.Type == TransactionTypeDebt).
const (
	DebtSubjectOpening  = "Préstamo" // money moved when the debt was created
	DebtSubjectPayment  = "Abono"    // partial or total payment of the debt
	DebtSubjectIncrease = "Aumento"  // the debt grows after being created (e.g. a credit card purchase)
)

// Debt is money lent or borrowed by the user. Balance is what is still pending:
// it starts at InitialAmount, goes down with every payment transaction and up
// with every increase. InitialAmount does not change with payments or increases.
type Debt struct {
	ID               string    `json:"_id" bson:"_id,omitempty"`
	UserId           string    `json:"user_id" bson:"user_id"`
	PersonOrBusiness string    `json:"person_business" bson:"person_business"`
	Direction        string    `json:"direction" bson:"direction"`
	InitialAmount    float64   `json:"initial_amount" bson:"initial_amount"`
	Balance          float64   `json:"balance" bson:"balance"`
	Status           string    `json:"status" bson:"status"`
	Description      string    `json:"description" bson:"description"`
	CreatedAtString  string    `json:"created" bson:"created"`
	CreatedAt        time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt        time.Time `json:"updated_at,omitempty" bson:"updated_at"`
}

// IsValidDebtSubject reports whether subject is one of the supported debt transaction subjects.
func IsValidDebtSubject(subject string) bool {
	return subject == DebtSubjectOpening || subject == DebtSubjectPayment || subject == DebtSubjectIncrease
}

// IsValidDebtDirection reports whether direction is one of the supported values.
func IsValidDebtDirection(direction string) bool {
	return direction == DebtDirectionLent || direction == DebtDirectionBorrowed
}

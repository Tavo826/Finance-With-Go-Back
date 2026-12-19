package domain

import "time"

type Report struct {
	UserId          string            `json:"user_id"`
	Username        string            `json:"username"`
	UserEmail       string            `json:"email"`
	Month           time.Month        `json:"month"`
	Year            int               `json:"year"`
	TotalIncome     float64           `json:"total_income"`
	TotalExpenses   float64           `json:"total_expenses"`
	NetBalance      float64           `json:"net_balance"`
	OriginSummary   []OriginSummary   `json:"origin_summary"`
	CategorySummary []CategorySummary `json:"category_summary"`
	DebtSummary     DebtSummary       `json:"debt_summary"`
}

// DebtSummary groups the debt activity of the month and the pending balances.
// Debt payments are not counted as income or expenses; purchases on debt are expenses.
type DebtSummary struct {
	PaymentsReceived float64 `json:"payments_received"` // payments received this month on debts owed to the user
	PaymentsMade     float64 `json:"payments_made"`     // payments made this month on debts the user owes
	PurchasesOnDebt  float64 `json:"purchases_on_debt"` // credit purchases of the month, already included in TotalExpenses
	PendingOwedToMe  float64 `json:"pending_owed_to_me"`
	PendingIOwe      float64 `json:"pending_i_owe"`
	ActiveDebts      int     `json:"active_debts"`
}

type OriginSummary struct {
	OriginName    string  `json:"origin_name"`
	TotalIncome   float64 `json:"total_income"`
	TotalExpenses float64 `json:"total_expenses"`
	OriginBalance float64 `json:"origin_balance"`
}

type CategorySummary struct {
	OutputCategory string  `json:"output_category"`
	TotalExpenses  float64 `json:"total_expenses"`
	Count          int     `json:"count"`
}

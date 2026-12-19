package service

import (
	"context"
	"personal-finance/core/domain"
	"personal-finance/core/port"
	"time"
)

type ReportService struct {
	authService        port.AuthService
	transactionService port.TransactionService
	originService      port.OriginService
	debtService        port.DebtService
	mailAdapter        port.MailReportAdapter
}

func NewReportService(
	authService port.AuthService,
	transactionService port.TransactionService,
	originService port.OriginService,
	debtService port.DebtService,
	mailAdapter port.MailReportAdapter) *ReportService {

	return &ReportService{
		authService,
		transactionService,
		originService,
		debtService,
		mailAdapter,
	}
}

func (rs *ReportService) GenerateMonthlyReport(ctx context.Context, userId string) error {

	var report domain.Report
	var transactionList []domain.Transaction
	var page uint64 = 1
	var limit uint64 = 200

	var lastMonth, year = previousMonth(time.Now())

	user, err := rs.authService.GetUserById(ctx, userId)
	if err != nil {
		return err
	}

	report.UserId = user.ID
	report.Username = user.Username
	report.UserEmail = user.Email
	report.Month = lastMonth
	report.Year = year

	origins, err := rs.originService.GetOriginsByUserId(ctx, user.ID)
	if err != nil {
		return err
	}

	report.NetBalance = calculateUserTotalNetwork(origins)

	for {
		transactions, _, totalPages, err := rs.transactionService.GetTransactionsByDate(ctx, user.ID, page, limit, year, int(lastMonth))
		if err != nil {
			return err
		}

		transactionList = append(transactionList, transactions...)

		page += 1

		if int(page) > totalPages {
			break
		}
	}

	debts, err := rs.debtService.GetDebtsByUserId(ctx, user.ID, "")
	if err != nil {
		return err
	}

	filteredTransactions := filterTransactionsByType(transactionList, debts)

	report.TotalIncome, report.TotalExpenses = calculateIncomeAndExpenses(filteredTransactions)
	report.OriginSummary = calculateOriginSummary(filteredTransactions, origins)
	report.CategorySummary = calculateCategorySummary(filteredTransactions)
	report.DebtSummary = calculateDebtSummary(transactionList, debts)

	return rs.mailAdapter.SendMail(report)
}

// previousMonth returns the month and year the report covers: the month before now.
// It starts from the first day of the month so that AddDate never normalizes
// a day that does not exist (March 31 - 1 month would be March 3), and takes the
// year from that date so a report made in January covers December of last year.
func previousMonth(now time.Time) (time.Month, int) {

	firstOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	previous := firstOfMonth.AddDate(0, -1, 0)

	return previous.Month(), previous.Year()
}

// debtDirections maps every debt id to its direction.
func debtDirections(debts []domain.Debt) map[string]string {

	directionById := make(map[string]string, len(debts))

	for _, debt := range debts {
		directionById[debt.ID] = debt.Direction
	}

	return directionById
}

// isPurchaseOnDebt reports whether the transaction is a purchase made on debt
// (e.g. with a credit card): an increase, without origin, of a debt the user owes.
// With an origin it is borrowed money that entered an account, not an expense.
func isPurchaseOnDebt(transaction domain.Transaction, directionById map[string]string) bool {

	return transaction.Type == domain.TransactionTypeDebt &&
		transaction.Subject == domain.DebtSubjectIncrease &&
		!isSet(transaction.OriginId) &&
		isSet(transaction.DebtId) &&
		directionById[*transaction.DebtId] == domain.DebtDirectionBorrowed
}

// filterTransactionsByType keeps what counts as income or expense: Income, Output
// and the purchases made on debt.
func filterTransactionsByType(transactionList []domain.Transaction, debts []domain.Debt) []domain.Transaction {

	directionById := debtDirections(debts)
	var filteredTransactionList []domain.Transaction

	for _, transaction := range transactionList {
		if transaction.Type == "Income" || transaction.Type == "Output" || isPurchaseOnDebt(transaction, directionById) {
			filteredTransactionList = append(filteredTransactionList, transaction)
		}
	}

	return filteredTransactionList
}

func calculateUserTotalNetwork(origins []domain.Origin) float64 {

	var totalNetwork float64 = 0

	for _, origin := range origins {
		totalNetwork += origin.Total
	}

	return totalNetwork
}

func calculateIncomeAndExpenses(transactions []domain.Transaction) (float64, float64) {

	var totalIncome float64 = 0
	var totalExpenses float64 = 0

	for _, transaction := range transactions {

		if transaction.Type == "Income" {
			totalIncome += transaction.Amount
		} else {
			totalExpenses += transaction.Amount
		}
	}

	return totalIncome, totalExpenses
}

func calculateOriginSummary(transactions []domain.Transaction, origins []domain.Origin) []domain.OriginSummary {

	incomeMap := make(map[string]float64)
	outputMap := make(map[string]float64)
	var originSummaryList []domain.OriginSummary

	for _, origin := range origins {
		incomeMap[origin.ID] = 0
		outputMap[origin.ID] = 0
	}

	for _, transaction := range transactions {

		if transaction.OriginId == nil {
			continue
		}

		originId := *transaction.OriginId

		if transaction.Type == "Income" {
			incomeMap[originId] += transaction.Amount
		} else {
			outputMap[originId] += transaction.Amount
		}
	}

	for _, origin := range origins {
		var originSummary domain.OriginSummary
		originSummary.OriginName = origin.Name
		originSummary.OriginBalance = origin.Total
		originSummary.TotalIncome = incomeMap[origin.ID]
		originSummary.TotalExpenses = outputMap[origin.ID]

		originSummaryList = append(originSummaryList, originSummary)
	}

	return originSummaryList
}

func calculateCategorySummary(transactions []domain.Transaction) []domain.CategorySummary {

	totalMap := make(map[string]float64)
	countMap := make(map[string]int)
	var categoryOrder []string
	var categorySummaryList []domain.CategorySummary

	for _, transaction := range transactions {

		if transaction.OutputCategory == "" {
			continue
		}

		if _, exists := totalMap[transaction.OutputCategory]; !exists {
			categoryOrder = append(categoryOrder, transaction.OutputCategory)
		}

		totalMap[transaction.OutputCategory] += transaction.Amount
		countMap[transaction.OutputCategory] += 1
	}

	for _, category := range categoryOrder {
		var categorySummary domain.CategorySummary
		categorySummary.OutputCategory = category
		categorySummary.TotalExpenses = totalMap[category]
		categorySummary.Count = countMap[category]

		categorySummaryList = append(categorySummaryList, categorySummary)
	}

	return categorySummaryList
}

// calculateDebtSummary sums the debt payments of the month (by direction), the
// purchases made on debt and the pending balances of the active debts. Payments
// are not income or expenses; the purchases are already part of the expenses.
func calculateDebtSummary(transactions []domain.Transaction, debts []domain.Debt) domain.DebtSummary {

	var summary domain.DebtSummary
	directionById := debtDirections(debts)

	for _, debt := range debts {
		if debt.Status != domain.DebtStatusActive {
			continue
		}

		summary.ActiveDebts += 1

		if debt.Direction == domain.DebtDirectionLent {
			summary.PendingOwedToMe += debt.Balance
		} else {
			summary.PendingIOwe += debt.Balance
		}
	}

	for _, transaction := range transactions {

		if isPurchaseOnDebt(transaction, directionById) {
			summary.PurchasesOnDebt += transaction.Amount
			continue
		}

		if transaction.Type != domain.TransactionTypeDebt ||
			transaction.Subject != domain.DebtSubjectPayment ||
			transaction.DebtId == nil {
			continue
		}

		switch directionById[*transaction.DebtId] {
		case domain.DebtDirectionLent:
			summary.PaymentsReceived += transaction.Amount
		case domain.DebtDirectionBorrowed:
			summary.PaymentsMade += transaction.Amount
		}
	}

	return summary
}
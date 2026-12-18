package http

import (
	"personal-finance/adapter/config"
	"personal-finance/adapter/handler/http/token"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

type Router struct {
	*gin.Engine
}

func NewRouter(
	config *config.Container,
	transactionHandler TransactionHandler,
	authHandler AuthHandler,
	originHandler OriginHandler,
	reportHandler ReportHandler,
	debtHandler DebtHandler,
	fixedExpenseHandler FixedExpenseHandler,
	passwordResetHandler PasswordResetHandler,
) (*Router, error) {

	if config.App.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	middleware := token.NewAuthMiddleware()

	allowedOrigins := strings.Split(config.App.AllowedOrigins, ",")

	router := gin.Default()

	router.Use(cors.New(cors.Config{
		AllowOrigins:     allowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	v1 := router.Group("/v1")
	{
		status := v1.Group("")
		{
			status.GET("/", transactionHandler.GetStatus)
			status.GET("/status", transactionHandler.GetStatus)
		}

		auth := v1.Group("/users")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.POST("/forgot-password", passwordResetHandler.ForgotPassword)
			auth.POST("/reset-password", passwordResetHandler.ResetPassword)
		}
		auth.Use(middleware.Implement(config.Token))
		{
			auth.GET("/", authHandler.GetUserById)
			auth.PUT("/:id", authHandler.UpdateUser)
			auth.DELETE("/:id", authHandler.DeleteUser)
		}

		transaction := v1.Group("/transactions")
		transaction.Use(middleware.Implement(config.Token))
		{
			transaction.GET("/", transactionHandler.GetTransactionsByUserId)
			transaction.GET("/filter_date", transactionHandler.GetTransactionsByDate)
			transaction.GET("/filter_type", transactionHandler.GetTransactionsByType)
			transaction.GET("/:id", transactionHandler.GetTransactionById)
			transaction.POST("/", transactionHandler.CreateTransaction)
			transaction.POST("/exchange", transactionHandler.CreateTransactionExchange)
			transaction.PUT("/:id", transactionHandler.UpdateTransaction)
			transaction.DELETE("/:id", transactionHandler.DeleteTransaction)
		}

		origin := v1.Group("/origins")
		origin.Use(middleware.Implement(config.Token))
		{
			origin.GET("/", originHandler.GetOriginsByUserId)
			origin.GET("/:id", originHandler.GetOriginById)
			origin.POST("/", originHandler.CreateOrigin)
			origin.PUT("/:id", originHandler.UpdateOrigin)
			origin.DELETE("/:id", originHandler.DeleteOrigin)
		}

		debt := v1.Group("/debts")
		debt.Use(middleware.Implement(config.Token))
		{
			debt.GET("/", debtHandler.GetDebtsByUserId)
			debt.GET("/:id", debtHandler.GetDebtById)
			debt.GET("/:id/transactions", debtHandler.GetDebtTransactions)
			debt.POST("/", debtHandler.CreateDebt)
			debt.PUT("/:id", debtHandler.UpdateDebt)
			debt.DELETE("/:id", debtHandler.DeleteDebt)
		}

		fixedExpense := v1.Group("/fixed-expenses")
		fixedExpense.Use(middleware.Implement(config.Token))
		{
			fixedExpense.GET("/", fixedExpenseHandler.GetFixedExpenses)
			fixedExpense.GET("/:id", fixedExpenseHandler.GetFixedExpenseById)
			fixedExpense.POST("/", fixedExpenseHandler.CreateFixedExpense)
			fixedExpense.POST("/reset", fixedExpenseHandler.ResetFixedExpensesPaid)
			fixedExpense.PUT("/:id", fixedExpenseHandler.UpdateFixedExpense)
			fixedExpense.PUT("/:id/paid", fixedExpenseHandler.SetFixedExpensePaid)
			fixedExpense.DELETE("/:id", fixedExpenseHandler.DeleteFixedExpense)
		}

		report := v1.Group("/reports")
		report.Use(middleware.Implement(config.Token))
		{
			report.GET("/", reportHandler.GenerateMonthlyTransactionReport)
		}
	}

	return &Router{
		router,
	}, nil
}

func (r *Router) Serve(listenAddr string) error {
	return r.Run(listenAddr)
}

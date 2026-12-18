package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"personal-finance/adapter/config"
	"personal-finance/adapter/handler/http"
	"personal-finance/adapter/storage/cloud"
	"personal-finance/adapter/storage/cloud/adapter"
	"personal-finance/adapter/storage/db"
	"personal-finance/adapter/storage/db/repository"
	"personal-finance/adapter/web/mail"
	"personal-finance/core/service"

	"github.com/go-playground/validator/v10"
)

func main() {

	config, err := config.New()
	if err != nil {
		slog.Error("error loading environment variables", "error", err)
		os.Exit(1)
	}

	slog.Info("Starting the application", "app", config.App.Name, "env", config.App.Env)

	ctx := context.Background()

	dbClient, database, err := db.New(ctx, config.DB)
	if err != nil {
		slog.Error("Error connecting to database", "error", err)
		os.Exit(1)
	}
	txManager := db.NewMongoTransactionManager(dbClient)

	storage, err := cloud.New(ctx, config.ImageCloud)
	if err != nil {
		slog.Error("Error connecting to storage service", "error", err)
		os.Exit(1)
	}

	validate := validator.New()

	originRepo := repository.NewOriginRepository(database, config.DB)
	originService := service.NewOriginService(originRepo)
	originHandler := http.NewOriginHandler(originService, validate)

	debtRepo := repository.NewDebtRepository(database, config.DB)

	transactionRepo := repository.NewTransactionRepository(database, config.DB)
	transactionService := service.NewTransactionService(transactionRepo, originRepo, debtRepo, txManager)
	transactionHandler := http.NewTransactionHandler(transactionService, validate)

	debtService := service.NewDebtService(debtRepo, transactionRepo, originRepo, txManager)
	debtHandler := http.NewDebtHandler(debtService, validate)

	fixedExpenseRepo := repository.NewFixedExpenseRepository(database, config.DB)
	fixedExpenseService := service.NewFixedExpenseService(fixedExpenseRepo)
	fixedExpenseHandler := http.NewFixedExpenseHandler(fixedExpenseService, validate)

	authRepo := repository.NewAuthRepository(database, config.DB)
	imageAdapter := adapter.NewImageAdapter(storage)
	authService := service.NewAuthService(authRepo, transactionRepo, originRepo, debtRepo, fixedExpenseRepo, imageAdapter, txManager)
	authHandler := http.NewAuthHandler(authService, validate, config.Token)

	passwordResetMail := mail.NewMailPasswordResetAdapter(config.Mail)
	passwordResetService := service.NewPasswordResetService(authRepo, passwordResetMail, config.App.FrontendURL)
	passwordResetHandler := http.NewPasswordResetHandler(passwordResetService)

	mailAdapter := mail.NewMailReportAdapter(config.Mail)
	reportService := service.NewReportService(authService, transactionService, originService, debtService, mailAdapter)
	reportHandler := http.NewReportHandler(reportService)

	router, err := http.NewRouter(config, *transactionHandler, *authHandler, *originHandler, *reportHandler, *debtHandler, *fixedExpenseHandler, *passwordResetHandler)
	if err != nil {
		slog.Error("Error initializing router", "error", err)
		os.Exit(1)
	}

	listenPort := fmt.Sprintf(":%s", config.App.Port)
	slog.Info("Starting HTTP sever", "port", listenPort)

	err = router.Serve(listenPort)
	if err != nil {
		slog.Error("Error starting HTTP server", "error", err)
		os.Exit(1)
	}
}

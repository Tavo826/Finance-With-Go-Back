package handler

import (
	"context"
	"log/slog"
	"net/http"
	"sync"

	"personal-finance/adapter/config"
	ginhttp "personal-finance/adapter/handler/http"
	"personal-finance/adapter/storage/cloud"
	"personal-finance/adapter/storage/cloud/adapter"
	"personal-finance/adapter/storage/db"
	"personal-finance/adapter/storage/db/repository"
	"personal-finance/adapter/web/mail"
	"personal-finance/core/service"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

var (
	ginApp  *gin.Engine
	once    sync.Once
	initErr error
)

func initialize() {
	cfg, err := config.New()
	if err != nil {
		slog.Error("error loading environment variables", "error", err)
		initErr = err
		return
	}

	ctx := context.Background()

	dbClient, database, err := db.New(ctx, cfg.DB)
	if err != nil {
		slog.Error("error connecting to database", "error", err)
		initErr = err
		return
	}
	txManager := db.NewMongoTransactionManager(dbClient)

	storage, err := cloud.New(ctx, cfg.ImageCloud)
	if err != nil {
		slog.Error("error connecting to storage service", "error", err)
		initErr = err
		return
	}

	validate := validator.New()

	originRepo := repository.NewOriginRepository(database, cfg.DB)
	originService := service.NewOriginService(originRepo)
	originHandler := ginhttp.NewOriginHandler(originService, validate)

	debtRepo := repository.NewDebtRepository(database, cfg.DB)

	transactionRepo := repository.NewTransactionRepository(database, cfg.DB)
	transactionService := service.NewTransactionService(transactionRepo, originRepo, debtRepo, txManager)
	transactionHandler := ginhttp.NewTransactionHandler(transactionService, validate)

	debtService := service.NewDebtService(debtRepo, transactionRepo, originRepo, txManager)
	debtHandler := ginhttp.NewDebtHandler(debtService, validate)

	fixedExpenseRepo := repository.NewFixedExpenseRepository(database, cfg.DB)
	fixedExpenseService := service.NewFixedExpenseService(fixedExpenseRepo)
	fixedExpenseHandler := ginhttp.NewFixedExpenseHandler(fixedExpenseService, validate)

	authRepo := repository.NewAuthRepository(database, cfg.DB)
	imageAdapter := adapter.NewImageAdapter(storage)
	authService := service.NewAuthService(authRepo, transactionRepo, originRepo, debtRepo, fixedExpenseRepo, imageAdapter, txManager)
	authHandler := ginhttp.NewAuthHandler(authService, validate, cfg.Token)

	passwordResetMail := mail.NewMailPasswordResetAdapter(cfg.Mail)
	passwordResetService := service.NewPasswordResetService(authRepo, passwordResetMail, cfg.App.FrontendURL)
	passwordResetHandler := ginhttp.NewPasswordResetHandler(passwordResetService)

	mailAdapter := mail.NewMailReportAdapter(cfg.Mail)
	reportService := service.NewReportService(authService, transactionService, originService, debtService, mailAdapter)
	reportHandler := ginhttp.NewReportHandler(reportService)

	router, err := ginhttp.NewRouter(cfg, *transactionHandler, *authHandler, *originHandler, *reportHandler, *debtHandler, *fixedExpenseHandler, *passwordResetHandler)
	if err != nil {
		slog.Error("error initializing router", "error", err)
		initErr = err
		return
	}

	ginApp = router.Engine
}

func Handler(w http.ResponseWriter, r *http.Request) {
	once.Do(initialize)
	if initErr != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	ginApp.ServeHTTP(w, r)
}

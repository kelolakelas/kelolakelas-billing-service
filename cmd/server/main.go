package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "github.com/kelolakelas/kelolakelas-billing-service/docs"
	"github.com/kelolakelas/kelolakelas-billing-service/internal/config"
	"github.com/kelolakelas/kelolakelas-billing-service/internal/delivery/http/handler"
	"github.com/kelolakelas/kelolakelas-billing-service/internal/delivery/http/middleware"
	"github.com/kelolakelas/kelolakelas-billing-service/internal/repository"
	"github.com/kelolakelas/kelolakelas-billing-service/internal/usecase"
	"github.com/kelolakelas/kelolakelas-billing-service/pkg/academic"
	"github.com/kelolakelas/kelolakelas-billing-service/pkg/database"
	"github.com/kelolakelas/kelolakelas-billing-service/pkg/duitku"
	"github.com/kelolakelas/kelolakelas-billing-service/pkg/email"
	"github.com/kelolakelas/kelolakelas-billing-service/pkg/identity"
)

// @title KelolaKelas Billing Service API
// @version 1.0
// @description Billing and Payment Service for KelolaKelas Platform
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey InternalServiceCredential
// @in header
// @name X-Internal-Service-Credential
func main() {
	// Initialize JSON logging
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Load Configuration
	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}

	// Initialize DB Connection
	db, err := database.NewPostgresDB(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, cfg.DBChannelBinding)
	if err != nil {
		slog.Error("Database connection failed", "error", err)
		os.Exit(1)
	}

	// Initialize Clients
	duitkuClient := duitku.NewClient(cfg.DuitkuAPIBaseURL, cfg.DuitkuAPIKey, cfg.DuitkuMerchantCode, &http.Client{Timeout: time.Duration(cfg.DuitkuHTTPTimeoutSeconds) * time.Second})
	academicClient := academic.NewClient(cfg.AcademicServiceURL, cfg.InternalServiceCredential)

	// Initialize Repositories
	txRepo := repository.NewTransactionRepository(db)
	subscriptionRepo := repository.NewSubscriptionRepository(db)
	walletRepo := repository.NewWalletRepository(db)
	ledgerRepo := repository.NewLedgerEntryRepository(db)
	bankAccountRepo := repository.NewBankAccountRepository(db)
	withdrawalRepo := repository.NewWithdrawalRepository(db)
	voucherRepo := repository.NewVoucherRepository(db)
	txManager := repository.NewTransactionManager(db)
	reconciliationRepo := repository.NewPaymentReconciliationRepository(db)

	// Initialize Usecases
	// The platform fee policy (KEL-99) is read from identity over the same gRPC
	// host and timeout as permission checks. The client connects lazily; while
	// identity is unreachable every new transaction is refused (fail closed).
	feePolicyClient, err := identity.NewFeePolicyClient(cfg.IdentityGRPCHost, time.Duration(cfg.IdentityPermissionTimeoutMs)*time.Millisecond)
	if err != nil {
		slog.Error("Failed to initialize identity fee policy client", "error", err)
		os.Exit(1)
	}
	defer feePolicyClient.Close()
	emailClient, err := email.NewResendClientWithEndpoint(cfg.ResendAPIKey, cfg.ResendFromEmail, cfg.ResendBaseURL, time.Duration(cfg.ResendHTTPTimeoutSeconds)*time.Second)
	if err != nil {
		slog.Error("Invalid email endpoint configuration")
		os.Exit(1)
	}
	txUsecase := usecase.WithPlatformFeePolicy(usecase.NewTransactionUsecaseWithReconciliation(txRepo, walletRepo, ledgerRepo, subscriptionRepo, duitkuClient, academicClient, cfg, txManager, reconciliationRepo, emailClient), feePolicyClient)
	worker := usecase.NewSubscriptionWorker(subscriptionRepo, txRepo, duitkuClient, emailClient, cfg).WithPlatformFeePolicy(feePolicyClient).WithLifecycle(subscriptionRepo.(repository.SubscriptionLifecycleRepository))
	refundRepo := repository.NewRefundRepository(db)
	refundHandler := handler.NewRefundHandler(refundRepo)
	reconciliationWorker := usecase.NewPaymentReconciliationWorker(reconciliationRepo, academicClient, cfg).WithLifecycle(subscriptionRepo.(repository.SubscriptionLifecycleRepository)).WithRefunds(refundRepo)
	// The expiry worker only needs the expiry capability; when the repository does
	// not provide it the worker stays idle instead of failing startup.
	expiryRepo, expiryRepoOK := txRepo.(repository.TransactionExpiryRepository)
	if !expiryRepoOK {
		slog.Warn("transaction repository does not support expiry; unpaid transactions will not be expired automatically")
	}
	expiryWorker := usecase.NewTransactionExpiryWorker(expiryRepo, cfg)
	reconciliationAdmin := usecase.WithLifecycleAdmin(usecase.NewReconciliationAdminUsecase(reconciliationRepo), subscriptionRepo.(repository.SubscriptionLifecycleRepository))

	voucherReservations := repository.NewVoucherReservation(db)
	txUsecase = usecase.WithVoucherReservations(txUsecase, voucherReservations)
	// Initialize Handlers
	txHandler := handler.NewTransactionHandler(txUsecase, duitkuClient)
	reconciliationHandler := handler.NewReconciliationHandler(reconciliationAdmin)
	walletHandler := handler.NewWalletHandler(usecase.NewWalletUsecase(walletRepo, ledgerRepo))
	bankAccountHandler := handler.NewBankAccountHandler(usecase.NewBankAccountUsecase(bankAccountRepo, withdrawalRepo, txManager))
	withdrawalHandler := handler.NewWithdrawalHandler(usecase.NewWithdrawalUsecase(walletRepo, ledgerRepo, bankAccountRepo, withdrawalRepo, txManager, cfg.WithdrawalMinimumAmount))
	voucherHandler := handler.NewVoucherHandler(usecase.NewVoucherUsecase(voucherRepo, txManager))
	platformWithdrawalHandler := handler.NewPlatformWithdrawalHandler(usecase.NewPlatformWithdrawalUsecase(withdrawalRepo, walletRepo, ledgerRepo, txManager))

	// Initialize Router
	r := gin.New()
	r.Use(middleware.RequestLog(), gin.Recovery())

	// Health check endpoint
	r.GET("/health", healthHandler("billing-service"))
	sqlDB, err := db.DB()
	if err != nil {
		slog.Error("Failed to access database pool", "error", err)
		os.Exit(1)
	}
	r.GET("/ready", readinessHandler(sqlDB))

	// Swagger UI
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// Routes
	// The permission client connects lazily: billing still starts while identity is
	// unreachable, and tenant transaction reads answer 503 until it is back.
	permissionClient, err := identity.NewPermissionClient(cfg.IdentityGRPCHost, time.Duration(cfg.IdentityPermissionTimeoutMs)*time.Millisecond)
	if err != nil {
		slog.Error("Failed to initialize identity permission client", "error", err)
		os.Exit(1)
	}
	defer permissionClient.Close()
	platformClient, err := identity.NewPlatformAdminClient(cfg.IdentityGRPCHost, time.Duration(cfg.IdentityPermissionTimeoutMs)*time.Millisecond)
	if err != nil {
		slog.Error("Failed to initialize platform authorization client", "error", err)
		os.Exit(1)
	}
	defer platformClient.Close()
	registerRoutes(r, routeHandlers{
		readPrivateInvoice:     handler.ReadPrivateRequestInvoice(repository.NewPrivateInvoiceReader(db)),
		duitkuWebhook:          txHandler.HandleDuitkuWebhook,
		recordRefund:           refundHandler.Record,
		listTransactions:       txHandler.List,
		salesSummary:           txHandler.SalesSummary,
		exportTransactions:     txHandler.Export,
		getTransaction:         txHandler.Get,
		generateInternal:       txHandler.GenerateInternalSubscriptionPayment,
		previewVoucher:         handler.VoucherPreview(usecase.NewVoucherPreviewUsecase(voucherReservations)),
		cancelInternal:         txHandler.CancelInternalEnrollmentPayment,
		listReconciliations:    reconciliationHandler.ListReconciliations,
		listLifecycle:          reconciliationHandler.ListSubscriptionLifecycle,
		requeueReconciliations: reconciliationHandler.RequeueTerminalFailedReconciliations,
		walletBalance:          walletHandler.GetBalance,
		listLedger:             walletHandler.ListLedger,
		listBankAccounts:       bankAccountHandler.ListBankAccounts,
		createBankAccount:      bankAccountHandler.CreateBankAccount,
		updateBankAccount:      bankAccountHandler.UpdateBankAccount,
		deleteBankAccount:      bankAccountHandler.DeleteBankAccount,
		setPrimaryBankAccount:  bankAccountHandler.SetPrimaryBankAccount,
		requestWithdrawal:      withdrawalHandler.RequestWithdrawal,
		cancelWithdrawal:       withdrawalHandler.CancelWithdrawal,
		getWithdrawal:          withdrawalHandler.GetWithdrawal,
		listWithdrawals:        withdrawalHandler.ListWithdrawals,
		listVouchers:           voucherHandler.ListVouchers,
		getVoucher:             voucherHandler.GetVoucher,
		createVoucher:          voucherHandler.CreateVoucher,
		updateVoucher:          voucherHandler.UpdateVoucher,
		deleteVoucher:          voucherHandler.DeleteVoucher,
		platformWithdrawals:    platformWithdrawalHandler.ListRequested,
		platformMarkPaid:       platformWithdrawalHandler.MarkPaid,
		platformReject:         platformWithdrawalHandler.Reject,
	}, cfg.JWTSecret, cfg.InternalServiceCredential, permissionClient, platformClient)

	server := newHTTPServer(cfg, r)
	// The workers and the HTTP server stop on the same signal context; KEL-71 only
	// bounded the server's connections and left this lifecycle unchanged.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go usecase.RunPrivatePaymentEmails(ctx, txRepo, emailClient, time.Minute)
	if cfg.SubscriptionWorkerEnabled {
		go worker.Run(ctx)
	}
	if cfg.PaymentReconciliationWorkerEnabled {
		go reconciliationWorker.Run(ctx)
	}
	if cfg.TransactionExpiryWorkerEnabled {
		go expiryWorker.Run(ctx)
	}
	slog.Info("Starting billing service",
		"port", cfg.Port,
		"server_read_header_timeout_seconds", cfg.ServerReadHeaderTimeout,
		"server_read_timeout_seconds", cfg.ServerReadTimeout,
		"server_write_timeout_seconds", cfg.ServerWriteTimeout,
		"server_idle_timeout_seconds", cfg.ServerIdleTimeout,
	)
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Failed to start billing service", "error", err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Failed to shutdown billing service", "error", err)
	}
}

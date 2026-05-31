// Command server — точка входа REST API банковского сервиса.
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"bankapi/internal/cbr"
	"bankapi/internal/config"
	"bankapi/internal/db"
	"bankapi/internal/handler"
	"bankapi/internal/logger"
	"bankapi/internal/mailer"
	"bankapi/internal/middleware"
	"bankapi/internal/repository"
	"bankapi/internal/scheduler"
	"bankapi/internal/security"
	"bankapi/internal/service"

	"github.com/gorilla/mux"
	"github.com/joho/godotenv"
)

func main() {
	// .env не обязателен (в docker-compose переменные приходят из окружения).
	_ = godotenv.Load()

	cfg := config.Load()
	log := logger.New(cfg.LogLevel)

	conn, err := db.Connect(cfg.DSN(), log)
	if err != nil {
		log.Fatalf("не удалось подключиться к БД: %v", err)
	}
	defer conn.Close()

	if err := db.Migrate(conn, log); err != nil {
		log.Fatalf("не удалось применить миграции: %v", err)
	}

	// --- Сборка зависимостей снизу вверх: security/repo → service → handler ---
	jwtManager := security.NewJWTManager(cfg.JWTSecret, 24*time.Hour)
	cardCrypto := security.NewCardCrypto(cfg.PGPPassphrase, cfg.HMACSecret)
	cbrClient := cbr.NewClient(cfg.CreditMargin, log)
	smtpPort, _ := strconv.Atoi(cfg.SMTPPort)
	mailService := mailer.New(cfg.SMTPHost, smtpPort, cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPFrom, log)
	authMW := middleware.NewAuth(jwtManager)

	userRepo := repository.NewUserRepository(conn)
	accountRepo := repository.NewAccountRepository(conn)
	transactionRepo := repository.NewTransactionRepository(conn)
	cardRepo := repository.NewCardRepository(conn)
	creditRepo := repository.NewCreditRepository(conn)
	analyticsRepo := repository.NewAnalyticsRepository(conn)

	authService := service.NewAuthService(userRepo, jwtManager, log)
	accountService := service.NewAccountService(accountRepo, transactionRepo, log)
	cardService := service.NewCardService(cardRepo, accountRepo, cardCrypto, log)
	creditService := service.NewCreditService(creditRepo, accountRepo, userRepo, cbrClient, mailService, log)
	analyticsService := service.NewAnalyticsService(analyticsRepo, accountRepo)

	// Фоновый шедулер автосписания платежей по кредитам.
	creditScheduler := scheduler.New(creditRepo, mailService, cfg.SchedulerInterval, log)
	schedulerCtx, stopScheduler := context.WithCancel(context.Background())
	creditScheduler.Start(schedulerCtx)
	defer stopScheduler()

	authHandler := handler.NewAuthHandler(authService)
	accountHandler := handler.NewAccountHandler(accountService)
	cardHandler := handler.NewCardHandler(cardService)
	creditHandler := handler.NewCreditHandler(creditService)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsService)

	// --- Маршрутизация ---
	r := mux.NewRouter()
	r.HandleFunc("/health", healthHandler).Methods(http.MethodGet)

	// Публичные маршруты (без JWT).
	r.HandleFunc("/register", authHandler.Register).Methods(http.MethodPost)
	r.HandleFunc("/login", authHandler.Login).Methods(http.MethodPost)

	// Защищённые маршруты: отдельный subrouter с навешенным AuthMiddleware.
	// Любой запрос сюда сначала проходит проверку JWT.
	api := r.PathPrefix("").Subrouter()
	api.Use(authMW.Handle)

	api.HandleFunc("/accounts", accountHandler.Create).Methods(http.MethodPost)
	api.HandleFunc("/accounts", accountHandler.List).Methods(http.MethodGet)
	api.HandleFunc("/accounts/{id}", accountHandler.GetOne).Methods(http.MethodGet)
	api.HandleFunc("/accounts/{id}/deposit", accountHandler.Deposit).Methods(http.MethodPost)
	api.HandleFunc("/accounts/{id}/withdraw", accountHandler.Withdraw).Methods(http.MethodPost)
	api.HandleFunc("/accounts/{id}/transactions", accountHandler.History).Methods(http.MethodGet)
	api.HandleFunc("/transfer", accountHandler.Transfer).Methods(http.MethodPost)

	api.HandleFunc("/cards", cardHandler.Issue).Methods(http.MethodPost)
	api.HandleFunc("/accounts/{id}/cards", cardHandler.List).Methods(http.MethodGet)
	api.HandleFunc("/cards/{id}", cardHandler.Get).Methods(http.MethodGet)

	api.HandleFunc("/credits", creditHandler.Issue).Methods(http.MethodPost)
	api.HandleFunc("/credits/{creditId}/schedule", creditHandler.Schedule).Methods(http.MethodGet)

	api.HandleFunc("/analytics", analyticsHandler.Overview).Methods(http.MethodGet)
	api.HandleFunc("/accounts/{id}/predict", analyticsHandler.Predict).Methods(http.MethodGet)

	srv := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	// Запускаем сервер в горутине, чтобы перехватывать сигналы остановки.
	go func() {
		log.Infof("сервер слушает на :%s", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("ошибка сервера: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Info("получен сигнал остановки, завершаем работу...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Errorf("ошибка graceful shutdown: %v", err)
	}
	log.Info("сервер остановлен")
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

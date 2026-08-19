package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/api"
	"bbs-aptcms/backend/internal/config"
	"bbs-aptcms/backend/internal/database"
	"bbs-aptcms/backend/internal/draft"
	"bbs-aptcms/backend/internal/enterprise"
	"bbs-aptcms/backend/internal/logging"
	"bbs-aptcms/backend/internal/migration"
	"bbs-aptcms/backend/internal/notification"
	"bbs-aptcms/backend/internal/settings"
)

// distDir возвращает абсолютный путь к каталогу собранного фронтенда.
func distDir() string {
	wd, err := os.Getwd()
	if err != nil {
		return "frontend/dist"
	}
	dir := wd
	for {
		candidate := filepath.Join(dir, "frontend", "dist")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return filepath.Join(wd, "frontend", "dist")
}

func main() {
	// Центральное журналирование включаем первым — до любого логирования,
	// чтобы уровень из настроек фильтровал и стартовые сообщения (log.*).
	logging.Init()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Ошибка загрузки конфигурации: %v", err)
	}

	if err := database.Init(cfg.Database); err != nil {
		log.Printf("БД не доступна: %v — сервер запущен без БД", err)
	} else {
		if err := migration.Apply(cfg.Database); err != nil {
			log.Fatalf("Ошибка применения миграций: %v", err)
		}
	}
	defer database.Close()

	// Включаем файловый вывод журнала из настроек (уровень + путь) и держим
	// его актуальным фоном без перезапуска. Reconcile также подхватывает
	// изменения, внесённые, когда БД была недоступна при старте.
	if database.Available() {
		settingsRepo := settings.NewRepository(database.DefaultDB().Pool())
		logging.Configure(context.Background(), settingsRepo)
		go logging.ReconcileLoop(context.Background(), settingsRepo, 30*time.Second)
	}

	router := api.SetupRouter(cfg, database.DefaultDB())

	// Воркер уведомлений: срабатывание напоминаний из заметок и очистка
	// устаревших уведомлений (ретенция 90 дней, п. 4.2.9). Запускаем только
	// при доступной БД. Email-канал — реальный SMTP из config.SMTP; настройки
	// читаются при каждой отправке, поэтому смена SMTP в админке применяется
	// без перезапуска.
	if database.Available() {
		notificationRepo := notification.NewRepository(database.DefaultDB().Pool())
		sender := notification.NewSMTPEmailSender(nil) // nil → config.Load
		worker := notification.NewWorker(notificationRepo, sender, 30*time.Second)
		go worker.Run(context.Background())
	}

	// Воркер очистки песочницы: брошенные draft-аккаунты и просроченные OTP
	// (п. 4.2.13, 152-ФЗ).
	if database.Available() {
		draftRepo := draft.NewRepository(database.DefaultDB().Pool())
		draftWorker := draft.NewWorker(draftRepo, 30*time.Second, 30)
		go draftWorker.Run(context.Background())
	}

	// Initialize auto-invoice scheduler. Автогенерация счетов, пока отключена
	// autoInvoiceService := initAutoInvoiceService(database.DefaultDB().Pool())
	// if autoInvoiceService != nil {
	// 	go runAutoInvoiceScheduler(autoInvoiceService)
	// }

	if frontendDir := distDir(); frontendDir != "" {
		if info, err := os.Stat(frontendDir); err == nil && info.IsDir() {
			assetsDir := filepath.Join(frontendDir, "assets")
			if info, err := os.Stat(assetsDir); err == nil && info.IsDir() {
				router.Static("/assets", assetsDir)
			}
			router.NoRoute(func(c *gin.Context) {
				// Не трогаем API-маршруты
				if strings.HasPrefix(c.Request.URL.Path, "/api/") ||
					strings.HasPrefix(c.Request.URL.Path, "/health") {
					c.Status(http.StatusNotFound)
					return
				}
				c.File(filepath.Join(frontendDir, "index.html"))
			})
			log.Printf("Фронтенд загружен из: %s", frontendDir)
		}
	}

	srv := &http.Server{
		Addr:         cfg.Server.ListenAddress(),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("Сервер запущен на http://localhost%s", cfg.Server.ListenAddress())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Ошибка запуска сервера: %v", err)
		}
	}()

	<-quit
	log.Println("Получен сигнал завершения, остановка сервера...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Ошибка остановки сервера: %v", err)
	}
	log.Println("Сервер остановлен")
}

// initAutoInvoiceService инициализирует сервис автогенерации счётов
func initAutoInvoiceService(dbPool *sql.DB) *enterprise.AutoInvoiceService {
	// Проверяем, есть ли доступ к БД
	if dbPool == nil {
		log.Printf("Пул БД недоступен — автогенерация счётов отключена")
		return nil
	}

	// Создаем репозитории
	enterpriseRepo := enterprise.NewRepository(dbPool)
	settingsRepo := settings.NewRepository(dbPool)

	// Создаем сервис
	autoInvoiceSvc := enterprise.NewAutoInvoiceService(enterpriseRepo, settingsRepo)

	return autoInvoiceSvc
}

// runAutoInvoiceScheduler запускает планировщик автогенерации счётов
func runAutoInvoiceScheduler(autoInvoiceSvc *enterprise.AutoInvoiceService) {
	log.Printf("Запуск планировщика автогенерации счётов...")

	// Сначала выполним проверку при старте (для отладки и запуска вручную)
	ctx := context.Background()
	err := autoInvoiceSvc.ProcessAutoInvoices(ctx)
	if err != nil {
		log.Printf("Ошибка при первоначальной проверке автогенерации счётов: %v", err)
	}

	// Запускаем тикер для регулярной проверки
	ticker := time.NewTicker(24 * time.Hour) // раз в день
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			err := autoInvoiceSvc.ProcessAutoInvoices(ctx)
			if err != nil {
				log.Printf("Ошибка при автогенерации счётов: %v", err)
			} else {
				log.Printf("Проверка автогенерации счётов завершена успешно")
			}
		}
	}
}

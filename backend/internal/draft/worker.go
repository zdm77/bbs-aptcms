package draft

import (
	"context"
	"log"
	"log/slog"
	"time"
)

// Worker — периодическая фоновая задача очистки песочницы (п. 4.2.13, 152-ФЗ):
// удаляет брошенные draft-аккаунты без активности и просроченные OTP-коды.
type Worker struct {
	repo     *Repository
	interval time.Duration
	// staleDays — срок бездействия, после которого draft-аккаунт удаляется.
	staleDays int
}

// NewWorker создаёт Worker. interval — период опроса (30 с), staleDays —
// срок бездействия (30 дней).
func NewWorker(repo *Repository, interval time.Duration, staleDays int) *Worker {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if staleDays <= 0 {
		staleDays = 30
	}
	return &Worker{repo: repo, interval: interval, staleDays: staleDays}
}

// Run запускает цикл очистки до отмены ctx. Первый проход — сразу.
func (w *Worker) Run(ctx context.Context) {
	log.Printf("[draft] воркер очистки песочницы запущен, интервал %s, срок %d дн", w.interval, w.staleDays)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	w.fire(ctx)
	for {
		select {
		case <-ctx.Done():
			log.Println("[draft] воркер очистки песочницы остановлен")
			return
		case <-ticker.C:
			w.fire(ctx)
		}
	}
}

func (w *Worker) fire(ctx context.Context) {
	if n, err := w.repo.DeleteStaleDraftUsers(ctx, w.staleDays); err != nil {
		slog.Error("[draft] удаление брошенных draft-аккаунтов", "error", err)
	} else if n > 0 {
		log.Printf("[draft] удалено брошенных draft-аккаунтов: %d", n)
	}

	if n, err := w.repo.DeleteExpiredOTPCodes(ctx); err != nil {
		slog.Error("[draft] очистка просроченных OTP-кодов", "error", err)
	} else if n > 0 {
		log.Printf("[draft] удалено просроченных OTP-кодов: %d", n)
	}
}

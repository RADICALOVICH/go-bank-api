// Package scheduler содержит фоновый процесс, который периодически списывает
// просроченные платежи по кредитам и начисляет штрафы при нехватке средств.
package scheduler

import (
	"context"
	"fmt"
	"time"

	"bankapi/internal/mailer"
	"bankapi/internal/repository"

	"github.com/sirupsen/logrus"
)

// Scheduler периодически обрабатывает просроченные платежи по графику.
type Scheduler struct {
	credits  *repository.CreditRepository
	mailer   *mailer.Mailer
	interval time.Duration
	log      *logrus.Logger
}

// New создаёт шедулер с заданным интервалом проверки.
func New(credits *repository.CreditRepository, m *mailer.Mailer, interval time.Duration, log *logrus.Logger) *Scheduler {
	return &Scheduler{credits: credits, mailer: m, interval: interval, log: log}
}

// Start запускает фоновый цикл. Возвращает управление сразу; цикл крутится в
// горутине до отмены ctx (graceful shutdown вместе с сервером).
func (s *Scheduler) Start(ctx context.Context) {
	s.log.Infof("шедулер запущен, интервал %s", s.interval)

	go func() {
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		s.runOnce() // первый прогон сразу при старте

		for {
			select {
			case <-ctx.Done():
				s.log.Info("шедулер остановлен")
				return
			case <-ticker.C:
				s.runOnce()
			}
		}
	}()
}

// runOnce — один прогон: найти просроченные платежи и обработать каждый.
func (s *Scheduler) runOnce() {
	due, err := s.credits.DueSchedules(time.Now())
	if err != nil {
		s.log.Errorf("шедулер: не удалось получить просроченные платежи: %v", err)
		return
	}
	if len(due) == 0 {
		s.log.Debug("шедулер: просроченных платежей нет")
		return
	}

	var paid, penalized, unpaid, skipped int
	for _, d := range due {
		result, err := s.credits.ProcessDuePayment(d.ScheduleID)
		if err != nil {
			s.log.Errorf("шедулер: платёж %d не обработан: %v", d.ScheduleID, err)
			continue
		}
		switch result.Outcome {
		case repository.OutcomePaid:
			paid++
			s.notifyPaid(result.UserEmail, result.Amount)
		case repository.OutcomePenalized:
			penalized++
		case repository.OutcomeUnpaid:
			unpaid++
		case repository.OutcomeSkipped:
			skipped++
		}
	}

	s.log.WithFields(logrus.Fields{
		"всего": len(due), "оплачено": paid, "оштрафовано": penalized,
		"без_средств": unpaid, "пропущено": skipped,
	}).Info("шедулер: прогон завершён")
}

// notifyPaid отправляет письмо об успешном списании платежа. Ошибка отправки
// не критична — она уже залогирована внутри mailer.
func (s *Scheduler) notifyPaid(email string, amount float64) {
	subject := "Платёж по кредиту списан"
	body := fmt.Sprintf(`
		<h2>Платёж по кредиту проведён</h2>
		<p>Со счёта списан очередной платёж: <strong>%.2f ₽</strong>.</p>
		<p><small>Это автоматическое уведомление банковского сервиса.</small></p>`, amount)
	_ = s.mailer.Send(email, subject, body)
}

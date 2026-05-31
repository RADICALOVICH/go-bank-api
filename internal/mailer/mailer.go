// Package mailer отправляет email-уведомления по SMTP. Если SMTP не настроен
// (пустой host), отправка тихо пропускается — приложение работает и без почты.
package mailer

import (
	"fmt"

	"github.com/sirupsen/logrus"

	mail "github.com/go-mail/mail/v2"
)

// Mailer формирует и отправляет письма через SMTP.
type Mailer struct {
	host     string
	port     int
	user     string
	password string
	from     string
	enabled  bool
	log      *logrus.Logger
}

// New создаёт mailer. Если host пуст — отправка отключена (enabled=false).
func New(host string, port int, user, password, from string, log *logrus.Logger) *Mailer {
	return &Mailer{
		host:     host,
		port:     port,
		user:     user,
		password: password,
		from:     from,
		enabled:  host != "",
		log:      log,
	}
}

// Send отправляет HTML-письмо. Ошибку отправки логируем, но не считаем
// фатальной для бизнес-операции (письмо вторично).
func (m *Mailer) Send(to, subject, htmlBody string) error {
	if !m.enabled {
		m.log.Infof("SMTP не настроен — письмо %q для %s пропущено", subject, to)
		return nil
	}

	msg := mail.NewMessage()
	msg.SetHeader("From", m.from)
	msg.SetHeader("To", to)
	msg.SetHeader("Subject", subject)
	msg.SetBody("text/html", htmlBody)

	// Для Mailhog логин/пароль пустые — go-mail не будет выполнять AUTH,
	// а STARTTLS применяется только если сервер его предлагает.
	dialer := mail.NewDialer(m.host, m.port, m.user, m.password)

	if err := dialer.DialAndSend(msg); err != nil {
		m.log.Errorf("не удалось отправить письмо %q для %s: %v", subject, to, err)
		return fmt.Errorf("send email: %w", err)
	}

	m.log.Infof("письмо %q отправлено на %s", subject, to)
	return nil
}

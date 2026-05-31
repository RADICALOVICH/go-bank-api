// Package logger настраивает общий экземпляр logrus для всего приложения.
package logger

import (
	"github.com/sirupsen/logrus"
)

// New создаёт настроенный логгер с заданным уровнем.
func New(level string) *logrus.Logger {
	l := logrus.New()
	l.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})

	parsed, err := logrus.ParseLevel(level)
	if err != nil {
		parsed = logrus.InfoLevel
	}
	l.SetLevel(parsed)

	return l
}

// Package cbr — клиент к SOAP-сервису Центрального банка РФ для получения
// ключевой ставки. Используется сервисом кредитов как основа процентной ставки.
package cbr

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"
	"github.com/sirupsen/logrus"
)

const (
	endpoint   = "https://www.cbr.ru/DailyInfoWebServ/DailyInfo.asmx"
	soapAction = "http://web.cbr.ru/KeyRate"
)

// Client получает ключевую ставку ЦБ РФ и добавляет маржу банка.
type Client struct {
	httpClient *http.Client
	margin     float64 // маржа банка в процентных пунктах (по ТЗ, напр. +5)
	log        *logrus.Logger
}

// NewClient создаёт клиента с таймаутом 10с и заданной маржой.
func NewClient(margin float64, log *logrus.Logger) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		margin:     margin,
		log:        log,
	}
}

// GetKeyRate возвращает ключевую ставку ЦБ РФ + маржа банка.
func (c *Client) GetKeyRate() (float64, error) {
	raw, err := c.send(buildSOAPRequest(time.Now()))
	if err != nil {
		return 0, err
	}

	rate, err := parseKeyRate(raw)
	if err != nil {
		return 0, err
	}

	total := rate + c.margin
	c.log.WithFields(logrus.Fields{
		"key_rate": rate, "margin": c.margin, "total": total,
	}).Info("получена ключевая ставка ЦБ РФ")
	return total, nil
}

// buildSOAPRequest формирует SOAP-конверт запроса KeyRate за последние 30 дней.
func buildSOAPRequest(now time.Time) string {
	fromDate := now.AddDate(0, 0, -30).Format("2006-01-02")
	toDate := now.Format("2006-01-02")
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">
  <soap12:Body>
    <KeyRate xmlns="http://web.cbr.ru/">
      <fromDate>%s</fromDate>
      <ToDate>%s</ToDate>
    </KeyRate>
  </soap12:Body>
</soap12:Envelope>`, fromDate, toDate)
}

// send отправляет SOAP-запрос и возвращает сырое тело ответа.
func (c *Client) send(soapRequest string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewBufferString(soapRequest))
	if err != nil {
		return nil, fmt.Errorf("cbr build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	req.Header.Set("SOAPAction", soapAction)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cbr request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("cbr read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cbr unexpected status %d: %s", resp.StatusCode, truncate(body, 200))
	}
	return body, nil
}

// parseKeyRate достаёт из XML самую свежую ставку (по максимальной дате DT).
func parseKeyRate(raw []byte) (float64, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(raw); err != nil {
		return 0, fmt.Errorf("cbr parse xml: %w", err)
	}

	krElements := doc.FindElements("//diffgram/KeyRate/KR")
	if len(krElements) == 0 {
		return 0, errors.New("cbr: данные по ставке не найдены")
	}

	var (
		bestRate float64
		bestDate time.Time
		found    bool
	)
	for _, kr := range krElements {
		rateEl := kr.FindElement("./Rate")
		if rateEl == nil {
			continue
		}
		rate, err := strconv.ParseFloat(strings.TrimSpace(rateEl.Text()), 64)
		if err != nil {
			continue
		}

		// Выбираем запись с самой поздней датой DT (если она есть).
		date := parseDT(kr.FindElement("./DT"))
		if !found || date.After(bestDate) {
			bestRate, bestDate, found = rate, date, true
		}
	}

	if !found {
		return 0, errors.New("cbr: не удалось извлечь ставку")
	}
	return bestRate, nil
}

// parseDT парсит дату вида 2006-01-02T15:04:05(+зона); при неудаче — нулевое время.
func parseDT(el *etree.Element) time.Time {
	if el == nil {
		return time.Time{}
	}
	s := strings.TrimSpace(el.Text())
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func truncate(b []byte, n int) string {
	if len(b) > n {
		return string(b[:n])
	}
	return string(b)
}

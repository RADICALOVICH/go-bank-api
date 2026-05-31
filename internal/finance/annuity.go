// Package finance содержит чистые финансовые расчёты: аннуитетный платёж и
// построение графика платежей. Без БД и внешних вызовов — легко тестируется.
package finance

import "math"

// PaymentItem — одна строка графика платежей.
type PaymentItem struct {
	Number        int     // номер платежа, 1..n
	Amount        float64 // сумма платежа за период
	PrincipalPart float64 // часть, погашающая тело долга
	InterestPart  float64 // часть, идущая на проценты
}

// MonthlyPayment вычисляет аннуитетный (равный) ежемесячный платёж.
//
//	             i · (1 + i)^n
//	платёж = P · ───────────────
//	             (1 + i)^n − 1
//
// где i — месячная ставка (годовая% / 100 / 12), n — срок в месяцах.
func MonthlyPayment(principal, annualRatePct float64, termMonths int) float64 {
	n := float64(termMonths)
	i := monthlyRate(annualRatePct)
	if i == 0 { // беспроцентный кредит — просто делим тело на срок
		return round2(principal / n)
	}
	pow := math.Pow(1+i, n)
	return round2(principal * (i * pow) / (pow - 1))
}

// BuildSchedule строит график на termMonths платежей. Последний платёж
// поглощает накопленную ошибку округления, чтобы тело погасилось ровно в ноль.
func BuildSchedule(principal, annualRatePct float64, termMonths int) []PaymentItem {
	i := monthlyRate(annualRatePct)
	payment := MonthlyPayment(principal, annualRatePct, termMonths)

	items := make([]PaymentItem, 0, termMonths)
	remaining := principal
	for k := 1; k <= termMonths; k++ {
		interest := round2(remaining * i)

		var principalPart, amount float64
		if k < termMonths {
			principalPart = round2(payment - interest)
			amount = round2(principalPart + interest)
		} else {
			// Последний платёж: гасим весь остаток долга.
			principalPart = round2(remaining)
			amount = round2(principalPart + interest)
		}
		remaining = round2(remaining - principalPart)

		items = append(items, PaymentItem{
			Number:        k,
			Amount:        amount,
			PrincipalPart: principalPart,
			InterestPart:  interest,
		})
	}
	return items
}

// monthlyRate переводит годовую ставку в процентах в месячную долю.
func monthlyRate(annualRatePct float64) float64 {
	return annualRatePct / 100 / 12
}

// round2 округляет до двух знаков (копеек).
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

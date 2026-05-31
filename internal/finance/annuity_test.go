package finance

import (
	"math"
	"testing"
)

func TestMonthlyPaymentZeroRate(t *testing.T) {
	// 12000 на 12 мес под 0% = ровно 1000/мес.
	if got := MonthlyPayment(12000, 0, 12); got != 1000 {
		t.Fatalf("ожидали 1000, получили %v", got)
	}
}

func TestMonthlyPaymentKnownExample(t *testing.T) {
	// Классика: 100000 под 12% годовых на 12 мес ≈ 8884.88.
	got := MonthlyPayment(100000, 12, 12)
	if math.Abs(got-8884.88) > 0.01 {
		t.Fatalf("ожидали ≈8884.88, получили %v", got)
	}
}

func TestBuildScheduleSumsToprincipal(t *testing.T) {
	const (
		principal = 100000.0
		rate      = 12.0
		term      = 12
	)
	items := BuildSchedule(principal, rate, term)
	if len(items) != term {
		t.Fatalf("ожидали %d платежей, получили %d", term, len(items))
	}

	var sumPrincipal float64
	for _, it := range items {
		sumPrincipal += it.PrincipalPart
	}
	// Сумма частей тела должна сойтись к телу кредита (с точностью до копеек).
	if math.Abs(sumPrincipal-principal) > 0.01 {
		t.Fatalf("сумма тела %v не сошлась к %v", sumPrincipal, principal)
	}
}

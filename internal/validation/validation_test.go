package validation

import (
	"testing"

	"expense-tracker/internal/models"
)

func TestParseMoney(t *testing.T) {
	ok := map[string]models.Money{
		"250": 25000, "99,9": 9990, "99.90": 9990, "1 234,56": 123456, "0,01": 1,
	}
	for in, want := range ok {
		if got, err := ParseMoney(in); err != nil || got != want {
			t.Errorf("ParseMoney(%q) = %d, %v; нужно %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "0", "0,00", "-5", "abc", "1.234", "1e5", "NaN", "9999999999"} {
		if got, err := ParseMoney(in); err == nil {
			t.Errorf("ParseMoney(%q) = %d, а нужна ошибка", in, got)
		}
	}
}

func TestMoneyString(t *testing.T) {
	for in, want := range map[models.Money]string{5: "0,05", 99999: "999,99", 123456789: "1\u00a0234\u00a0567,89"} {
		if got := in.String(); got != want {
			t.Errorf("Money(%d) = %q, нужно %q", in, got, want)
		}
	}
}

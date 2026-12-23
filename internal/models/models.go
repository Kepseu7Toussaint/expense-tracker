// Package models содержит структуры данных предметной области.
package models

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Money — сумма в копейках. Деньги хранятся целым числом, потому что
// float64 не умеет точно представлять дробные суммы (0.1 + 0.2 != 0.3).
type Money int64

// String форматирует сумму для людей: «1 234,50».
func (m Money) String() string {
	sign := ""
	if m < 0 {
		sign, m = "-", -m
	}
	rub := strconv.FormatInt(int64(m/100), 10)
	var b strings.Builder
	for i, r := range rub {
		if i > 0 && (len(rub)-i)%3 == 0 {
			b.WriteRune('\u00a0') // неразрывный пробел между разрядами
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("%s%s,%02d", sign, b.String(), m%100)
}

// Plain форматирует сумму без разделителя разрядов: «1234,50» (формы и CSV).
func (m Money) Plain() string {
	return strings.ReplaceAll(m.String(), "\u00a0", "")
}

// Rubles возвращает сумму в рублях — только для графиков.
func (m Money) Rubles() float64 { return float64(m) / 100 }

// DateLayout — формат дат в базе, формах и URL. Такие строки
// сравниваются в SQL в правильном хронологическом порядке.
const DateLayout = "2006-01-02"

// User — зарегистрированный пользователь.
type User struct {
	ID           int64
	Email        string
	PasswordHash string
}

// Category — категория трат.
type Category struct {
	ID   int64
	Name string
}

// Expense — одна трата. CategoryName заполняется через JOIN.
type Expense struct {
	ID           int64
	UserID       int64
	CategoryID   int64
	CategoryName string
	Amount       Money
	Description  string
	Date         time.Time
}

// ExpenseFilter — условия выборки. Нулевое значение поля означает «не задано».
type ExpenseFilter struct {
	CategoryID int64
	From       time.Time
	To         time.Time
}

// CategoryTotal — сумма трат по одной категории.
type CategoryTotal struct {
	CategoryID int64
	Category   string
	Total      Money
	Count      int
}

// MonthTotal — сумма трат за месяц (1–12).
type MonthTotal struct {
	Month int
	Total Money
	Count int
}

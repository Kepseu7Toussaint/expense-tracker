// Package validation проверяет ввод пользователя на стороне сервера.
// Проверкам в браузере доверять нельзя: запрос можно отправить и через curl.
package validation

import (
	"errors"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"expense-tracker/internal/models"
)

const (
	maxDescription = 200
	minPassword    = 8
	maxPassword    = 72 // больше 72 байт bcrypt не принимает
)

// Errors — сообщения об ошибках: имя поля → текст.
type Errors map[string]string

// ExpenseForm — значения формы в том виде, в каком их ввёл пользователь.
// При ошибке форма показывается снова с этими же значениями.
type ExpenseForm struct {
	Amount, Description, Date, Category string
}

// NewExpenseForm читает поля из данных формы.
func NewExpenseForm(v url.Values) ExpenseForm {
	return ExpenseForm{
		Amount:      strings.TrimSpace(v.Get("amount")),
		Description: strings.TrimSpace(v.Get("description")),
		Date:        strings.TrimSpace(v.Get("date")),
		Category:    v.Get("category"),
	}
}

// Validate проверяет форму и возвращает готовую трату (без ID и UserID).
func (f ExpenseForm) Validate(categories []models.Category) (models.Expense, Errors) {
	var e models.Expense
	errs := Errors{}
	var err error

	if e.Amount, err = ParseMoney(f.Amount); err != nil {
		errs["amount"] = err.Error()
	}

	e.Description = f.Description
	if f.Description == "" {
		errs["description"] = "Введите описание"
	} else if utf8.RuneCountInString(f.Description) > maxDescription {
		errs["description"] = "Описание не должно быть длиннее 200 символов"
	}

	if f.Date == "" {
		errs["date"] = "Укажите дату"
	} else if e.Date, err = ParseDate(f.Date); err != nil {
		errs["date"] = err.Error()
	}

	if e.CategoryID, err = ParseCategory(f.Category, categories); err != nil {
		errs["category"] = err.Error()
	}
	return e, errs
}

var moneyRe = regexp.MustCompile(`^\d{1,9}([.,]\d{1,2})?$`)

// ParseMoney разбирает «1234,5», «1234.50» или «1 234» в копейки.
func ParseMoney(s string) (models.Money, error) {
	s = strings.NewReplacer(" ", "", "\u00a0", "").Replace(s)
	if s == "" {
		return 0, errors.New("Введите сумму")
	}
	if strings.HasPrefix(s, "-") {
		return 0, errors.New("Сумма должна быть больше нуля")
	}
	if !moneyRe.MatchString(s) {
		return 0, errors.New("Введите число до 999 999 999,99, например 250 или 99,90")
	}
	rub, kop, _ := strings.Cut(strings.Replace(s, ",", ".", 1), ".")
	for len(kop) < 2 {
		kop += "0"
	}
	n, err := strconv.ParseInt(rub+kop, 10, 64)
	if err != nil {
		return 0, errors.New("Введите число")
	}
	if n == 0 {
		return 0, errors.New("Сумма должна быть больше нуля")
	}
	return models.Money(n), nil
}

// ParseDate разбирает дату вида 2026-12-23.
func ParseDate(s string) (time.Time, error) {
	d, err := time.Parse(models.DateLayout, s)
	if err != nil {
		return time.Time{}, errors.New("Неверная дата, нужен формат ГГГГ-ММ-ДД")
	}
	if d.Year() < 2000 || d.Year() > 2100 {
		return time.Time{}, errors.New("Год должен быть от 2000 до 2100")
	}
	return d, nil
}

// ParseCategory проверяет, что категория выбрана и существует.
func ParseCategory(s string, categories []models.Category) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err == nil {
		for _, c := range categories {
			if c.ID == id {
				return id, nil
			}
		}
	}
	return 0, errors.New("Выберите категорию из списка")
}

// ParsePeriod разбирает необязательные даты «от» и «до».
func ParsePeriod(from, to string) (f, t time.Time, errs Errors) {
	errs = Errors{}
	var err error
	if from != "" {
		if f, err = ParseDate(from); err != nil {
			errs["from"] = err.Error()
		}
	}
	if to != "" {
		if t, err = ParseDate(to); err != nil {
			errs["to"] = err.Error()
		}
	}
	if !f.IsZero() && !t.IsZero() && f.After(t) {
		errs["from"] = "Дата «от» должна быть не позже даты «до»"
	}
	return f, t, errs
}

// NormalizeEmail приводит email к единому виду.
func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Registration проверяет данные регистрации.
func Registration(email, password, confirm string) Errors {
	errs := Errors{}
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 {
		errs["email"] = "Введите корректный email"
	}
	switch {
	case utf8.RuneCountInString(password) < minPassword:
		errs["password"] = "Пароль должен быть не короче 8 символов"
	case len(password) > maxPassword:
		errs["password"] = "Пароль слишком длинный (не больше 72 байт)"
	case password != confirm:
		errs["confirm"] = "Пароли не совпадают"
	}
	return errs
}

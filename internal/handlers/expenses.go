package handlers

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"expense-tracker/internal/models"
	"expense-tracker/internal/repository"
	"expense-tracker/internal/validation"
)

type listPage struct {
	Expenses   []models.Expense
	Categories []models.Category
	Total      models.Money
	Category   string // значения фильтров, как их ввёл пользователь
	From, To   string
	Filtered   bool
	Errors     validation.Errors
	ExportURL  string
}

type formPage struct {
	Action     string
	IsEdit     bool
	Form       validation.ExpenseForm
	Categories []models.Category
	Errors     validation.Errors
}

// parseFilter читает фильтры из URL. Ни один параметр не обязателен.
func parseFilter(q url.Values, categories []models.Category) (models.ExpenseFilter, validation.Errors) {
	var f models.ExpenseFilter
	var errs validation.Errors
	f.From, f.To, errs = validation.ParsePeriod(q.Get("from"), q.Get("to"))
	if c := q.Get("category"); c != "" {
		id, err := validation.ParseCategory(c, categories)
		if err != nil {
			errs["category"] = err.Error()
		}
		f.CategoryID = id
	}
	return f, errs
}

func (h *Handler) listExpenses(w http.ResponseWriter, r *http.Request) {
	categories, err := h.categories.GetAll(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	q := r.URL.Query()
	filter, errs := parseFilter(q, categories)
	page := listPage{
		Categories: categories,
		Category:   q.Get("category"), From: q.Get("from"), To: q.Get("to"),
		Errors: errs,
	}
	page.Filtered = page.Category != "" || page.From != "" || page.To != ""

	status := http.StatusOK
	if len(errs) > 0 {
		status = http.StatusBadRequest
	} else {
		page.Expenses, err = h.expenses.GetAll(r.Context(), userFrom(r.Context()).ID, filter)
		if err != nil {
			h.serverError(w, r, err)
			return
		}
		for _, e := range page.Expenses {
			page.Total += e.Amount
		}
		page.ExportURL = exportURL(page)
	}
	h.render(w, r, status, "expenses", "Мои траты", page)
}

// exportURL переносит заданные фильтры в ссылку на CSV.
func exportURL(p listPage) string {
	v := url.Values{}
	for key, val := range map[string]string{"category": p.Category, "from": p.From, "to": p.To} {
		if val != "" {
			v.Set(key, val)
		}
	}
	if len(v) == 0 {
		return "/expenses/export"
	}
	return "/expenses/export?" + v.Encode()
}

func (h *Handler) newExpense(w http.ResponseWriter, r *http.Request) {
	form := validation.ExpenseForm{Date: time.Now().Format(models.DateLayout)}
	h.renderForm(w, r, http.StatusOK, 0, form, nil)
}

func (h *Handler) createExpense(w http.ResponseWriter, r *http.Request) {
	h.saveExpense(w, r, 0)
}

func (h *Handler) editExpense(w http.ResponseWriter, r *http.Request) {
	e, ok := h.expenseFromPath(w, r)
	if !ok {
		return
	}
	h.renderForm(w, r, http.StatusOK, e.ID, validation.ExpenseForm{
		Amount:      e.Amount.Plain(),
		Description: e.Description,
		Date:        e.Date.Format(models.DateLayout),
		Category:    strconv.FormatInt(e.CategoryID, 10),
	}, nil)
}

func (h *Handler) updateExpense(w http.ResponseWriter, r *http.Request) {
	e, ok := h.expenseFromPath(w, r)
	if !ok {
		return
	}
	h.saveExpense(w, r, e.ID)
}

// saveExpense проверяет форму и создаёт (id == 0) или изменяет трату.
// После успеха — redirect: обновление страницы не отправит форму повторно.
func (h *Handler) saveExpense(w http.ResponseWriter, r *http.Request, id int64) {
	if !parseForm(w, r) {
		return
	}
	categories, err := h.categories.GetAll(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	form := validation.NewExpenseForm(r.PostForm)
	e, errs := form.Validate(categories)
	if len(errs) > 0 {
		h.renderForm(w, r, http.StatusUnprocessableEntity, id, form, errs)
		return
	}

	e.ID, e.UserID = id, userFrom(r.Context()).ID
	if id == 0 {
		err = h.expenses.Create(r.Context(), &e)
	} else {
		err = h.expenses.Update(r.Context(), e)
	}
	if err != nil {
		h.repoError(w, r, err)
		return
	}
	http.Redirect(w, r, "/expenses", http.StatusSeeOther)
}

func (h *Handler) renderForm(w http.ResponseWriter, r *http.Request, status int, id int64, form validation.ExpenseForm, errs validation.Errors) {
	categories, err := h.categories.GetAll(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	page := formPage{Action: "/expenses", Form: form, Categories: categories, Errors: errs}
	title := "Новая трата"
	if id != 0 {
		page.Action, page.IsEdit = fmt.Sprintf("/expenses/%d", id), true
		title = "Изменить трату"
	}
	h.render(w, r, status, "expense_form", title, page)
}

// confirmDelete показывает подтверждение: GET-запрос ничего не удаляет.
func (h *Handler) confirmDelete(w http.ResponseWriter, r *http.Request) {
	if e, ok := h.expenseFromPath(w, r); ok {
		h.render(w, r, http.StatusOK, "expense_delete", "Удалить трату", e)
	}
}

func (h *Handler) deleteExpense(w http.ResponseWriter, r *http.Request) {
	e, ok := h.expenseFromPath(w, r)
	if !ok {
		return
	}
	if err := h.expenses.Delete(r.Context(), e.UserID, e.ID); err != nil {
		h.repoError(w, r, err)
		return
	}
	http.Redirect(w, r, "/expenses", http.StatusSeeOther)
}

// expenseFromPath находит трату по {id}. Чужая трата выглядит как несуществующая (404).
func (h *Handler) expenseFromPath(w http.ResponseWriter, r *http.Request) (models.Expense, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		h.notFound(w, r)
		return models.Expense{}, false
	}
	e, err := h.expenses.GetByID(r.Context(), userFrom(r.Context()).ID, id)
	if err != nil {
		h.repoError(w, r, err)
		return models.Expense{}, false
	}
	return e, true
}

func (h *Handler) repoError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, repository.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	h.serverError(w, r, err)
}

// exportCSV отдаёт траты текущего пользователя файлом (с учётом фильтров из URL).
func (h *Handler) exportCSV(w http.ResponseWriter, r *http.Request) {
	categories, err := h.categories.GetAll(r.Context())
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	filter, errs := parseFilter(r.URL.Query(), categories)
	if len(errs) > 0 {
		http.Error(w, "Неверные параметры фильтра", http.StatusBadRequest)
		return
	}
	expenses, err := h.expenses.GetAll(r.Context(), userFrom(r.Context()).ID, filter)
	if err != nil {
		h.serverError(w, r, err)
		return
	}

	// BOM, «;» и запятая в суммах нужны, чтобы русский Excel открыл файл
	// без настройки импорта.
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	cw := csv.NewWriter(&buf)
	cw.Comma = ';'
	cw.Write([]string{"Дата", "Категория", "Описание", "Сумма"})
	for _, e := range expenses {
		cw.Write([]string{e.Date.Format("02.01.2006"), e.CategoryName, csvSafe(e.Description), e.Amount.Plain()})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		h.serverError(w, r, err)
		return
	}

	name := "expenses_" + time.Now().Format(models.DateLayout) + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	buf.WriteTo(w)
}

// csvSafe не даёт Excel выполнить описание вида «=1+1» как формулу.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

package handlers

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"expense-tracker/internal/validation"
)

type statsPageData struct {
	Years []int
	Year  int
}

func (h *Handler) statsPage(w http.ResponseWriter, r *http.Request) {
	years, err := h.expenses.Years(r.Context(), userFrom(r.Context()).ID)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	current := time.Now().Year()
	if !slices.Contains(years, current) {
		years = append(years, current)
		slices.Sort(years)
		slices.Reverse(years)
	}
	h.render(w, r, http.StatusOK, "stats", "Статистика", statsPageData{Years: years, Year: current})
}

type categoryStat struct {
	ID       int64   `json:"id"`
	Category string  `json:"category"`
	Total    float64 `json:"total"`
	Count    int     `json:"count"`
}

// apiByCategory: GET /api/stats/by-category?from=2026-01-01&to=2026-12-31
func (h *Handler) apiByCategory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to, errs := validation.ParsePeriod(q.Get("from"), q.Get("to"))
	if len(errs) > 0 {
		msg := errs["from"]
		if msg == "" {
			msg = errs["to"]
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	totals, err := h.expenses.SumByCategory(r.Context(), userFrom(r.Context()).ID, from, to)
	if err != nil {
		h.apiError(w, r, err)
		return
	}
	items := make([]categoryStat, 0, len(totals)) // пустой список в JSON — [], а не null
	for _, t := range totals {
		items = append(items, categoryStat{t.CategoryID, t.Category, t.Total.Rubles(), t.Count})
	}
	writeJSON(w, http.StatusOK, items)
}

type monthStat struct {
	Month int     `json:"month"`
	Total float64 `json:"total"`
	Count int     `json:"count"`
}

// apiByMonth: GET /api/stats/by-month?year=2026 (по умолчанию — текущий год)
func (h *Handler) apiByMonth(w http.ResponseWriter, r *http.Request) {
	year := time.Now().Year()
	if s := r.URL.Query().Get("year"); s != "" {
		var err error
		if year, err = strconv.Atoi(s); err != nil || year < 2000 || year > 2100 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Год должен быть от 2000 до 2100"})
			return
		}
	}
	totals, err := h.expenses.SumByMonth(r.Context(), userFrom(r.Context()).ID, year)
	if err != nil {
		h.apiError(w, r, err)
		return
	}
	items := make([]monthStat, 0, len(totals))
	for _, t := range totals {
		items = append(items, monthStat{t.Month, t.Total.Rubles(), t.Count})
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) apiError(w http.ResponseWriter, r *http.Request, err error) {
	logError(r, err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "внутренняя ошибка сервера"})
}

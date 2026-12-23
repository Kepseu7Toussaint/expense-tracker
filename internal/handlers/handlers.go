// Package handlers содержит HTTP-обработчики. SQL здесь нет: данные
// читаются и пишутся только через пакет repository.
package handlers

import (
	"database/sql"
	"net/http"

	"expense-tracker/internal/middleware"
	"expense-tracker/internal/repository"
	"expense-tracker/web"
)

const maxFormBytes = 1 << 20 // 1 МБ

// Handler хранит зависимости обработчиков.
type Handler struct {
	expenses   *repository.ExpenseRepository
	categories *repository.CategoryRepository
	users      *repository.UserRepository
	sessions   *repository.SessionRepository
	pages      templates
	secret     []byte
	dummyHash  []byte
	debug      bool
}

// New создаёт обработчики и разбирает шаблоны.
func New(db *sql.DB, secret string, debug bool) (*Handler, error) {
	pages, err := parseTemplates(web.Templates)
	if err != nil {
		return nil, err
	}
	dummy, err := hashPassword("заглушка")
	if err != nil {
		return nil, err
	}
	return &Handler{
		expenses:   repository.NewExpenseRepository(db),
		categories: repository.NewCategoryRepository(db),
		users:      repository.NewUserRepository(db),
		sessions:   repository.NewSessionRepository(db),
		pages:      pages,
		secret:     []byte(secret),
		dummyHash:  dummy,
		debug:      debug,
	}, nil
}

// Routes описывает маршруты и цепочку middleware.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	// Открытые страницы.
	mux.HandleFunc("GET /{$}", h.home)
	mux.HandleFunc("GET /about", h.about)
	mux.HandleFunc("/ping", h.ping) // без метода: обработчик сам возвращает 405
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(web.Static))))

	mux.HandleFunc("GET /register", h.registerForm)
	mux.HandleFunc("POST /register", h.register)
	mux.HandleFunc("GET /login", h.loginForm)
	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /logout", h.logout)

	// Страницы только для вошедших пользователей.
	private := func(pattern string, f http.HandlerFunc) { mux.Handle(pattern, h.requireAuth(f)) }
	private("GET /expenses", h.listExpenses)
	private("POST /expenses", h.createExpense)
	private("GET /expenses/new", h.newExpense)
	private("GET /expenses/export", h.exportCSV)
	private("GET /expenses/{id}/edit", h.editExpense)
	private("POST /expenses/{id}", h.updateExpense)
	private("GET /expenses/{id}/delete", h.confirmDelete)
	private("POST /expenses/{id}/delete", h.deleteExpense)
	private("GET /stats", h.statsPage)

	mux.Handle("GET /api/stats/by-category", h.requireAuthAPI(h.apiByCategory))
	mux.Handle("GET /api/stats/by-month", h.requireAuthAPI(h.apiByMonth))

	if h.debug {
		mux.HandleFunc("GET /debug/panic", func(http.ResponseWriter, *http.Request) {
			panic("искусственная паника для демонстрации recover()")
		})
	}
	mux.HandleFunc("/", h.notFound)

	// Порядок вызова: Logging → CSRF → loadUser → Recover → (requireAuth) → обработчик.
	// Logging снаружи, чтобы в лог попал и ответ 500 после паники.
	// Recover стоит после loadUser, чтобы страница 500 знала, кто вошёл.
	csrf := http.NewCrossOriginProtection() // отклоняет POST с чужих сайтов
	csrf.SetDenyHandler(http.HandlerFunc(h.forbidden))
	var handler http.Handler = middleware.Recover(h.panicPage)(mux)
	handler = h.loadUser(handler)
	handler = csrf.Handler(handler)
	return middleware.Logging(handler)
}

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, "home", "Учёт личных трат", nil)
}

func (h *Handler) about(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, "about", "О проекте", nil)
}

// ping показывает разницу между методами: GET отвечает pong, остальные — 405.
func (h *Handler) ping(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte("pong"))
}

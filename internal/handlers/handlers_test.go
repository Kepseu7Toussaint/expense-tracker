package handlers

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"expense-tracker/internal/repository"
)

// client — «браузер» с собственными cookie; redirect не выполняет сам,
// чтобы тест мог проверить код 303.
type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newServer(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()
	db, err := repository.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(db, "test-secret-test-secret", true)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h.Routes())
	t.Cleanup(func() { srv.Close(); db.Close() })
	return srv, db
}

func newClient(t *testing.T, srv *httptest.Server) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t, srv.URL, &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}}
}

func (c *client) do(req *http.Request, wantStatus int) (string, http.Header) {
	c.t.Helper()
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: статус %d, нужен %d\n%s", req.Method, req.URL, res.StatusCode, wantStatus, body)
	}
	return string(body), res.Header
}

func (c *client) get(path string, status int) (string, http.Header) {
	c.t.Helper()
	req, _ := http.NewRequest("GET", c.base+path, nil)
	return c.do(req, status)
}

func (c *client) post(path string, status int, kv ...string) (string, http.Header) {
	c.t.Helper()
	form := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		form.Set(kv[i], kv[i+1])
	}
	req, _ := http.NewRequest("POST", c.base+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req, status)
}

func (c *client) signUp(email string) {
	c.t.Helper()
	c.post("/register", 303, "email", email, "password", "password1", "confirm", "password1")
	c.post("/login", 303, "email", email, "password", "password1")
}

func (c *client) add(amount, category, description, date string) {
	c.t.Helper()
	c.post("/expenses", 303, "amount", amount, "category", category, "description", description, "date", date)
}

func contains(t *testing.T, body string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(body, s) {
			t.Errorf("нет %q в ответе:\n%s", s, body)
		}
	}
}

func lacks(t *testing.T, body string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(body, s) {
			t.Errorf("лишнее %q в ответе", s)
		}
	}
}

func TestPublicRoutes(t *testing.T) {
	srv, _ := newServer(t)
	c := newClient(t, srv)
	c.get("/", 200)
	c.get("/about", 200)
	if body, _ := c.get("/ping", 200); body != "pong" {
		t.Errorf("/ping = %q", body)
	}
	_, h := c.post("/ping", 405)
	if h.Get("Allow") != "GET" {
		t.Error("нет заголовка Allow")
	}
	c.get("/static/style.css", 200)
	body, _ := c.get("/nope", 404)
	contains(t, body, "Страница не найдена")
}

func TestAuthRequired(t *testing.T) {
	srv, _ := newServer(t)
	c := newClient(t, srv)
	for _, p := range []string{"/expenses", "/expenses/new", "/expenses/1/edit", "/expenses/export", "/stats"} {
		_, h := c.get(p, 303)
		if h.Get("Location") != "/login" {
			t.Errorf("%s → %q", p, h.Get("Location"))
		}
	}
	c.get("/api/stats/by-category", 401)
	c.post("/expenses", 303)
}

func TestRegistrationAndLogin(t *testing.T) {
	srv, db := newServer(t)
	c := newClient(t, srv)
	c.post("/register", 422, "email", "не email", "password", "password1", "confirm", "password1")
	c.post("/register", 422, "email", "a@example.com", "password", "short", "confirm", "short")
	c.post("/register", 422, "email", "a@example.com", "password", "password1", "confirm", "password2")
	c.signUp("A@example.com ")

	var hash string
	if err := db.QueryRow(`SELECT password_hash FROM users WHERE email = 'a@example.com'`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$2a$") {
		t.Errorf("пароль хранится не как bcrypt: %q", hash)
	}

	other := newClient(t, srv)
	body, _ := other.post("/register", 422, "email", "a@example.com", "password", "password1", "confirm", "password1")
	contains(t, body, "уже зарегистрирован")
	other.post("/login", 401, "email", "a@example.com", "password", "wrong-password")
	other.post("/login", 401, "email", "nobody@example.com", "password", "password1")

	c.get("/expenses", 200)
	u, _ := url.Parse(srv.URL)
	saved := c.http.Jar.Cookies(u)
	c.post("/logout", 303)
	c.http.Jar.SetCookies(u, saved) // старая cookie после выхода не действует
	c.get("/expenses", 303)
}

func TestExpiredSession(t *testing.T) {
	srv, db := newServer(t)
	c := newClient(t, srv)
	c.signUp("a@example.com")
	c.get("/expenses", 200)
	if _, err := db.Exec(`UPDATE sessions SET expires_at = 1`); err != nil {
		t.Fatal(err)
	}
	c.get("/expenses", 303)
}

func TestCRUDAndValidation(t *testing.T) {
	srv, _ := newServer(t)
	c := newClient(t, srv)
	c.signUp("a@example.com")
	body, _ := c.get("/expenses", 200)
	contains(t, body, "Здесь пока пусто")

	body, _ = c.post("/expenses", 422, "amount", "-5", "category", "999", "description", "Мой ввод", "date", "2026-02-30")
	contains(t, body, "Сумма должна быть больше нуля", "Выберите категорию", "Неверная дата", `value="Мой ввод"`, `value="-5"`)

	c.add("1234,5", "1", "<script>alert(1)</script>", "2026-03-01")
	body, _ = c.get("/expenses", 200)
	contains(t, body, "1\u00a0234,50", "&lt;script&gt;", "01.03.2026", "<td>Еда</td>")
	lacks(t, body, "<script>alert")

	body, _ = c.get("/expenses/1/edit", 200)
	contains(t, body, `value="1234,50"`)
	c.post("/expenses/1", 422, "amount", "")
	c.post("/expenses/1", 303, "amount", "10", "category", "2", "description", "Метро", "date", "2026-03-02")
	body, _ = c.get("/expenses", 200)
	contains(t, body, "Метро", "<td>Транспорт</td>")

	c.get("/expenses/1/delete", 200)
	c.get("/expenses", 200)
	c.post("/expenses/1/delete", 303)
	c.get("/expenses/1/edit", 404)
	c.get("/expenses/abc/edit", 404)
}

func TestUsersAreIsolated(t *testing.T) {
	srv, _ := newServer(t)
	a, b := newClient(t, srv), newClient(t, srv)
	a.signUp("a@example.com")
	b.signUp("b@example.com")
	a.add("100", "1", "Секрет А", "2026-01-10")
	b.add("7", "1", "Трата Б", "2026-01-10")

	body, _ := b.get("/expenses", 200)
	contains(t, body, "Трата Б")
	lacks(t, body, "Секрет А")
	b.get("/expenses/1/edit", 404)
	b.post("/expenses/1", 404, "amount", "1", "category", "1", "description", "x", "date", "2026-01-01")
	b.post("/expenses/1/delete", 404)
	body, _ = b.get("/expenses/export", 200)
	lacks(t, body, "Секрет А")
	body, _ = b.get("/api/stats/by-category", 200)
	contains(t, body, `"total":7,`)
	body, _ = a.get("/expenses", 200)
	contains(t, body, "Секрет А")
}

func TestFilters(t *testing.T) {
	srv, _ := newServer(t)
	c := newClient(t, srv)
	c.signUp("a@example.com")
	c.add("1", "1", "еда-янв", "2026-01-15")
	c.add("2", "1", "еда-фев", "2026-02-15")
	c.add("3", "2", "авто-фев", "2026-02-20")

	all := []string{"еда-янв", "еда-фев", "авто-фев"}
	for query, want := range map[string][]string{
		"":                               all,
		"?category=&from=&to=":           all,
		"?category=1":                    {"еда-янв", "еда-фев"},
		"?from=2026-02-15":               {"еда-фев", "авто-фев"},
		"?to=2026-02-15":                 {"еда-янв", "еда-фев"},
		"?from=2026-02-01&to=2026-02-28": {"еда-фев", "авто-фев"},
		"?category=1&from=2026-02-01":    {"еда-фев"},
		"?category=3":                    {},
	} {
		for _, path := range []string{"/expenses", "/expenses/export"} {
			body, _ := c.get(path+query, 200)
			contains(t, body, want...)
			for _, s := range all {
				if strings.Contains(body, s) != strings.Contains(strings.Join(want, " "), s) {
					t.Errorf("%s%s: неверный результат для %q", path, query, s)
				}
			}
		}
	}
	c.get("/expenses?category=1%20OR%201=1", 400)
	c.get("/expenses?from=2026-03-01&to=2026-01-01", 400)
}

func TestStatsAndExport(t *testing.T) {
	srv, _ := newServer(t)
	c := newClient(t, srv)
	c.signUp("a@example.com")
	if body, _ := c.get("/api/stats/by-category", 200); body != "[]" {
		t.Errorf("пустая статистика = %s", body)
	}
	c.add("10,10", "1", "=1+1", "2026-01-31")
	c.add("20,20", "1", "Обед; \"кафе\"", "2026-12-31")
	c.add("5", "2", "Метро", "2025-12-31")

	body, h := c.get("/api/stats/by-category?from=2026-01-01&to=2026-12-31", 200)
	if h.Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q", h.Get("Content-Type"))
	}
	var cats []categoryStat
	if err := json.Unmarshal([]byte(body), &cats); err != nil {
		t.Fatal(err)
	}
	if len(cats) != 1 || cats[0].Total != 30.3 || cats[0].Count != 2 {
		t.Errorf("по категориям: %+v", cats)
	}

	body, _ = c.get("/api/stats/by-month?year=2026", 200)
	var months []monthStat
	if err := json.Unmarshal([]byte(body), &months); err != nil {
		t.Fatal(err)
	}
	if len(months) != 12 || months[0].Total != 10.1 || months[5].Total != 0 || months[11].Total != 20.2 {
		t.Errorf("по месяцам: %+v", months)
	}
	c.get("/api/stats/by-month?year=abc", 400)
	c.get("/api/stats/by-category?from=xx", 400)

	body, h = c.get("/expenses/export", 200)
	contains(t, h.Get("Content-Disposition"), "attachment", ".csv")
	contains(t, body, "\ufeffДата;Категория;Описание;Сумма\n", "31.01.2026;Еда;'=1+1;10,10\n", `"Обед; ""кафе"""`)
}

func TestPanicDoesNotStopServer(t *testing.T) {
	srv, _ := newServer(t)
	c := newClient(t, srv)
	body, _ := c.get("/debug/panic", 500)
	contains(t, body, "Что-то сломалось")
	c.get("/ping", 200)
}

func TestCrossSitePostRejected(t *testing.T) {
	srv, _ := newServer(t)
	c := newClient(t, srv)
	c.signUp("a@example.com")
	req, _ := http.NewRequest("POST", srv.URL+"/logout", nil)
	req.Header.Set("Origin", "https://evil.example")
	c.do(req, 403)
	c.get("/expenses", 200)
}

func TestReopenExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "папка с пробелом", "a.db")
	for range 2 { // второй запуск не должен повторять миграции
		db, err := repository.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&n); err != nil || n != 8 {
			t.Errorf("категорий %d, ошибка %v", n, err)
		}
		db.Close()
	}
}

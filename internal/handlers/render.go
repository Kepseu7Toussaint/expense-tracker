package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"expense-tracker/internal/models"
)

type templates map[string]*template.Template

// parseTemplates собирает каждую страницу вместе с общим layout.html.
func parseTemplates(fsys fs.FS) (templates, error) {
	funcs := template.FuncMap{
		"date": func(t time.Time) string { return t.Format("02.01.2006") },
	}
	files, err := fs.Glob(fsys, "*.html")
	if err != nil {
		return nil, err
	}
	pages := templates{}
	for _, f := range files {
		if f == "layout.html" {
			continue
		}
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(fsys, "layout.html", f)
		if err != nil {
			return nil, fmt.Errorf("шаблон %s: %w", f, err)
		}
		pages[strings.TrimSuffix(path.Base(f), ".html")] = t
	}
	return pages, nil
}

// pageData доступна в каждом шаблоне; данные конкретной страницы лежат в Data.
type pageData struct {
	Title string
	Page  string
	User  *models.User
	Data  any
}

// render сначала готовит страницу в буфере: если в шаблоне ошибка,
// клиент получит чистый ответ 500, а не обрывок страницы.
func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, page, title string, data any) {
	var buf bytes.Buffer
	pd := pageData{Title: title, Page: page, User: userFrom(r.Context()), Data: data}
	if err := h.pages[page].Execute(&buf, pd); err != nil {
		log.Printf("шаблон %s: %v", page, err)
		http.Error(w, "Внутренняя ошибка сервера", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if pd.User != nil {
		w.Header().Set("Cache-Control", "no-store") // личные данные не кэшируются
	}
	w.WriteHeader(status)
	buf.WriteTo(w)
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusNotFound, "404", "Страница не найдена", nil)
}

func (h *Handler) panicPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusInternalServerError, "500", "Ошибка сервера", nil)
}

// serverError пишет подробности в лог, а пользователю показывает общую страницу 500.
func (h *Handler) serverError(w http.ResponseWriter, r *http.Request, err error) {
	logError(r, err)
	h.panicPage(w, r)
}

func logError(r *http.Request, err error) {
	log.Printf("ОШИБКА %s %q: %v", r.Method, r.URL.Path, err)
}

func (h *Handler) forbidden(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "Запрос с другого сайта отклонён", http.StatusForbidden)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		log.Printf("JSON: %v", err)
		http.Error(w, "Внутренняя ошибка сервера", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(body)
}

// parseForm разбирает форму, ограничивая её размер. При ошибке отвечает сам.
func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму", http.StatusBadRequest)
		return false
	}
	return true
}

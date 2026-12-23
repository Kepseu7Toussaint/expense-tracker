package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"expense-tracker/internal/models"
	"expense-tracker/internal/repository"
	"expense-tracker/internal/validation"
)

const (
	sessionCookie = "session"
	sessionTTL    = 7 * 24 * time.Hour
)

// ctxKey — собственный тип ключа, чтобы не пересечься с ключами других пакетов.
type ctxKey struct{}

// userFrom достаёт из контекста пользователя, которого положил loadUser.
func userFrom(ctx context.Context) *models.User {
	u, _ := ctx.Value(ctxKey{}).(*models.User)
	return u
}

// loadUser по cookie находит сессию и кладёт пользователя в контекст запроса.
func (h *Handler) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil || strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		u, err := h.sessions.GetUser(r.Context(), h.sessionID(c.Value))
		if errors.Is(err, repository.ErrNotFound) { // сессии нет или она истекла
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			h.serverError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &u)))
	})
}

// requireAuth пропускает только вошедших, остальных отправляет на страницу входа.
func (h *Handler) requireAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r.Context()) == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	})
}

// requireAuthAPI — то же для API: вместо перенаправления отвечает 401 в JSON.
func (h *Handler) requireAuthAPI(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r.Context()) == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "требуется вход"})
			return
		}
		next(w, r)
	})
}

// sessionID вычисляет ключ сессии в базе из токена в cookie. В базе лежит
// только HMAC, поэтому копия базы не позволяет войти под чужим именем.
func (h *Handler) sessionID(token string) string {
	mac := hmac.New(sha256.New, h.secret)
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

func hashPassword(p string) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
}

type authPage struct {
	Email      string
	Errors     validation.Errors
	Registered bool
}

func (h *Handler) registerForm(w http.ResponseWriter, r *http.Request) {
	if userFrom(r.Context()) != nil {
		http.Redirect(w, r, "/expenses", http.StatusSeeOther)
		return
	}
	h.render(w, r, http.StatusOK, "register", "Регистрация", authPage{})
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	email := validation.NormalizeEmail(r.PostFormValue("email"))
	password := r.PostFormValue("password")

	errs := validation.Registration(email, password, r.PostFormValue("confirm"))
	if len(errs) == 0 {
		hash, err := hashPassword(password)
		if err != nil {
			h.serverError(w, r, err)
			return
		}
		err = h.users.Create(r.Context(), email, string(hash))
		if errors.Is(err, repository.ErrEmailTaken) {
			errs["email"] = "Этот email уже зарегистрирован"
		} else if err != nil {
			h.serverError(w, r, err)
			return
		}
	}
	if len(errs) > 0 {
		h.render(w, r, http.StatusUnprocessableEntity, "register", "Регистрация", authPage{Email: email, Errors: errs})
		return
	}
	http.Redirect(w, r, "/login?registered=1", http.StatusSeeOther)
}

func (h *Handler) loginForm(w http.ResponseWriter, r *http.Request) {
	if userFrom(r.Context()) != nil {
		http.Redirect(w, r, "/expenses", http.StatusSeeOther)
		return
	}
	h.render(w, r, http.StatusOK, "login", "Вход", authPage{Registered: r.URL.Query().Has("registered")})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	email := validation.NormalizeEmail(r.PostFormValue("email"))

	u, err := h.users.GetByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		h.serverError(w, r, err)
		return
	}
	// Для неизвестного email сравниваем с заглушкой: время ответа
	// не должно подсказывать, есть ли такой пользователь.
	hash := h.dummyHash
	found := err == nil
	if found {
		hash = []byte(u.PasswordHash)
	}
	match := bcrypt.CompareHashAndPassword(hash, []byte(r.PostFormValue("password"))) == nil
	if !found || !match {
		h.render(w, r, http.StatusUnauthorized, "login", "Вход", authPage{
			Email: email, Errors: validation.Errors{"form": "Неверный email или пароль"},
		})
		return
	}

	token := rand.Text() // не менее 128 бит случайности
	expires := time.Now().Add(sessionTTL)
	if err := h.sessions.Create(r.Context(), h.sessionID(token), u.ID, expires); err != nil {
		h.serverError(w, r, err)
		return
	}
	setSessionCookie(w, r, token, expires)
	http.Redirect(w, r, "/expenses", http.StatusSeeOther)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := h.sessions.Delete(r.Context(), h.sessionID(c.Value)); err != nil {
			h.serverError(w, r, err)
			return
		}
	}
	setSessionCookie(w, r, "", time.Unix(1, 0)) // дата в прошлом удаляет cookie
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,         // недоступна из JavaScript
		Secure:   r.TLS != nil, // по HTTPS — только по HTTPS
		SameSite: http.SameSiteLaxMode,
	})
}

// Package middleware содержит обёртки, общие для всех маршрутов.
package middleware

import (
	"log"
	"net/http"
	"runtime/debug"
	"time"
)

// statusRecorder запоминает код ответа: сам ResponseWriter его не отдаёт.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK // так же поступает net/http
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap даёт http.ResponseController доступ к исходному ResponseWriter.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Logging записывает метод, путь, статус и время выполнения каждого запроса.
// Параметры URL не пишутся, чтобы личные данные не попадали в лог.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			log.Printf("%s %q %d %s", r.Method, r.URL.Path, status, time.Since(start).Round(time.Microsecond))
		}()
		next.ServeHTTP(rec, r)
	})
}

// Recover перехватывает панику в обработчике, пишет стек в лог и отдаёт
// ответ через onPanic. Остальные запросы продолжают обслуживаться.
func Recover(onPanic http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if v == http.ErrAbortHandler { // штатный способ оборвать ответ
					panic(v)
				}
				log.Printf("ПАНИКА %s %q: %v\n%s", r.Method, r.URL.Path, v, debug.Stack())
				onPanic(w, r)
			}()
			next.ServeHTTP(w, r)
		})
	}
}

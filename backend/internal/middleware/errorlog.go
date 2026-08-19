package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// errorBodyCap — лимит буферизации тела ответа для разбора поля error.
// Достаточно для текста ошибки; файловые/стримные ответы просто не буферизуются.
const errorBodyCap = 8 << 10

// statusRecorder обёртывает gin.ResponseWriter, фиксируя итоговый код ответа
// и сохраняя (до капа) тело для последующего извлечения текста ошибки.
type statusRecorder struct {
	gin.ResponseWriter
	status int
	body   []byte
}

func newStatusRecorder(w gin.ResponseWriter) *statusRecorder {
	return &statusRecorder{ResponseWriter: w, status: w.Status()}
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.capture(b)
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) WriteString(s string) (int, error) {
	r.capture([]byte(s))
	return r.ResponseWriter.WriteString(s)
}

// capture копит тело до errorBodyCap (не более).
func (r *statusRecorder) capture(b []byte) {
	need := errorBodyCap - len(r.body)
	if need <= 0 || len(b) == 0 {
		return
	}
	if len(b) > need {
		b = b[:need]
	}
	r.body = append(r.body, b...)
}

// errorFromBody извлекает поле "error" из JSON-тела ответа.
func errorFromBody(body []byte) string {
	var payload struct {
		Error string `json:"error"`
	}
	if len(body) == 0 {
		return ""
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload.Error)
}

// ErrorLogger логирует ошибочные ответы HTTP-запросов в runtime-журнал:
//   - 5xx — slog.Error (виден при дефолтном уровне "error", содержащие текст
//     ошибки из тела ответа);
//   - 4xx — slog.Warn (не шумит при уровне "error", появляется на "warn"+).
//
// Запросы к /health пропускаются: при недоступной БД он отвечает 503 и не
// должен засорять журнал.
func ErrorLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Не логируем health-check (503 при недоступной БД — ожидаемое поведение).
		if strings.HasPrefix(c.Request.URL.Path, "/health") {
			c.Next()
			return
		}

		rec := newStatusRecorder(c.Writer)
		c.Writer = rec
		c.Next()

		status := rec.status
		if status < 400 {
			return
		}

		attrs := []any{
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.Int("status", status),
			slog.String("client_ip", c.ClientIP()),
			slog.String("user_agent", c.Request.UserAgent()),
		}
		if uid := UserID(c); uid != "" {
			attrs = append(attrs, slog.String("user_id", uid))
		}
		if eid := EnterpriseID(c); eid != "" {
			attrs = append(attrs, slog.String("enterprise_id", eid))
		}
		if msg := errorFromBody(rec.body); msg != "" {
			attrs = append(attrs, slog.String("error", msg))
		}

		if status >= http.StatusInternalServerError {
			slog.Error("http request error", attrs...)
		} else {
			slog.Warn("http request warning", attrs...)
		}
	}
}

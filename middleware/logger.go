package middleware

import (
	"io"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/logger"
)

// Logger writes one line per request to out. Fiber's logger runs the error handler first,
// so a failed request is logged with the status the client received.
func Logger(out io.Writer) fiber.Handler {
	return logger.New(logger.Config{
		Format:     "${time} ${requestid} ${method} ${path} -> ${status} (${latency})\n",
		TimeFormat: "2006/01/02 15:04:05",
		Stream:     out,
	})
}

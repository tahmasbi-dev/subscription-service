package httpx

import (
	"github.com/gofiber/fiber/v3"
)

// Success sends a standardized success response.
func Success(c fiber.Ctx, status int, data interface{}) error {
	return c.Status(status).JSON(StandardResponse{
		Status: "success",
		Data:   data,
	})
}

// Error sends a standardized error response.
func Error(c fiber.Ctx, status int, code string, message string) error {
	return c.Status(status).JSON(ErrorResponse{
		Status:  "error",
		Code:    code,
		Message: message,
	})
}

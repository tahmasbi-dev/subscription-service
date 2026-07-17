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

// NoContent sends a 204 No Content response.
func NoContent(c fiber.Ctx) error {
	return c.SendStatus(fiber.StatusNoContent)
}

// Created sends a 201 Created response with the resource location header.
func Created(c fiber.Ctx, location string, data interface{}) error {
	c.Set("Location", location)
	return Success(c, fiber.StatusCreated, data)
}

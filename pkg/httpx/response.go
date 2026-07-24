package httpx

// StandardResponse is the wrapper for all successful API responses.
type StandardResponse struct {
	Status string      `json:"status"` // "success"
	Data   interface{} `json:"data,omitempty"`
}

// ErrorResponse is the wrapper for all API error responses.
type ErrorResponse struct {
	status  int    `json:"-"`       // internal, not serialized
	Status  string `json:"status"`  // always "error"
	Code    string `json:"code"`    // e.g., "PLAN_TITLE_EMPTY"
	Message string `json:"message"` // Human-readable message
}

// Error implements the error interface.
func (e *ErrorResponse) Error() string {
	return e.Message
}

// GetStatus implements huma.StatusError.
func (e *ErrorResponse) GetStatus() int {
	return e.status
}

// NewErrorResponse creates a new ErrorResponse with the given status, code, and message.
func NewErrorResponse(status int, code, message string) *ErrorResponse {
	return &ErrorResponse{
		status:  status,
		Status:  "error",
		Code:    code,
		Message: message,
	}
}

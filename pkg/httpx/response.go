package httpx

// StandardResponse is the wrapper for all successful API responses.
type StandardResponse struct {
	Status string      `json:"status"` // "success"
	Data   interface{} `json:"data,omitempty"`
}

// ErrorResponse is the wrapper for all API error responses.
type ErrorResponse struct {
	Status  string `json:"status"`  // "error"
	Code    string `json:"code"`    // e.g., "PLAN_TITLE_EMPTY"
	Message string `json:"message"` // Human-readable message
}

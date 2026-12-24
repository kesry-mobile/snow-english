package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Error codes defined by docs/api.md.
const (
	codeBadRequest             = "BAD_REQUEST"
	codeUnauthorized           = "UNAUTHORIZED"
	codeInvalidCredentials     = "INVALID_CREDENTIALS"
	codeForbidden              = "FORBIDDEN"
	codeNotFound               = "NOT_FOUND"
	codeUsernameTaken          = "USERNAME_TAKEN"
	codeRateLimited            = "RATE_LIMITED"
	codeInternal               = "INTERNAL"
	codeAccountPending         = "ACCOUNT_PENDING"
	codeAccountDisabled        = "ACCOUNT_DISABLED"
	codeRegistrationClosed     = "REGISTRATION_CLOSED"
	codeLastAdmin              = "LAST_ADMIN"
	codeSelfForbidden          = "SELF_FORBIDDEN"
	codeConflict               = "CONFLICT"
	codeInvalidCurrentPassword = "INVALID_CURRENT_PASSWORD"
)

type errorEnvelope struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeJSON writes v as a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// writeError writes the standard error envelope {"error":{"code","message"}}.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: errorDetail{Code: code, Message: message}})
}

// decodeJSON decodes the request body into dst. A nil return means the body
// was valid JSON.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

// isBodyTooLarge reports whether err was caused by the MaxBytesReader limit.
func isBodyTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

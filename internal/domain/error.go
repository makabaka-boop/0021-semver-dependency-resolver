// Package domain defines domain entities, value objects and domain errors.
package domain

// ErrorCode enumerates domain-level error codes.
type ErrorCode string

const (
	ErrInvalidManifest      ErrorCode = "invalid_manifest"
	ErrInvalidSemver        ErrorCode = "invalid_semver"
	ErrInvalidPackageName   ErrorCode = "invalid_package_name"
	ErrInvalidConstraint    ErrorCode = "invalid_constraint"
	ErrPackageNotFound      ErrorCode = "package_not_found"
	ErrVersionMissing       ErrorCode = "version_missing"
	ErrRangeUnsatisfiable   ErrorCode = "range_unsatisfiable"
	ErrCircularDependency   ErrorCode = "circular_dependency"
	ErrConflictUnresolvable ErrorCode = "conflict_unresolvable"
)

// Error is a domain error carrying a stable code, human message and details.
type Error struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
	Details any       `json:"details,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// NewError builds a domain error.
func NewError(code ErrorCode, msg string, details any) *Error {
	return &Error{Code: code, Message: msg, Details: details}
}

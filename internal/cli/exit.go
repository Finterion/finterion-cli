package cli

import "fmt"

// Exit codes follow sysexits(3).
const (
	ExitOK              = 0
	ExitUsage           = 64
	ExitDataErr         = 65
	ExitUnavailable     = 69
	ExitTempFail        = 75
	ExitNoPerm          = 77
	ExitSoftware        = 70
)

// ExitError carries a sysexits-style exit code alongside an error message.
type ExitError struct {
	Code int
	Msg  string
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err != nil {
		if e.Msg != "" {
			return fmt.Sprintf("%s: %v", e.Msg, e.Err)
		}
		return e.Err.Error()
	}
	return e.Msg
}

func (e *ExitError) Unwrap() error { return e.Err }

// Exitf builds an ExitError with a formatted message.
func Exitf(code int, format string, args ...any) *ExitError {
	return &ExitError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// ExitWrap wraps an error with an exit code and context message.
func ExitWrap(code int, err error, format string, args ...any) *ExitError {
	return &ExitError{Code: code, Msg: fmt.Sprintf(format, args...), Err: err}
}

package compiler

import "fmt"

// Severity classifies a compiler diagnostic.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Diagnostic represents a structured NN-E* or NN-W* compiler message.
type Diagnostic struct {
	Code     string
	Severity Severity
	File     string
	Line     int
	Message  string
}

func (d Diagnostic) String() string {
	loc := d.File
	if d.Line > 0 {
		loc = fmt.Sprintf("%s:%d", d.File, d.Line)
	}
	return fmt.Sprintf("[%s] %s (%s): %s", d.Severity, d.Code, loc, d.Message)
}

func diagError(code, file string, line int, format string, args ...any) Diagnostic {
	return Diagnostic{
		Code:     code,
		Severity: SeverityError,
		File:     file,
		Line:     line,
		Message:  fmt.Sprintf(format, args...),
	}
}

func diagWarn(code, file string, line int, format string, args ...any) Diagnostic {
	return Diagnostic{
		Code:     code,
		Severity: SeverityWarning,
		File:     file,
		Line:     line,
		Message:  fmt.Sprintf(format, args...),
	}
}

package nccerr

import (
	"fmt"
	"os"
	"runtime/debug"
	"strings"
)

// Codes uniquely identify internal product errors across the 4 compiler layers.
const (
	CodeUnderstand  = "NAT-INT-1001" // Understanding layer (parsing / graph analysis)
	CodeTransform   = "NAT-INT-2001" // Transformer layer (AST -> native IR/code)
	CodeConstruct   = "NAT-INT-3001" // Construction layer (staging / layout / HTML)
	CodeBundle      = "NAT-INT-4001" // Bundling layer (esbuild / Vercel v3 config)
	CodePanic       = "NAT-INT-9001" // Unexpected internal panic
)

// InternalError represents a bug or unexpected failure inside ncc itself
// (as opposed to invalid user source code).
type InternalError struct {
	Code    string
	Layer   string
	Context string
	Cause   error
}

func (e *InternalError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n[%s] Internal compiler error in %s layer\n", e.Code, e.Layer)
	if e.Context != "" {
		fmt.Fprintf(&b, "  Context : %s\n", e.Context)
	}
	if e.Cause != nil {
		fmt.Fprintf(&b, "  Details : %v\n", e.Cause)
	}
	b.WriteString("  This is a product issue in nat (Native Next), not a problem with your app.\n")
	b.WriteString("  Please report it with the error code above so we can fix it.\n")
	return b.String()
}

func (e *InternalError) Unwrap() error {
	return e.Cause
}

// Wrap wraps an unexpected error from a compiler layer into a structured InternalError.
func Wrap(code, layer, context string, err error) *InternalError {
	if err == nil {
		return nil
	}
	if existing, ok := err.(*InternalError); ok {
		return existing
	}
	return &InternalError{
		Code:    code,
		Layer:   layer,
		Context: context,
		Cause:   err,
	}
}

// FromPanic converts an unexpected recovered panic value into NAT-INT-9001.
func FromPanic(recovered any) *InternalError {
	if os.Getenv("NAT_VERBOSE") == "1" || os.Getenv("NCC_VERBOSE") == "1" {
		fmt.Fprintf(os.Stderr, "\n[NAT-INT-9001 stack]\n%s\n", debug.Stack())
	}
	return &InternalError{
		Code:    CodePanic,
		Layer:   "runtime",
		Context: "unexpected panic",
		Cause:   fmt.Errorf("%v", recovered),
	}
}

package nccerr

import (
	"errors"
	"strings"
	"testing"
)

func TestInternalErrorFormatting(t *testing.T) {
	err := Wrap(CodeTransform, "transform", "Counter.tsx", errors.New("unexpected nil node"))
	msg := err.Error()
	if !strings.Contains(msg, CodeTransform) {
		t.Errorf("expected code %s in message:\n%s", CodeTransform, msg)
	}
	if !strings.Contains(msg, "product issue") || !strings.Contains(msg, "report") {
		t.Errorf("expected user-facing product issue + report guidance:\n%s", msg)
	}

	pe := FromPanic("slice bounds out of range")
	if pe.Code != CodePanic || !strings.Contains(pe.Error(), "report") {
		t.Errorf("unexpected panic error:\n%s", pe.Error())
	}
}

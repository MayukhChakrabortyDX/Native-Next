package vercel

import (
	"strings"
	"testing"
)

func TestStreamingSSRChunks(t *testing.T) {
	ph := FormatStreamPlaceholder(0, "<p>Loading...</p>")
	if !strings.Contains(ph, `id="nn-s-0"`) {
		t.Errorf("unexpected placeholder: %s", ph)
	}
	chunk := FormatStreamChunk(0, "<section>Ready</section>")
	if !strings.Contains(chunk, `<template id="nn-p-0">`) || !strings.Contains(chunk, `__nn.swap("nn-s-0","nn-p-0")`) {
		t.Errorf("unexpected stream chunk: %s", chunk)
	}
}

package vercel

import "fmt"

// FormatStreamChunk produces an out-of-order streaming SSR HTML chunk that swaps
// a placeholder slot (`id="sid"`) with resolved HTML using the native `<template>`
// element and `window.__nn.swap(sid, tid)`. Zero framework streaming runtime needed.
func FormatStreamChunk(slotIndex int, resolvedHTML string) string {
	return fmt.Sprintf(
		`<template id="nn-p-%d">%s</template><script>__nn.swap("nn-s-%d","nn-p-%d")</script>`,
		slotIndex, resolvedHTML, slotIndex, slotIndex,
	)
}

// FormatStreamPlaceholder emits the initial loading fallback slot for streaming SSR.
func FormatStreamPlaceholder(slotIndex int, fallbackHTML string) string {
	return fmt.Sprintf(`<div id="nn-s-%d">%s</div>`, slotIndex, fallbackHTML)
}

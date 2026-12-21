// Package bundle is the isolated Layer 4 Go module.
// Contract: adapter.ConstructOutput -> adapter.BundleOutput.
// It has ZERO dependency on understand, transform, or construct modules.
package bundle

import (
	"fmt"

	"github.com/mayukh/native-next/pkg/adapter"
)

// Runner is the stateless function backing the Bundling adapter.
type Runner func(adapter.ConstructOutput) (adapter.BundleOutput, error)

// Adapter implements adapter.Adapter[adapter.ConstructOutput, adapter.BundleOutput].
type Adapter struct {
	run Runner
}

// New constructs a stateless Bundling layer adapter.
func New(run Runner) adapter.Adapter[adapter.ConstructOutput, adapter.BundleOutput] {
	return &Adapter{run: run}
}

func (a *Adapter) Name() string { return "bundle" }

func (a *Adapter) Run(in adapter.ConstructOutput) (adapter.BundleOutput, error) {
	if in.EntryPath == "" {
		return adapter.BundleOutput{}, fmt.Errorf("bundle adapter: empty EntryPath in ConstructOutput")
	}
	if a.run == nil {
		return adapter.BundleOutput{}, fmt.Errorf("bundle adapter: nil runner")
	}
	return a.run(in)
}

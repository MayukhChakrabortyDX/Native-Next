// Package understand is the isolated Layer 1 Go module.
// Contract: adapter.ProjectInput -> adapter.UnderstandingOutput.
// It has ZERO dependency on transform, construct, or bundle modules.
package understand

import (
	"fmt"

	"github.com/mayukh/native-next/pkg/adapter"
)

// Runner is the stateless function backing the Understanding adapter.
type Runner func(adapter.ProjectInput) (adapter.UnderstandingOutput, error)

// Adapter implements adapter.Adapter[adapter.ProjectInput, adapter.UnderstandingOutput].
type Adapter struct {
	run Runner
}

// New constructs a stateless Understanding layer adapter.
func New(run Runner) adapter.Adapter[adapter.ProjectInput, adapter.UnderstandingOutput] {
	return &Adapter{run: run}
}

func (a *Adapter) Name() string { return "understand" }

func (a *Adapter) Run(in adapter.ProjectInput) (adapter.UnderstandingOutput, error) {
	if in.ProjectDir == "" {
		return adapter.UnderstandingOutput{}, fmt.Errorf("understand adapter: empty ProjectDir")
	}
	if a.run == nil {
		return adapter.UnderstandingOutput{}, fmt.Errorf("understand adapter: nil runner")
	}
	return a.run(in)
}

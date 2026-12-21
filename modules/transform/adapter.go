// Package transform is the isolated Layer 2 Go module.
// Contract: adapter.UnderstandingOutput -> adapter.TransformOutput.
// It has ZERO dependency on understand, construct, or bundle modules.
package transform

import (
	"fmt"

	"github.com/mayukh/native-next/pkg/adapter"
)

// Runner is the stateless function backing the Transformer adapter.
type Runner func(adapter.UnderstandingOutput) (adapter.TransformOutput, error)

// Adapter implements adapter.Adapter[adapter.UnderstandingOutput, adapter.TransformOutput].
type Adapter struct {
	run Runner
}

// New constructs a stateless Transformer layer adapter.
func New(run Runner) adapter.Adapter[adapter.UnderstandingOutput, adapter.TransformOutput] {
	return &Adapter{run: run}
}

func (a *Adapter) Name() string { return "transform" }

func (a *Adapter) Run(in adapter.UnderstandingOutput) (adapter.TransformOutput, error) {
	if in.ProjectDir == "" {
		return adapter.TransformOutput{}, fmt.Errorf("transform adapter: empty ProjectDir in UnderstandingOutput")
	}
	if a.run == nil {
		return adapter.TransformOutput{}, fmt.Errorf("transform adapter: nil runner")
	}
	return a.run(in)
}

// Package construct is the isolated Layer 3 Go module.
// Contract: adapter.TransformOutput -> adapter.ConstructOutput.
// It has ZERO dependency on understand, transform, or bundle modules.
package construct

import (
	"fmt"

	"github.com/mayukh/native-next/pkg/adapter"
)

// Runner is the stateless function backing the Construction adapter.
type Runner func(adapter.TransformOutput) (adapter.ConstructOutput, error)

// Adapter implements adapter.Adapter[adapter.TransformOutput, adapter.ConstructOutput].
type Adapter struct {
	run Runner
}

// New constructs a stateless Construction layer adapter.
func New(run Runner) adapter.Adapter[adapter.TransformOutput, adapter.ConstructOutput] {
	return &Adapter{run: run}
}

func (a *Adapter) Name() string { return "construct" }

func (a *Adapter) Run(in adapter.TransformOutput) (adapter.ConstructOutput, error) {
	if in.ProjectDir == "" {
		return adapter.ConstructOutput{}, fmt.Errorf("construct adapter: empty ProjectDir in TransformOutput")
	}
	if a.run == nil {
		return adapter.ConstructOutput{}, fmt.Errorf("construct adapter: nil runner")
	}
	return a.run(in)
}

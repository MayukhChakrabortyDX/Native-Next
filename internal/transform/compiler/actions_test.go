package compiler

import (
	"strings"
	"testing"
)

func TestExtractServerActions(t *testing.T) {
	src := `"use server";

export async function createTask(title: string) {
  return { id: 1, title };
}

export async function deleteTask(id: number) {
  return { ok: true, id };
}
`
	acts, stub, ok := ExtractServerActions("act_demo", "actions.ts", src)
	if !ok {
		t.Fatal("expected ExtractServerActions to recognize 'use server' module")
	}
	if len(acts) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(acts))
	}
	if !strings.Contains(stub, "/_nn_action/act_demo_createTask") || !strings.Contains(stub, "/_nn_action/act_demo_deleteTask") {
		t.Errorf("missing RPC endpoint in stub:\n%s", stub)
	}
	if strings.Contains(stub, "return { id: 1") {
		t.Errorf("server implementation leaked into client stub:\n%s", stub)
	}
}

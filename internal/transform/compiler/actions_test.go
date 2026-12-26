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

func TestExtractInlineServerActions(t *testing.T) {
	src := `export default async function ItemPage({ itemId }: { itemId: string }) {
  const tenant = "acme";
  async function deleteItem(formData: FormData) {
    "use server";
    return { deleted: itemId, tenant, note: formData.get("note") };
  }
  return deleteItem;
}
`
	acts, rewritten, ok := ExtractInlineServerActions("act_item", "page.tsx", src)
	if !ok {
		t.Fatal("expected ExtractInlineServerActions to detect inline 'use server' function")
	}
	if len(acts) != 1 {
		t.Fatalf("expected 1 inline action, got %d", len(acts))
	}
	if len(acts[0].BoundVars) != 2 || acts[0].BoundVars[0] != "itemId" || acts[0].BoundVars[1] != "tenant" {
		t.Fatalf("expected bound vars [itemId tenant], got %v", acts[0].BoundVars)
	}
	if !strings.Contains(rewritten, `__nnServerAction("act_item___nn_inline_1_deleteItem", [itemId, tenant], __nn_inline_1_deleteItem)`) {
		t.Errorf("missing __nnServerAction binding in rewritten output:\n%s", rewritten)
	}
	if !strings.Contains(rewritten, `export async function __nn_inline_1_deleteItem(itemId: any, tenant: any, formData: FormData)`) {
		t.Errorf("missing hoisted server action export in rewritten output:\n%s", rewritten)
	}
}

func TestExtractInlineArrowServerAction(t *testing.T) {
	src := `export default function FormPage({ orgId }: { orgId: string }) {
  return <form action={async (fd: FormData) => { "use server"; return { orgId, v: fd.get("x") }; }} />;
}
`
	acts, rewritten, ok := ExtractInlineServerActions("act_form", "page.tsx", src)
	if !ok || len(acts) != 1 {
		t.Fatalf("expected 1 inline arrow action, got ok=%v len=%d", ok, len(acts))
	}
	if len(acts[0].BoundVars) != 1 || acts[0].BoundVars[0] != "orgId" {
		t.Fatalf("expected bound var [orgId], got %v", acts[0].BoundVars)
	}
	if !strings.Contains(rewritten, `__nnServerAction("act_form___nn_inline_1_arrow", [orgId], __nn_inline_1_arrow)`) {
		t.Errorf("missing __nnServerAction arrow replacement:\n%s", rewritten)
	}
}

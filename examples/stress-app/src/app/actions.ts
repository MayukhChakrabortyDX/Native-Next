"use server";

export async function pingServer(msg: string) {
  return { ok: true, echo: msg, ts: Date.now() };
}

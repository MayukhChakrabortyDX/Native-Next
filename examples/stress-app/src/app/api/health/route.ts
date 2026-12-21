export async function GET() {
  return Response.json({ status: "ok", compiler: "ncc-0.9" });
}

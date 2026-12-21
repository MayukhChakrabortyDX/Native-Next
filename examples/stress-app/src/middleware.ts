export default function middleware(req: Request) {
  return new Response(null, { status: 200, headers: { "x-nn-mw": "active" } });
}

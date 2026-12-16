export const runtime = "nodejs";

export function POST() {
  return Response.json(
    { error: "not_implemented", guidance: "Takeover is a Phase 3 principal change. The route is reserved." },
    { status: 501 },
  );
}

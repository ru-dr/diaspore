// The home page's social preview, written to out/og/home.png by the static export.
import { ogImage } from "@/lib/og";

export const dynamic = "force-static";

export function GET() {
  return ogImage({
    title: "Seeds for failures.",
    text: "Deterministic simulation and failure search for distributed systems.",
    tag: "v0.1.0 · github.com/ru-dr/diaspore",
  });
}

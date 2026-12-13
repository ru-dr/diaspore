// The architecture page's social preview, written to out/og/architecture.png by the static export.
import { ogImage } from "@/lib/og";

export const dynamic = "force-static";

export function GET() {
  return ogImage({
    title: "How Diaspore works.",
    text: "Every component, what it takes and gives, and how one run flows through them.",
    tag: "Architecture · ru-dr.github.io/diaspore",
  });
}

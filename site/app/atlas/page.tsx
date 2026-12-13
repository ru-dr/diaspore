import type { Metadata } from "next";
import { lockupSvg } from "@/lib/brand";
import { withMosaicMark } from "@/lib/mosaic-mark";
import { Board } from "./Board";

export const metadata: Metadata = {
  title: "Diaspore: architecture",
  description: "How Diaspore's parts fit together: what each component takes, what it gives, and its code.",
};

export default function AtlasPage() {
  // The nav lockup with a mosaic mark; on dark ground the mark's darkest cells are lifted to violet.
  return <Board logo={withMosaicMark(lockupSvg("mg-atlas"))} logoDark={withMosaicMark(lockupSvg("mg-atlas-d"), { dark: true })} />;
}

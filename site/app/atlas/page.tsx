import type { Metadata } from "next";
import { Board } from "./Board";

export const metadata: Metadata = {
  title: "Diaspore: architecture",
  description: "How Diaspore's parts fit together: what each component takes, what it gives, and its code.",
};

export default function AtlasPage() {
  return <Board />;
}

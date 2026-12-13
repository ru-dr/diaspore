import type { Metadata, Viewport } from "next";
import { SmoothScroll } from "./components/SmoothScroll";
import { GeistSans } from "geist/font/sans";
import { GeistMono } from "geist/font/mono";
import "./globals.css";

const base = process.env.NEXT_PUBLIC_BASE_PATH ?? "";
const title = "Diaspore: seeds for failures";
const description = "Deterministic simulation and failure search for distributed systems. Same seed, same execution.";

export const metadata: Metadata = {
  metadataBase: new URL("https://ru-dr.github.io"),
  title,
  description,
  icons: {
    icon: [
      { url: `${base}/brand/favicon.svg`, type: "image/svg+xml" },
      { url: `${base}/brand/favicon-32.png`, sizes: "32x32", type: "image/png" },
    ],
    apple: `${base}/brand/apple-touch-icon.png`,
  },
  openGraph: { title, description, type: "website", url: `${base}/`, images: [{ url: `${base}/og/home.png`, width: 1200, height: 630, alt: title }] },
  twitter: { card: "summary_large_image", title, description, images: [`${base}/og/home.png`] },
};

export const viewport: Viewport = {
  themeColor: "#F5F4F0",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${GeistSans.variable} ${GeistMono.variable}`}>
      <body className="bg-paper font-sans text-ink antialiased selection:bg-ink selection:text-paper">
        {children}
        <SmoothScroll />
      </body>
    </html>
  );
}

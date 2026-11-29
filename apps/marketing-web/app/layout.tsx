import type { Metadata } from "next";
import localFont from "next/font/local";
import { Toaster } from "sonner";
import { SITE_NAME, SITE_URL } from "@/lib/site";
import MotionProvider from "@/components/motion-provider";
import "./globals.css";

const monaSans = localFont({
  src: "./fonts/mona-sans-200-900.woff2",
  weight: "200 900",
  variable: "--font-mona-sans",
  display: "swap",
});

const spaceGrotesk = localFont({
  src: "./fonts/space-grotesk-300-700.woff2",
  weight: "300 700",
  variable: "--font-space-grotesk",
  display: "swap",
  preload: false,
});

const suisseEquiv = localFont({
  src: "./fonts/plus-jakarta-sans-400-800.woff2",
  weight: "400 800",
  variable: "--font-suisse",
  display: "swap",
});

const dmSans = localFont({
  src: "./fonts/dm-sans-400-700.woff2",
  weight: "400 700",
  variable: "--font-dm-sans",
  display: "swap",
  preload: false,
});

const dmMono = localFont({
  src: [
    { path: "./fonts/dm-mono-400.woff2", weight: "400" },
    { path: "./fonts/dm-mono-500.woff2", weight: "500" },
  ],
  variable: "--font-dm-mono",
  display: "swap",
  preload: false,
});

const barlowCondensed = localFont({
  src: [
    { path: "./fonts/barlow-condensed-400.woff2", weight: "400" },
    { path: "./fonts/barlow-condensed-500.woff2", weight: "500" },
    { path: "./fonts/barlow-condensed-600.woff2", weight: "600" },
    { path: "./fonts/barlow-condensed-700.woff2", weight: "700" },
    { path: "./fonts/barlow-condensed-800.woff2", weight: "800" },
    { path: "./fonts/barlow-condensed-900.woff2", weight: "900" },
  ],
  variable: "--font-barlow-condensed",
  display: "swap",
  preload: false,
});

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: "Anviora — Digital Product Passports for Indian Battery & Textile Exporters",
  description:
    "Automate EU Battery Passport generation, certificate tracking, QR-code verification, and compliance gaps. Built for Indian manufacturers exporting to Europe.",
  keywords: [
    "digital product passport",
    "battery passport",
    "EU Battery Regulation",
    "export compliance",
    "Indian manufacturers",
    "BIS certification",
    "traceability",
    "textile compliance",
    "QR code passport",
  ],
  openGraph: {
    title: "Anviora — Digital Product Passports for Indian Exporters",
    description:
      "Automate EU Battery Passport generation, certificate tracking, and QR-code verification. Built for Indian manufacturers exporting to Europe.",
    type: "website",
    locale: "en_IN",
    siteName: SITE_NAME,
    url: SITE_URL,
  },
  twitter: {
    card: "summary_large_image",
    title: "Anviora — Digital Product Passports for Indian Exporters",
    description:
      "Automate EU Battery Passport generation, certificate tracking, and QR-code verification. Built for Indian manufacturers exporting to Europe.",
  },
  robots: {
    index: true,
    follow: true,
  },
};

const organizationJsonLd = {
  "@context": "https://schema.org",
  "@type": "Organization",
  name: SITE_NAME,
  url: SITE_URL,
  description:
    "Digital Product Passport platform for Indian battery and textile exporters, automating EU compliance, certificate tracking, and QR-code verification.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className={`${monaSans.variable} ${spaceGrotesk.variable} ${suisseEquiv.variable} ${dmSans.variable} ${dmMono.variable} ${barlowCondensed.variable} antialiased`}>
      <body className="font-sans antialiased relative">
        <MotionProvider>{children}</MotionProvider>
        <Toaster position="top-right" richColors />
        <script
          type="application/ld+json"
          dangerouslySetInnerHTML={{ __html: JSON.stringify(organizationJsonLd) }}
        />
      </body>
    </html>
  );
}

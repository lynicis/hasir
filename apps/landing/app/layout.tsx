import "@hasir/ui/landing.css"

import type { Metadata } from "next"

import { Geist, Geist_Mono } from "next/font/google"

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
  weight: ["400", "500", "700"],
})

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
  weight: ["400", "500"],
})

const title = "Hasir | Self-hosted Protobuf registry"
const description =
  "Push .proto files over Git to generate commit-pinned client SDKs and API documentation on your own infrastructure."

export const metadata: Metadata = {
  metadataBase: new URL("https://hasir.lynicis.dev"),
  title,
  description,
  alternates: { canonical: "/" },
  openGraph: {
    title,
    description,
    url: "https://hasir.lynicis.dev",
    siteName: "Hasir",
    locale: "en_US",
    type: "website",
  },
  twitter: { card: "summary_large_image", title, description },
}

export default function RootLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return (
    <html
      lang="en"
      className={`dark ${geistSans.variable} ${geistMono.variable}`}
    >
      <body>{children}</body>
    </html>
  )
}

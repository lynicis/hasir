import Logo from "@hasir/ui/logo.svg"
import Image from "next/image"
import Link from "next/link"

export function Footer() {
  return (
    <footer className="wrap">
      <Link href="/" className="brand" aria-label="Hasir home">
        <Image src={Logo} alt="" width={30} height={30} /> Hasir
      </Link>
      <p>© {new Date().getFullYear()} Emre Sırmalı &amp; contributors</p>
      <nav aria-label="Project">
        <a href="https://github.com/lynicis/hasir/blob/main/LICENSE">
          MIT license
        </a>
        <a href="https://github.com/lynicis/hasir/issues">Issues</a>
        <a href="https://github.com/lynicis/hasir/pulls">Contribute</a>
        <a href="mailto:me@lynicis.dev">Contact</a>
      </nav>
    </footer>
  )
}

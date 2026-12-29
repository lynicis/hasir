import { ArrowUpRight } from "lucide-react"
import Logo from "@hasir/ui/logo.svg"
import Image from "next/image"
import Link from "next/link"

export function Navbar() {
  return (
    <header className="masthead">
      <div className="wrap nav-row">
        <Link href="/" className="brand" aria-label="Hasir home">
          <Image src={Logo} alt="" width={36} height={36} />
          Hasir
        </Link>
        <nav aria-label="Primary">
          <a href="#workflow">Workflow</a>
          <a href="#features">Features</a>
          <a href="#deploy">Self-host</a>
          <a href="https://github.com/lynicis/hasir#usage">
            Docs <ArrowUpRight />
          </a>
        </nav>
        <a className="action secondary" href="https://github.com/lynicis/hasir">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
            <path d="M12 .3a12 12 0 0 0-3.8 23.39c.6.11.82-.26.82-.58v-2.24c-3.34.73-4.04-1.41-4.04-1.41-.55-1.39-1.34-1.76-1.34-1.76-1.09-.75.08-.73.08-.73 1.21.08 1.84 1.24 1.84 1.24 1.07 1.84 2.81 1.31 3.5 1 .11-.78.42-1.31.76-1.61-2.67-.3-5.47-1.34-5.47-5.95 0-1.32.47-2.4 1.24-3.24-.13-.3-.54-1.53.11-3.2 0 0 1.01-.32 3.3 1.24a11.5 11.5 0 0 1 6.02 0c2.29-1.56 3.3-1.24 3.3-1.24.65 1.67.24 2.9.12 3.2.77.84 1.23 1.92 1.23 3.24 0 4.62-2.81 5.64-5.49 5.94.43.38.82 1.11.82 2.24v3.28c0 .32.22.7.83.58A12 12 0 0 0 12 .3Z" />
          </svg>
          GitHub <ArrowUpRight />
        </a>
      </div>
    </header>
  )
}

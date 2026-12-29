import { ArrowRight, GitBranch } from "lucide-react"

export function HeroSection() {
  return (
    <section className="hero wrap">
      <div className="intro">
        <p className="eyeline">
          <GitBranch /> Self-hosted Protobuf registry
        </p>
        <h1>
          Push Protobuf.
          <br />
          Get SDKs and docs.
        </h1>
        <p className="summary">
          Push <code>.proto</code> files with Git. Hasir generates client SDKs
          and API documentation for each commit, on your own infrastructure.
        </p>
        <a className="action" href="#deploy">
          Get started <ArrowRight />
        </a>
      </div>
      <div className="registry" aria-hidden="true" />
    </section>
  )
}

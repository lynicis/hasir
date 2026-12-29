import { Blocks, GitFork, ShieldCheck } from "lucide-react"

const features = [
  {
    icon: GitFork,
    title: "Git in, Git out",
    text: "Push over SSH or HTTP. Install a client from a read-only Git repository pinned to the exact schema commit.",
  },
  {
    icon: Blocks,
    title: "12 built-in generators",
    text: "Choose targets for Go, JavaScript, TypeScript, Java, C# and Rust, or let Hasir match them to your buf.gen.yaml.",
  },
  {
    icon: ShieldCheck,
    title: "Access on your terms",
    text: "Manage organizations, repositories and SSH keys in the dashboard. Assign owner, author or reader roles to your team.",
  },
]

export function FeaturesSection() {
  return (
    <section className="wrap features" id="features" aria-label="Features">
      {features.map(({ icon: Icon, title, text }) => (
        <div key={title}>
          <Icon />
          <h2>{title}</h2>
          <p>{text}</p>
        </div>
      ))}
    </section>
  )
}

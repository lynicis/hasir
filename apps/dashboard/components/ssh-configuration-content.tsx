"use client"

import {
  Terminal,
  Key,
  Shield,
  GitBranch,
  Upload,
  AlertTriangle,
  ArrowLeft,
  ExternalLink,
  BookOpen,
  Box,
} from "lucide-react"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@hasir/ui/components/card"
import { Alert, AlertTitle, AlertDescription } from "@hasir/ui/components/alert"
import { vscDarkPlus } from "react-syntax-highlighter/dist/esm/styles/prism"
import { Prism as SyntaxHighlighter } from "react-syntax-highlighter"
import { Separator } from "@hasir/ui/components/separator"
import { Button } from "@hasir/ui/components/button"
import { useEffect, useState } from "react"
import { cn } from "@hasir/ui/lib/utils"
import Link from "next/link"

interface TocItem {
  id: string
  label: string
  icon: React.ComponentType<{ className?: string }>
}

const tocItems: TocItem[] = [
  { id: "prerequisites", label: "Prerequisites", icon: Terminal },
  { id: "generate-ssh-key", label: "Generate SSH Key Pair", icon: Key },
  { id: "add-to-agent", label: "Add Key to ssh-agent", icon: Shield },
  { id: "add-to-hasir", label: "Add Public Key to Hasir", icon: Upload },
  { id: "clone-repository", label: "Clone a Repository", icon: GitBranch },
  { id: "push-changes", label: "Push Changes", icon: Upload },
  { id: "troubleshooting", label: "Troubleshooting", icon: AlertTriangle },
]

function CodeBlock({
  language,
  children,
}: {
  language: string
  children: string
}) {
  return (
    <div className="my-4 overflow-hidden rounded-lg">
      <SyntaxHighlighter
        style={vscDarkPlus}
        language={language}
        PreTag="div"
        customStyle={{
          margin: 0,
          borderRadius: "0.5rem",
          fontSize: "0.875rem",
        }}
      >
        {children.replace(/\n$/, "")}
      </SyntaxHighlighter>
    </div>
  )
}

export function SshConfigurationContent() {
  const [activeSection, setActiveSection] = useState("prerequisites")

  useEffect(() => {
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            setActiveSection(entry.target.id)
          }
        }
      },
      { rootMargin: "-80px 0px -60% 0px", threshold: 0 }
    )

    for (const item of tocItems) {
      const element = document.getElementById(item.id)
      if (element) {
        observer.observe(element)
      }
    }

    return () => observer.disconnect()
  }, [])

  const handleTocClick = (id: string) => {
    const element = document.getElementById(id)
    if (element) {
      element.scrollIntoView({ behavior: "smooth" })
    }
  }

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <header className="mx-auto mt-4 flex w-full max-w-6xl items-center gap-4 rounded-md border bg-card px-4 py-2">
        <Link
          href="/"
          className="flex items-center gap-2 text-base font-medium text-foreground"
        >
          <Box className="size-5 text-primary" aria-hidden="true" />
          <span>Hasir</span>
        </Link>
        <div className="flex-1" />
        <Button
          variant="ghost"
          size="sm"
          nativeButton={false}
          render={<Link href="/dashboard" />}
        >
          <ArrowLeft className="size-4" />
          <span>Back to Dashboard</span>
        </Button>
      </header>

      <div className="h-[calc(100vh-4.5rem)] overflow-hidden px-6 py-6">
        <div className="mx-auto flex h-full w-full max-w-6xl gap-6">
          <Card className="h-full w-64 shrink-0 gap-0 overflow-hidden border border-border py-0">
            <CardHeader className="flex shrink-0 items-center border-b border-border bg-transparent px-6 py-4">
              <CardTitle className="flex items-center gap-2 font-mono text-sm font-medium tracking-[0.06em] text-foreground uppercase">
                <BookOpen className="size-4" />
                SSH Guide
              </CardTitle>
            </CardHeader>
            <CardContent className="overflow-y-auto py-4">
              <nav className="space-y-1">
                {tocItems.map((item) => {
                  const Icon = item.icon
                  const isActive = activeSection === item.id

                  return (
                    <button
                      key={item.id}
                      onClick={() => handleTocClick(item.id)}
                      className={cn(
                        "flex w-full items-center gap-3 rounded-none px-3 py-2.5 font-mono text-sm font-medium tracking-[0.06em] uppercase transition-colors",
                        isActive
                          ? "bg-primary text-primary-foreground"
                          : "text-muted-foreground hover:bg-primary hover:text-primary-foreground"
                      )}
                    >
                      <Icon className="size-4 shrink-0" />
                      <span className="text-left">{item.label}</span>
                    </button>
                  )
                })}
              </nav>
            </CardContent>
          </Card>

          <main className="flex-1 space-y-6 overflow-y-auto">
            <div className="flex items-center gap-4">
              <div>
                <h1 className="text-2xl font-semibold">
                  SSH Configuration Guide
                </h1>
                <p className="mt-1 text-sm text-muted-foreground">
                  Set up SSH keys for secure access to your Hasir repositories
                </p>
              </div>
            </div>

            <div className="space-y-10 pb-12">
              {/* Prerequisites */}
              <section id="prerequisites">
                <h2 className="mb-4 flex items-center gap-2 text-xl font-semibold">
                  <Terminal className="size-5 text-primary" />
                  Prerequisites
                </h2>
                <Separator className="mb-4" />
                <p className="mb-4 text-sm leading-relaxed text-muted-foreground">
                  Before configuring SSH access, ensure you have the following:
                </p>
                <ul className="mb-4 list-inside list-disc space-y-2 text-sm text-muted-foreground">
                  <li>
                    A{" "}
                    <strong className="text-foreground">
                      terminal application
                    </strong>{" "}
                    (Terminal on macOS, PowerShell or Git Bash on Windows, any
                    terminal emulator on Linux)
                  </li>
                  <li>
                    An <strong className="text-foreground">SSH client</strong>{" "}
                    installed (included by default on macOS and most Linux
                    distributions; on Windows, install{" "}
                    <a
                      href="https://git-scm.com"
                      target="_blank"
                      rel="noopener noreferrer"
                      className="text-primary hover:underline"
                    >
                      Git for Windows
                      <ExternalLink className="ml-1 inline size-3" />
                    </a>{" "}
                    or enable the built-in OpenSSH client)
                  </li>
                  <li>
                    A <strong className="text-foreground">Hasir account</strong>{" "}
                    with access to at least one repository
                  </li>
                  <li>
                    <strong className="text-foreground">Git</strong> installed
                    on your system
                  </li>
                </ul>
                <p className="text-sm leading-relaxed text-muted-foreground">
                  Verify your SSH installation by running:
                </p>
                <CodeBlock language="bash">{`ssh -V
# Example output: OpenSSH_9.6p1, LibreSSL 3.3.6`}</CodeBlock>
              </section>

              {/* Generate SSH Key Pair */}
              <section id="generate-ssh-key">
                <h2 className="mb-4 flex items-center gap-2 text-xl font-semibold">
                  <Key className="size-5 text-primary" />
                  Generate SSH Key Pair
                </h2>
                <Separator className="mb-4" />
                <p className="mb-4 text-sm leading-relaxed text-muted-foreground">
                  Generate a new SSH key pair to authenticate with Hasir. We
                  recommend <strong className="text-foreground">Ed25519</strong>{" "}
                  for its security and performance.
                </p>

                <h3 className="mb-2 text-base font-semibold">
                  Recommended: Ed25519
                </h3>
                <CodeBlock language="bash">{`ssh-keygen -t ed25519 -C "your_email@example.com"`}</CodeBlock>

                <h3 className="mt-6 mb-2 text-base font-semibold">
                  Fallback: RSA (4096-bit)
                </h3>
                <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                  If your system does not support Ed25519, use RSA with a
                  4096-bit key:
                </p>
                <CodeBlock language="bash">{`ssh-keygen -t rsa -b 4096 -C "your_email@example.com"`}</CodeBlock>

                <Alert className="mt-4">
                  <Shield className="size-4" />
                  <AlertTitle>Key generation prompts</AlertTitle>
                  <AlertDescription>
                    <p>When prompted:</p>
                    <ul className="mt-1 list-inside list-disc space-y-1">
                      <li>
                        <strong>File location</strong> — Press Enter to accept
                        the default (
                        <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
                          ~/.ssh/id_ed25519
                        </code>
                        )
                      </li>
                      <li>
                        <strong>Passphrase</strong> — Enter a strong passphrase
                        for additional security (recommended) or press Enter for
                        no passphrase
                      </li>
                    </ul>
                  </AlertDescription>
                </Alert>

                <p className="mt-4 text-sm leading-relaxed text-muted-foreground">
                  This creates two files:
                </p>
                <ul className="mt-2 list-inside list-disc space-y-1 text-sm text-muted-foreground">
                  <li>
                    <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
                      ~/.ssh/id_ed25519
                    </code>{" "}
                    — Your{" "}
                    <strong className="text-foreground">private key</strong>{" "}
                    (never share this)
                  </li>
                  <li>
                    <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
                      ~/.ssh/id_ed25519.pub
                    </code>{" "}
                    — Your{" "}
                    <strong className="text-foreground">public key</strong>{" "}
                    (this is what you add to Hasir)
                  </li>
                </ul>
              </section>

              {/* Add SSH Key to ssh-agent */}
              <section id="add-to-agent">
                <h2 className="mb-4 flex items-center gap-2 text-xl font-semibold">
                  <Shield className="size-5 text-primary" />
                  Add SSH Key to ssh-agent
                </h2>
                <Separator className="mb-4" />
                <p className="mb-4 text-sm leading-relaxed text-muted-foreground">
                  The SSH agent manages your keys so you do not have to enter
                  your passphrase every time you connect.
                </p>

                <h3 className="mb-2 text-base font-semibold">macOS</h3>
                <CodeBlock language="bash">{`# Start the ssh-agent
eval "$(ssh-agent -s)"

# Add your key to the macOS Keychain
ssh-add --apple-use-keychain ~/.ssh/id_ed25519`}</CodeBlock>
                <p className="mt-2 mb-4 text-sm leading-relaxed text-muted-foreground">
                  To persist across reboots, add this to{" "}
                  <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
                    ~/.ssh/config
                  </code>
                  :
                </p>
                <CodeBlock language="bash">{`Host *
  AddKeysToAgent yes
  UseKeychain yes
  IdentityFile ~/.ssh/id_ed25519`}</CodeBlock>

                <h3 className="mt-6 mb-2 text-base font-semibold">Linux</h3>
                <CodeBlock language="bash">{`# Start the ssh-agent
eval "$(ssh-agent -s)"

# Add your key
ssh-add ~/.ssh/id_ed25519`}</CodeBlock>

                <h3 className="mt-6 mb-2 text-base font-semibold">
                  Windows (Git Bash)
                </h3>
                <CodeBlock language="bash">{`# Start the ssh-agent
eval "$(ssh-agent -s)"

# Add your key
ssh-add ~/.ssh/id_ed25519`}</CodeBlock>

                <h3 className="mt-6 mb-2 text-base font-semibold">
                  Windows (PowerShell)
                </h3>
                <CodeBlock language="powershell">{`# Ensure the ssh-agent service is running
Get-Service ssh-agent | Set-Service -StartupType Automatic
Start-Service ssh-agent

# Add your key
ssh-add $env:USERPROFILE\\.ssh\\id_ed25519`}</CodeBlock>
              </section>

              {/* Add Public Key to Hasir */}
              <section id="add-to-hasir">
                <h2 className="mb-4 flex items-center gap-2 text-xl font-semibold">
                  <Upload className="size-5 text-primary" />
                  Add Public Key to Hasir
                </h2>
                <Separator className="mb-4" />

                <div className="space-y-4">
                  <div>
                    <h3 className="mb-2 text-base font-semibold">
                      Step 1: Copy your public key
                    </h3>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      Print the contents of your public key file:
                    </p>
                    <CodeBlock language="bash">{`# macOS
pbcopy < ~/.ssh/id_ed25519.pub

# Linux (requires xclip)
xclip -selection clipboard < ~/.ssh/id_ed25519.pub

# Windows (PowerShell)
Get-Content $env:USERPROFILE\\.ssh\\id_ed25519.pub | Set-Clipboard

# Or just print it and copy manually
cat ~/.ssh/id_ed25519.pub`}</CodeBlock>
                    <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                      The public key looks something like:
                    </p>
                    <CodeBlock language="text">{`ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... your_email@example.com`}</CodeBlock>
                  </div>

                  <div>
                    <h3 className="mb-2 text-base font-semibold">
                      Step 2: Add the key to your Hasir profile
                    </h3>
                    <ol className="mb-4 list-inside list-decimal space-y-2 text-sm text-muted-foreground">
                      <li>
                        Navigate to your{" "}
                        <strong className="text-foreground">Profile</strong>{" "}
                        page
                      </li>
                      <li>
                        Find the{" "}
                        <strong className="text-foreground">SSH Keys</strong>{" "}
                        section
                      </li>
                      <li>
                        Click{" "}
                        <strong className="text-foreground">Add SSH Key</strong>
                      </li>
                      <li>Paste your public key into the key field</li>
                      <li>
                        Give the key a descriptive name (e.g., &quot;Work
                        Laptop&quot;, &quot;Home Desktop&quot;)
                      </li>
                      <li>
                        Click <strong className="text-foreground">Save</strong>
                      </li>
                    </ol>
                    <Button
                      variant="outline"
                      nativeButton={false}
                      render={<Link href="/profile" />}
                    >
                      Go to Profile Settings
                      <ExternalLink className="size-4" />
                    </Button>
                  </div>
                </div>
              </section>

              {/* Clone a Repository */}
              <section id="clone-repository">
                <h2 className="mb-4 flex items-center gap-2 text-xl font-semibold">
                  <GitBranch className="size-5 text-primary" />
                  Clone a Repository
                </h2>
                <Separator className="mb-4" />
                <p className="mb-4 text-sm leading-relaxed text-muted-foreground">
                  Once your SSH key is added, you can clone repositories using
                  the SSH URL. The format is:
                </p>
                <CodeBlock language="text">{`ssh://git@<host>:<port>/<organization-slug>/<repository-slug>.git`}</CodeBlock>
                <p className="mt-4 mb-2 text-sm leading-relaxed text-muted-foreground">
                  For example, to clone a repository:
                </p>
                <CodeBlock language="bash">{`git clone ssh://git@ssh.hasir.dev:2222/acme/payments.git`}</CodeBlock>

                <Alert className="mt-4">
                  <BookOpen className="size-4" />
                  <AlertTitle>Finding the clone URL</AlertTitle>
                  <AlertDescription>
                    You can find the exact SSH clone URL on the repository page
                    in the Hasir dashboard. Look for the <strong>Clone</strong>{" "}
                    button in the top-right corner of the repository view.
                  </AlertDescription>
                </Alert>

                <p className="mt-4 text-sm leading-relaxed text-muted-foreground">
                  After cloning, navigate into the repository:
                </p>
                <CodeBlock language="bash">{`cd payments`}</CodeBlock>
              </section>

              {/* Push Changes */}
              <section id="push-changes">
                <h2 className="mb-4 flex items-center gap-2 text-xl font-semibold">
                  <Upload className="size-5 text-primary" />
                  Push Changes
                </h2>
                <Separator className="mb-4" />
                <p className="mb-4 text-sm leading-relaxed text-muted-foreground">
                  Open or create a repository in the Hasir dashboard. Copy its
                  SSH or HTTP(S) clone URL from the repository page.
                </p>
                <p className="mb-4 text-sm leading-relaxed text-muted-foreground">
                  For SSH, use the public key you added to Hasir. The default
                  local SSH port is <code>2222</code>, separate from the HTTP
                  port <code>8080</code>. If the copied SSH URL shows the HTTP
                  port, replace it with your server’s SSH port. For HTTP(S), if
                  Git prompts for credentials, enter <code>git</code> as the
                  username and use a personal API key from{" "}
                  <strong>Profile → SSH / API key</strong> as the password.
                  Use HTTPS outside local development and don’t put the key
                  in the clone URL.
                </p>

                <h3 className="mb-2 text-base font-semibold">
                  Set your Git remote
                </h3>
                <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                  In your local repository, run <code>git remote -v</code>. If
                  there’s no <code>origin</code>, add one. Replace{" "}
                  <code>HASIR_CLONE_URL</code> with the URL you copied.
                </p>
                <CodeBlock language="bash">{`git remote add origin HASIR_CLONE_URL`}</CodeBlock>
                <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                  If <code>origin</code> already points to the right URL, leave it
                  as is. To switch it between HTTP(S) and SSH, update it instead
                  of adding it again:
                </p>
                <CodeBlock language="bash">{`git remote set-url origin HASIR_CLONE_URL`}</CodeBlock>

                <h3 className="mb-2 text-base font-semibold">Commit and push</h3>
                <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                  On your local <code>main</code> branch, stage the files you
                  want to publish. Replace <code>proto/</code> with your schema
                  path and include any Buf configuration your project needs.
                </p>
                <CodeBlock language="bash">{`git add -- proto/
git commit -m "Add protobuf schemas"
git push -u origin main`}</CodeBlock>
                <p className="text-sm leading-relaxed text-muted-foreground">
                  After the push, open <strong>Commits</strong> on the Hasir
                  repository page and check that your commit appears.
                </p>
              </section>

              {/* Troubleshooting */}
              <section id="troubleshooting">
                <h2 className="mb-4 flex items-center gap-2 text-xl font-semibold">
                  <AlertTriangle className="size-5 text-primary" />
                  Troubleshooting
                </h2>
                <Separator className="mb-4" />

                <div className="space-y-6">
                  <div>
                    <h3 className="mb-2 text-base font-semibold">
                      src refspec main does not match any
                    </h3>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      Git can’t find a local <code>main</code> commit to push.
                      Run <code>git status</code>. If it says{" "}
                      <code>No commits yet on main</code>, make your first commit
                      before retrying the push. If you’re on a different branch,
                      check the branch name you’re pushing. Changing the remote
                      URL won’t fix this error.
                    </p>
                  </div>

                  <div>
                    <h3 className="mb-2 text-base font-semibold">
                      Permission denied (publickey)
                    </h3>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      This error means Hasir could not authenticate you. Common
                      causes:
                    </p>
                    <ul className="mb-2 list-inside list-disc space-y-1 text-sm text-muted-foreground">
                      <li>Your SSH key is not added to your Hasir profile</li>
                      <li>
                        You are using a different key than the one registered
                      </li>
                      <li>The ssh-agent does not have your key loaded</li>
                    </ul>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      Verify your key is loaded:
                    </p>
                    <CodeBlock language="bash">{`# List keys loaded in the agent
ssh-add -l

# If empty, add your key
ssh-add ~/.ssh/id_ed25519`}</CodeBlock>
                  </div>

                  <div>
                    <h3 className="mb-2 text-base font-semibold">
                      Connection refused
                    </h3>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      If you see{" "}
                      <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
                        ssh: connect to host ... port ...: Connection refused
                      </code>
                      , check:
                    </p>
                    <ul className="mb-2 list-inside list-disc space-y-1 text-sm text-muted-foreground">
                      <li>
                        The hostname and port in your clone URL are correct
                      </li>
                      <li>
                        Your network allows outbound SSH connections on the
                        specified port
                      </li>
                      <li>
                        If you are behind a corporate firewall, you may need to
                        configure an SSH proxy
                      </li>
                    </ul>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      Test the connection with verbose output:
                    </p>
                    <CodeBlock language="bash">{`ssh -vT git@ssh.hasir.dev -p 2222`}</CodeBlock>
                  </div>

                  <div>
                    <h3 className="mb-2 text-base font-semibold">
                      Key not accepted
                    </h3>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      If your key is not being accepted:
                    </p>
                    <ul className="mb-2 list-inside list-disc space-y-1 text-sm text-muted-foreground">
                      <li>
                        Ensure you copied the{" "}
                        <strong className="text-foreground">public</strong> key
                        (ending in{" "}
                        <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
                          .pub
                        </code>
                        ), not the private key
                      </li>
                      <li>
                        Make sure there are no extra newlines or spaces when
                        pasting
                      </li>
                      <li>
                        Check your key file permissions (private key should be{" "}
                        <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
                          600
                        </code>
                        )
                      </li>
                    </ul>
                    <CodeBlock language="bash">{`# Fix private key permissions
chmod 600 ~/.ssh/id_ed25519
chmod 644 ~/.ssh/id_ed25519.pub`}</CodeBlock>
                  </div>

                  <div>
                    <h3 className="mb-2 text-base font-semibold">
                      Multiple SSH keys
                    </h3>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      If you use different SSH keys for different services,
                      configure the{" "}
                      <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
                        ~/.ssh/config
                      </code>{" "}
                      file to specify which key to use for Hasir:
                    </p>
                    <CodeBlock language="bash">{`# ~/.ssh/config

# Hasir
Host ssh.hasir.dev
  HostName ssh.hasir.dev
  Port 2222
  User git
  IdentityFile ~/.ssh/id_ed25519_hasir
  IdentitiesOnly yes

# GitHub (example)
Host github.com
  HostName github.com
  User git
  IdentityFile ~/.ssh/id_ed25519_github
  IdentitiesOnly yes`}</CodeBlock>
                    <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                      With this configuration, SSH will automatically use the
                      correct key when connecting to each host.
                    </p>
                  </div>

                  <div>
                    <h3 className="mb-2 text-base font-semibold">
                      Debug SSH connection
                    </h3>
                    <p className="mb-2 text-sm leading-relaxed text-muted-foreground">
                      For detailed connection debugging, use verbose mode:
                    </p>
                    <CodeBlock language="bash">{`# Increasing levels of verbosity
ssh -v  git@ssh.hasir.dev -p 2222  # verbose
ssh -vv git@ssh.hasir.dev -p 2222  # more verbose
ssh -vvv git@ssh.hasir.dev -p 2222 # maximum verbosity`}</CodeBlock>
                  </div>
                </div>
              </section>
            </div>
          </main>
        </div>
      </div>
    </div>
  )
}

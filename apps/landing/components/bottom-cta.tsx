"use client"

import { ArrowUpRight } from "lucide-react"
import { useState } from "react"

import { CopyCommand } from "./copy-command"

const methods = [
  {
    name: "Docker Compose",
    directory: "docker",
    commands: `cd hasir/deploy/docker
sudo ./scripts/setup.sh`,
    next: "On a Debian or Ubuntu VPS, setup installs Docker and configures the firewall. Edit .env before deploying.",
  },
  {
    name: "Helm",
    directory: "helm",
    commands: `cd hasir
helm repo add bitnami https://charts.bitnami.com/bitnami
helm dependency update deploy/helm/charts/hasir
cp deploy/helm/charts/hasir/values.yaml my-values.yaml`,
    next: "Set your domain and replace the default secrets in my-values.yaml before installing the chart.",
  },
]

export function BottomCTA() {
  const [method, setMethod] = useState(methods[0]!)

  return (
    <section id="deploy">
      <div className="wrap deploy-layout">
        <div>
          <h2>Self-host Hasir.</h2>
          <p>
            Run on a single server or Kubernetes with PostgreSQL 16+ and
            persistent storage. For code generation, include Buf, protoc and
            your plugins in the API image.
          </p>
          <a
            href={`https://github.com/lynicis/hasir/tree/main/deploy/${method.directory}`}
          >
            {method.name} deployment guide <ArrowUpRight />
          </a>
        </div>
        <div className="setup">
          <div className="choices" role="group" aria-label="Deployment method">
            {methods.map((option) => (
              <button
                key={option.name}
                type="button"
                aria-pressed={method === option}
                onClick={() => setMethod(option)}
              >
                {option.name}
              </button>
            ))}
          </div>
          <p>{method.next}</p>
          <CopyCommand
            key={method.name}
            label="setup commands"
            command={`git clone https://github.com/lynicis/hasir.git\n${method.commands}`}
          />
        </div>
      </div>
    </section>
  )
}

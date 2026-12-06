import { render, screen } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "bun:test"

import {
  ResourceAddressProvider,
  useOrganizationAddress,
  useOrganizationId,
  useRepositoryBasePath,
  useRepositoryId,
} from "./resource-address"

const mockParams = vi.fn<() => Record<string, string | undefined>>()

vi.mock("next/navigation", () => ({
  useParams: () => mockParams(),
}))

function Probe() {
  const organizationId = useOrganizationId()
  const organizationAddress = useOrganizationAddress()
  const repositoryId = useRepositoryId()
  const repositoryBasePath = useRepositoryBasePath()
  return (
    <div>
      {organizationId}|{organizationAddress}|{repositoryId}|{repositoryBasePath}
    </div>
  )
}

describe("resource address hooks", () => {
  beforeEach(() => {
    mockParams.mockReset()
    mockParams.mockReturnValue({})
  })

  it("prefers resolved address context over route params", () => {
    render(
      <ResourceAddressProvider
        value={{
          organizationId: "organization-uuid",
          organizationAddress: "acme",
          repositoryId: "repository-uuid",
          repositoryBasePath: "/repositories/acme/payments",
        }}
      >
        <Probe />
      </ResourceAddressProvider>
    )

    expect(
      screen.getByText(
        "organization-uuid|acme|repository-uuid|/repositories/acme/payments"
      )
    ).toBeInTheDocument()
  })

  it("falls back to route params for legacy UUID trees", () => {
    mockParams.mockReturnValue({ id: "org-uuid", repositoryId: "repo-uuid" })

    render(<Probe />)

    expect(
      screen.getByText("org-uuid|org-uuid|repo-uuid|/repository/repo-uuid")
    ).toBeInTheDocument()
  })

  it("throws when no organization address is available", () => {
    expect(() => render(<Probe />)).toThrow(
      "Organization address is unavailable"
    )
  })
})

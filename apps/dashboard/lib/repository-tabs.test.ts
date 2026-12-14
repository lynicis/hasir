import { describe, expect, it } from "bun:test"

import { repositoryTabFromPath } from "./repository-tabs"

describe("repositoryTabFromPath", () => {
  it("recognizes cached packages under both repository address formats", () => {
    for (const base of [
      "/repository/id",
      "/repositories/acme/cached-packages",
    ]) {
      expect(repositoryTabFromPath(`${base}/cached-packages`, base)).toBe(
        "cached-packages"
      )
      expect(repositoryTabFromPath(base, base)).toBe("documentation")
      expect(repositoryTabFromPath(`${base}-other/cached-packages`, base)).toBe(
        "documentation"
      )
    }
  })

  it("uses the tab segment after a readable base", () => {
    expect(
      repositoryTabFromPath(
        "/repositories/acme/payments/files",
        "/repositories/acme/payments"
      )
    ).toBe("files")
  })

  it("treats a repository slug that equals a tab name as part of the base", () => {
    expect(
      repositoryTabFromPath(
        "/repositories/acme/files",
        "/repositories/acme/files"
      )
    ).toBe("documentation")
    expect(
      repositoryTabFromPath(
        "/repositories/acme/files/settings",
        "/repositories/acme/files"
      )
    ).toBe("settings")
  })

  it("defaults to documentation for unknown segments", () => {
    expect(
      repositoryTabFromPath("/repository/repo-1", "/repository/repo-1")
    ).toBe("documentation")
    expect(
      repositoryTabFromPath("/repository/repo-1/unknown", "/repository/repo-1")
    ).toBe("documentation")
  })
})

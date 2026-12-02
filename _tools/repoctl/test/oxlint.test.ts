import * as NodeServices from "@effect/platform-node/NodeServices"
import * as Effect from "effect/Effect"
import assert from "node:assert/strict"
import { execFileSync } from "node:child_process"
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import test from "node:test"
import { prepareTsgolintComponent } from "../src/oxlint.ts"
import { getTypeScriptSource } from "../src/upstream.ts"

const git = (cwd: string, ...args: Array<string>) =>
  execFileSync("git", ["-c", "user.name=test", "-c", "user.email=test@example.com", ...args], {
    cwd,
    encoding: "utf8"
  }).trim()

const patch = (file: string, from: string, to: string) => [
  `diff --git a/${file} b/${file}`,
  `--- a/${file}`,
  `+++ b/${file}`,
  "@@ -1 +1 @@",
  `-${from}`,
  `+${to}`,
  ""
].join("\n")

test("prepares an already-checked-out tsgolint component without fetching from origin", async() => {
  const repository = mkdtempSync(join(tmpdir(), "repoctl-oxlint-"))
  try {
    git(repository, "init", "--quiet")
    writeFileSync(join(repository, ".gitmodules"), "")
    git(repository, "add", ".gitmodules")
    git(repository, "commit", "--quiet", "-m", "initial")

    const compilerCheckout = join(repository, "typescript")
    mkdirSync(compilerCheckout)
    git(compilerCheckout, "init", "--quiet")
    writeFileSync(join(compilerCheckout, "compiler.txt"), "base\n")
    git(compilerCheckout, "add", "compiler.txt")
    git(compilerCheckout, "commit", "--quiet", "-m", "compiler")
    const typescriptGitHead = git(compilerCheckout, "rev-parse", "HEAD")

    const tsgolint = join(repository, "tsgolint")
    mkdirSync(join(tsgolint, "patches"), { recursive: true })
    git(tsgolint, "init", "--quiet")
    git(tsgolint, "remote", "add", "origin", join(repository, "missing-origin.git"))
    writeFileSync(join(tsgolint, "main.go"), "orig\n")
    writeFileSync(join(tsgolint, "patches", "0001-compiler.patch"), patch("compiler.txt", "base", "tsgolint"))
    git(tsgolint, "add", "main.go", "patches/0001-compiler.patch")
    git(tsgolint, "update-index", "--add", "--cacheinfo", `160000,${typescriptGitHead},typescript`)
    git(tsgolint, "commit", "--quiet", "-m", "tsgolint")
    const gitHead = git(tsgolint, "rev-parse", "HEAD")

    const effectCompilerPatches = join(repository, "_patches", "typescript")
    mkdirSync(effectCompilerPatches, { recursive: true })
    writeFileSync(join(effectCompilerPatches, "001-effect.patch"), patch("compiler.txt", "tsgolint", "effect"))

    const effectTsgolintPatches = join(repository, "_patches", "tsgolint")
    mkdirSync(effectTsgolintPatches, { recursive: true })
    writeFileSync(join(effectTsgolintPatches, "001-effect.patch"), patch("main.go", "orig", "patched"))

    await Effect.runPromise(
      prepareTsgolintComponent(repository, {
        version: "7.1.0",
        gitHead,
        typescriptGitHead,
        compiler: getTypeScriptSource("typescript")
      }).pipe(Effect.provide(NodeServices.layer))
    )

    assert.equal(readFileSync(join(compilerCheckout, "compiler.txt"), "utf8"), "effect\n")
    assert.equal(readFileSync(join(tsgolint, "main.go"), "utf8"), "patched\n")
    assert.equal(
      git(repository, "config", "-f", ".gitmodules", "--get", "submodule.tsgolint.ignore"),
      "dirty"
    )
  } finally {
    rmSync(repository, { recursive: true, force: true })
  }
})

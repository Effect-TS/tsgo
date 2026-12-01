import * as NodeServices from "@effect/platform-node/NodeServices"
import * as Effect from "effect/Effect"
import assert from "node:assert/strict"
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import test from "node:test"
import { checkEffectV3FixtureMarkers, checkOverrideFolders, checkPatchOverrideFolders } from "../src/checks.ts"
import type { Upstream } from "../src/upstream.ts"

const revision = "0123456789abcdef0123456789abcdef01234567"
const secondRevision = "1123456789abcdef0123456789abcdef01234567"

const writeFiles = (repository: string, directory: string, names: ReadonlyArray<string>) => {
  mkdirSync(join(repository, directory), { recursive: true })
  for (const name of names) {
    writeFileSync(join(repository, directory, name), "")
  }
}

const typescript: typeof Upstream.Type.components.typescript = {
  "7.0.0": { gitHead: revision, provider: "typescript-go" },
  "7.1.0": { gitHead: secondRevision, provider: "typescript" }
}

const withRepository = async(run: (repository: string, check: () => Promise<void>) => Promise<void>) => {
  const repository = mkdtempSync(join(tmpdir(), "repoctl-override-folders-"))
  const check = () =>
    Effect.runPromise(checkOverrideFolders(repository, typescript).pipe(Effect.provide(NodeServices.layer)))
  try {
    writeFiles(repository, "_patches/typescript", ["001-a.patch", "002-b.patch", "README.md"])
    writeFiles(repository, "_patches/typescript-go", ["001-x.patch"])
    writeFiles(repository, "_patches/tsrs", ["001-t.patch"])
    writeFiles(repository, "_patches/oxlint", ["001-o.patch", "002-p.patch"])
    writeFiles(repository, "_tools/gen_shims/providers/typescript/ast", ["integration.go"])
    writeFiles(repository, "_tools/gen_shims/providers/typescript-go/ast", ["integration.go"])
    await run(repository, check)
  } finally {
    rmSync(repository, { recursive: true, force: true })
  }
}

test("accepts the provider folders and override folders of recorded TypeScript commits", () =>
  withRepository(async(repository, check) => {
    // The plain provider folders (`typescript-go` included) are no overrides.
    await check()

    writeFiles(repository, `_patches/typescript-${secondRevision}`, ["001-a.patch", "002-b.patch", "README.md"])
    writeFiles(repository, `_patches/typescript-go-${revision}`, ["001-x.patch"])
    // Shim override folders are self-contained and may hold other packages than the provider's.
    writeFiles(repository, `_tools/gen_shims/providers/typescript-${secondRevision}/tsoptions`, ["compatibility.go"])
    await check()
  }))

test("fails on an override folder that names no recorded TypeScript commit of its provider", () =>
  withRepository(async(repository, check) => {
    // The commit of the typescript-go component, under the typescript provider.
    writeFiles(repository, `_tools/gen_shims/providers/typescript-${revision}/ast`, ["compatibility.go"])
    await assert.rejects(check(), (error: Error) => {
      assert.match(
        error.message,
        new RegExp(`Stale override folder _tools/gen_shims/providers/typescript-${revision}: .*Delete it`)
      )
      return true
    })
    rmSync(join(repository, `_tools/gen_shims/providers/typescript-${revision}`), { recursive: true })

    const unknown = "2123456789abcdef0123456789abcdef01234567"
    writeFiles(repository, `_patches/typescript-go-${unknown}`, ["001-x.patch"])
    await assert.rejects(check(), new RegExp(`Stale override folder _patches/typescript-go-${unknown}`))
  }))

test("requires a patch override folder to mirror the provider's folder patch for patch", () =>
  withRepository(async(repository, check) => {
    const mirror = `_patches/typescript-${secondRevision}`
    writeFiles(repository, mirror, ["001-a.patch", "002-b.patch"])
    await check()

    // A patch the newer TypeScript carries upstream (dropped from _patches/typescript) stays in the older commit's
    // folder (READMEs are not patches).
    writeFiles(repository, mirror, ["004-d.patch", "README.md"])
    await check()

    // A patch added to _patches/typescript only.
    writeFiles(repository, "_patches/typescript", ["003-c.patch"])
    await assert.rejects(check(), (error: Error) => {
      assert.match(error.message, new RegExp(`${mirror} must mirror _patches/typescript patch for patch`))
      assert.match(error.message, new RegExp(`Missing from ${mirror}: 003-c\\.patch`))
      assert.doesNotMatch(error.message, /Not in _patches\/typescript/)
      return true
    })
  }))

const withFixtures = async(files: Record<string, string>, run: (check: () => Promise<void>) => Promise<void>) => {
  const repository = mkdtempSync(join(tmpdir(), "repoctl-v3-markers-"))
  const check = () =>
    Effect.runPromise(checkEffectV3FixtureMarkers(repository).pipe(Effect.provide(NodeServices.layer)))
  try {
    mkdirSync(join(repository, "testdata/tests/effect-v3/node_modules"), { recursive: true })
    for (const [name, content] of Object.entries(files)) {
      writeFileSync(join(repository, "testdata/tests/effect-v3", name), content)
    }
    await run(check)
  } finally {
    rmSync(repository, { recursive: true, force: true })
  }
}

test("accepts v3 fixtures that carry the @effect-v3 marker on any line", () =>
  withFixtures({
    "first.ts": "// @effect-v3\nimport { Effect } from \"effect\"\n",
    "multi.ts": "// @filename: a.ts\n// @effect-v3\nexport const a = 1\n",
    "package.json": "{}"
  }, (check) => check()))

test("lists every v3 fixture without the @effect-v3 marker", () =>
  withFixtures({
    "marked.ts": "// @effect-v3\n",
    "unmarked.ts": "import { Effect } from \"effect\"\n",
    "indented.ts": "  // @effect-v3\n"
  }, async(check) => {
    await assert.rejects(check(), (error: Error) => {
      assert.match(error.message, /2 fixture\(s\) under testdata\/tests\/effect-v3 lack/)
      assert.match(error.message, /testdata\/tests\/effect-v3\/indented\.ts\n {2}testdata\/tests\/effect-v3\/unmarked\.ts$/)
      return true
    })
  }))

test("accepts tsrs override folders of recorded tsrs commits that hold every _patches/tsrs patch", () =>
  withRepository(async(repository) => {
    const tsrs: typeof Upstream.Type.components.tsrs = {
      "7.1.0-beta.tsrs2": { gitHead: revision, typescript: { version: "7.1.0", gitHead: secondRevision } }
    }
    const check = () =>
      Effect.runPromise(checkPatchOverrideFolders(repository, "tsrs", tsrs).pipe(Effect.provide(NodeServices.layer)))
    await check()

    const mirror = `_patches/tsrs-${revision}`
    writeFiles(repository, mirror, ["001-t.patch", "README.md"])
    await check()
    // The TypeScript checks leave tsrs override folders alone.
    await Effect.runPromise(checkOverrideFolders(repository, typescript).pipe(Effect.provide(NodeServices.layer)))

    // A backport the latest tsrs carries (dropped from _patches/tsrs) stays in the older commit's folder.
    writeFiles(repository, mirror, ["002-u.patch"])
    await check()

    rmSync(join(repository, mirror, "001-t.patch"))
    await assert.rejects(check(), (error: Error) => {
      assert.match(error.message, new RegExp(`${mirror} must mirror _patches/tsrs patch for patch`))
      assert.match(error.message, /Missing from _patches\/tsrs-[0-9a-f]+: 001-t\.patch/)
      return true
    })
    rmSync(join(repository, mirror), { recursive: true })

    // A folder naming no recorded tsrs commit (here the TypeScript one) is stale.
    writeFiles(repository, `_patches/tsrs-${secondRevision}`, ["001-t.patch"])
    await assert.rejects(check(), new RegExp(`Stale override folder _patches/tsrs-${secondRevision}: .*no tsrs component`))
  }))

test("accepts Oxlint override folders of recorded Oxlint commits that hold every _patches/oxlint patch", () =>
  withRepository(async(repository) => {
    const oxlint: typeof Upstream.Type.components.oxlint = { "1.96.0": { gitHead: revision } }
    const check = () =>
      Effect.runPromise(checkPatchOverrideFolders(repository, "oxlint", oxlint).pipe(Effect.provide(NodeServices.layer)))
    await check()

    const mirror = `_patches/oxlint-${revision}`
    writeFiles(repository, mirror, ["001-o.patch", "002-p.patch"])
    await check()
    // The tsrs and TypeScript checks leave Oxlint override folders alone.
    await Effect.runPromise(checkPatchOverrideFolders(repository, "tsrs", {}).pipe(Effect.provide(NodeServices.layer)))
    await Effect.runPromise(checkOverrideFolders(repository, typescript).pipe(Effect.provide(NodeServices.layer)))

    rmSync(join(repository, mirror, "002-p.patch"))
    await assert.rejects(check(), /Missing from _patches\/oxlint-[0-9a-f]+: 002-p\.patch/)
    rmSync(join(repository, mirror), { recursive: true })

    writeFiles(repository, `_patches/oxlint-${secondRevision}`, ["001-o.patch", "002-p.patch"])
    await assert.rejects(
      check(),
      new RegExp(`Stale override folder _patches/oxlint-${secondRevision}: .*no oxlint component`)
    )
  }))

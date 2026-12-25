import * as NodeServices from "@effect/platform-node/NodeServices"
import * as Effect from "effect/Effect"
import { mkdtemp, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { basename, join } from "node:path"
import { describe, expect, it } from "vitest"
import { findTsConfigFiles } from "../../src/cli/setup/tsconfig-prompt.js"

describe("findTsConfigFiles", () => {
  it("discovers config files with tsconfig.json first", async () => {
    const directory = await mkdtemp(join(tmpdir(), "effect-tsgo-tsconfig-prompt-"))

    try {
      await Promise.all([
        writeFile(join(directory, "package.json"), "{}"),
        writeFile(join(directory, "tsconfig.build.json"), "{}"),
        writeFile(join(directory, "tsconfig-app.json"), "{}"),
        writeFile(join(directory, "tsconfig_base.jsonc"), "{}"),
        writeFile(join(directory, "renovate.json"), "{}"),
        writeFile(join(directory, "tsconfig.json"), "{}"),
        writeFile(join(directory, "worker.tsconfig.json"), "{}"),
        writeFile(join(directory, "jsconfig.json"), "{}")
      ])

      const files = await Effect.runPromise(
        findTsConfigFiles(directory).pipe(Effect.provide(NodeServices.layer))
      )

      expect(files.map((file) => basename(file))).toEqual([
        "tsconfig.json",
        "jsconfig.json",
        "tsconfig-app.json",
        "tsconfig.build.json",
        "tsconfig_base.jsonc",
        "worker.tsconfig.json"
      ])
    } finally {
      await rm(directory, { recursive: true, force: true })
    }
  })
})

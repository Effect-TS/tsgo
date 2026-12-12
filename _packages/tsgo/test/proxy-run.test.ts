import * as Effect from "effect/Effect"
import { chmod, mkdir, mkdtemp, realpath, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { dirname, join } from "node:path"
import { afterEach, describe, expect, it, vi } from "vitest"
import * as pkgJson from "../package.json" with { type: "json" }
import upstreamJson from "../upstream.json" with { type: "json" }
import type { ExecHost, ProxyParentProcess } from "../src/cli/proxy/exec.js"
import { runProxy } from "../src/cli/proxy/index.js"
import {
  isGlibc,
  supportedVersions,
  tsrsExecutableName,
  tsrsReplacementTargets,
  tsrsTarget
} from "../src/patcher/index.js"

// runProxy finds its platform package next to @effect/tsgo; point it at a temporary one instead.
const platform = vi.hoisted(() => ({ packageDirectory: "" }))
vi.mock("../src/patcher/index.js", async (importOriginal) => ({
  ...await importOriginal<typeof import("../src/patcher/index.js")>(),
  resolvePlatformPackageDirectory: Effect.sync(() => platform.packageDirectory)
}))

// The packaged tsrs is looked up for this host, so the test runs where @effect/tsgo ships tsrs.
const hostReplacementAvailable = (tsrsReplacementTargets as ReadonlyArray<string | undefined>).includes(
  tsrsTarget(process.platform, process.arch, isGlibc())
)

const temporaryDirectories: Array<string> = []

afterEach(async () => {
  vi.restoreAllMocks()
  await Promise.all(temporaryDirectories.splice(0).map((directory) => rm(directory, { recursive: true, force: true })))
})

const makeTemporaryDirectory = async () => {
  const directory = await realpath(await mkdtemp(join(tmpdir(), "effect-tsgo-proxy-run-")))
  temporaryDirectories.push(directory)
  return directory
}

const writeFileIn = async (filePath: string, content: string) => {
  await mkdir(dirname(filePath), { recursive: true })
  await writeFile(filePath, content)
}

describe("runProxy", () => {
  it.runIf(hostReplacementAvailable)(
    "reports running another tsrs than the installed one on fd 2, without touching stdout",
    async () => {
      const tsrsVersion = upstreamJson.tags.tsrs.latest
      const project = await makeTemporaryDirectory()
      await writeFileIn(join(project, "node_modules", "tsrs", "package.json"), JSON.stringify({ name: "tsrs", version: "0.0.1" }))
      platform.packageDirectory = await makeTemporaryDirectory()
      const tsrs = join(platform.packageDirectory, "artifacts", "tsrs", tsrsVersion, tsrsExecutableName(process.platform))
      await writeFileIn(tsrs, "artifact")
      await writeFileIn(join(dirname(tsrs), "lib.d.ts"), "lib")
      await chmod(tsrs, 0o755)

      vi.spyOn(process, "cwd").mockReturnValue(project)
      const stdout = vi.spyOn(process, "stdout", "get")
      const stderr = vi.spyOn(process, "stderr", "get")
      // Effect's default logger writes with console.log, which vitest captures without reading process.stdout.
      const log = vi.spyOn(console, "log")
      const notices: Array<string> = []
      const errors: Array<string> = []
      const execve = vi.fn(() => undefined as never)
      const host: ExecHost = {
        platform: "linux",
        execve,
        spawn: vi.fn(() => ({ kill: () => true, on: () => undefined })),
        parent: { on: () => undefined, off: () => undefined, exitCode: undefined } as unknown as ProxyParentProcess,
        reportError: (message) => errors.push(message),
        reportNotice: (message) => notices.push(message)
      }

      await runProxy({ tool: "tsrs", version: undefined, args: ["--version"], tsrsLint: undefined }, host)

      expect(errors).toEqual([])
      expect(notices).toEqual([
        `effect-tsgo tsrs: Installed tsrs version 0.0.1 has no build in @effect/tsgo version ${pkgJson.version}; `
        + `running ${tsrsVersion} instead. Supported versions: ${supportedVersions("tsrs").join(", ")}.`
      ])
      expect(execve).toHaveBeenCalledWith(tsrs, [tsrs, "--version"], expect.anything())
      expect(stdout).not.toHaveBeenCalled()
      expect(stderr).not.toHaveBeenCalled()
      expect(log).not.toHaveBeenCalled()
    }
  )
})

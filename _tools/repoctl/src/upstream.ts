import * as Data from "effect/Data"
import * as Effect from "effect/Effect"
import * as FileSystem from "effect/FileSystem"
import * as Path from "effect/Path"
import * as Schema from "effect/Schema"
import { appendFile, mkdtemp, rm } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { compare, major, maxSatisfying, minor, prerelease, rcompare, satisfies, valid } from "semver"
import { runCommand, runCommandString } from "./process.ts"

// tsrs: the Rust port's upstream (tsrs/), released as the patched `tsrs` binary per tsrs version.
export type ComponentName = "typescript" | "oxlint-tsgolint" | "oxlint" | "tsrs"

export const TypeScriptProvider = Schema.Literals(["typescript-go", "typescript"])
export type TypeScriptProvider = typeof TypeScriptProvider.Type

export interface TypeScriptSource {
  readonly provider: TypeScriptProvider
  readonly repository: string
  readonly repositorySlug: string
  readonly checkoutDir: string
  readonly moduleDir: string
  readonly modulePrefix: string
  readonly providerShimPrefix: string
  readonly shimOverlayDirs: ReadonlyArray<string>
  readonly patchDir: string
  readonly commandPath: string
  readonly tsgolintGitlink: string
}

export const typeScriptSources = {
  "typescript-go": {
    provider: "typescript-go",
    repository: "https://github.com/microsoft/typescript-go.git",
    repositorySlug: "microsoft/typescript-go",
    checkoutDir: "typescript-go",
    moduleDir: ".",
    modulePrefix: "github.com/microsoft/typescript-go",
    providerShimPrefix: "github.com/microsoft/typescript-go/shim",
    shimOverlayDirs: ["_tools/gen_shims/providers/typescript-go"],
    patchDir: "_patches/typescript-go",
    commandPath: "cmd/tsgo",
    tsgolintGitlink: "typescript-go"
  },
  typescript: {
    provider: "typescript",
    repository: "https://github.com/microsoft/TypeScript.git",
    repositorySlug: "microsoft/TypeScript",
    checkoutDir: "typescript",
    moduleDir: "tsc",
    modulePrefix: "github.com/microsoft/TypeScript/tsc",
    providerShimPrefix: "github.com/microsoft/TypeScript/tsc/shim",
    shimOverlayDirs: ["_tools/gen_shims/providers/typescript"],
    patchDir: "_patches/typescript",
    commandPath: "cmd/tsc",
    tsgolintGitlink: "typescript"
  }
} as const satisfies Record<TypeScriptProvider, TypeScriptSource>

export const getTypeScriptSource = (provider: TypeScriptProvider): TypeScriptSource =>
  typeScriptSources[provider]

// Per-commit overrides, by folder naming convention. The plain provider folders (`_patches/<provider>`,
// `_tools/gen_shims/providers/<provider>`) target the newest TypeScript (next). A TypeScript component whose sources
// they no longer fit (beta, the TypeScript the pinned tsrs ports) gets a `<provider>-<gitHead>` folder next to them,
// which replaces the plain folder as a whole when that commit is set up:
// - `_patches/<provider>-<gitHead>/` is applied instead of `_patches/<provider>/` (the same patches, file for file,
//   backported to that commit, plus any the newer TypeScript carries upstream; `repoctl check` enforces the file names);
// - `_tools/gen_shims/providers/<provider>-<gitHead>/` is the only shim overlay instead of the provider's (so it is
//   self-contained), and the shims are generated through the provider's backport prefix, whose `compatibility.go`
//   adapters present the canonical (next) shim API over that older compiler.
// Only a full 40-hex suffix makes an override (`_patches/typescript-go` is the legacy provider's own folder). A folder
// naming no recorded TypeScript component of its provider is stale: `repoctl check` fails until it is deleted.
export const typeScriptPatchesRoot = "_patches"
export const typeScriptShimProvidersRoot = "_tools/gen_shims/providers"

const overrideProviderShimPrefixes = {
  "typescript-go": typeScriptSources["typescript-go"].providerShimPrefix,
  typescript: "github.com/microsoft/TypeScript/tsc/providershim"
} as const satisfies Record<TypeScriptProvider, string>

export const typeScriptOverrideFolderName = (provider: TypeScriptProvider, gitHead: string) => `${provider}-${gitHead}`

// The provider and commit an override folder name targets, or undefined when the name is not an override.
export const parseTypeScriptOverrideFolderName = (name: string) => {
  for (const provider of TypeScriptProvider.literals) {
    const match = new RegExp(`^${provider}-([0-9a-f]{40})$`).exec(name)
    if (match !== null) {
      return { provider, gitHead: match[1]! }
    }
  }
  return undefined
}

// The source of one TypeScript component: the provider's, with the patch folder and the shim overlays replaced by the
// override folders of its commit when they exist.
export const getTypeScriptComponentSource = Effect.fnUntraced(function*(
  repositoryRoot: string,
  component: { readonly provider: TypeScriptProvider; readonly gitHead: string }
) {
  const fs = yield* FileSystem.FileSystem
  const path = yield* Path.Path
  const source: TypeScriptSource = getTypeScriptSource(component.provider)
  const name = typeScriptOverrideFolderName(component.provider, component.gitHead)
  const patchDir = `${typeScriptPatchesRoot}/${name}`
  const shimOverlayDir = `${typeScriptShimProvidersRoot}/${name}`
  const patches = yield* fs.exists(path.join(repositoryRoot, patchDir))
  const shims = yield* fs.exists(path.join(repositoryRoot, shimOverlayDir))
  const resolved: TypeScriptSource = {
    ...source,
    ...(shims
      ? { providerShimPrefix: overrideProviderShimPrefixes[component.provider], shimOverlayDirs: [shimOverlayDir] }
      : {}),
    ...(patches ? { patchDir } : {})
  }
  return resolved
})

export const typeScriptSourceEntrypoint = (source: TypeScriptSource) =>
  `./${[
    source.checkoutDir,
    ...(source.moduleDir === "." ? [] : [source.moduleDir]),
    source.commandPath
  ].join("/")}`

export class MaterializedTypeScriptSourceError extends Data.TaggedError("MaterializedTypeScriptSourceError")<{
  readonly reason: string
}> {
  get message(): string {
    return `Unable to resolve materialized TypeScript source: ${this.reason}`
  }
}

export const resolveMaterializedTypeScriptSource = Effect.fnUntraced(function*(repositoryRoot: string) {
  const fs = yield* FileSystem.FileSystem
  const path = yield* Path.Path
  for (const source of [typeScriptSources.typescript, typeScriptSources["typescript-go"]] as const) {
    const entrypoint = path.join(repositoryRoot, source.checkoutDir, source.moduleDir, source.commandPath)
    if (yield* fs.exists(entrypoint)) {
      return source
    }
  }
  return yield* new MaterializedTypeScriptSourceError({
    reason: `neither ${typeScriptSourceEntrypoint(typeScriptSources.typescript)} nor ${
      typeScriptSourceEntrypoint(typeScriptSources["typescript-go"])
    } exists`
  })
})

const NonEmptyString = Schema.String.check(Schema.isNonEmpty())
const GitRevision = Schema.String.check(Schema.isPattern(/^[0-9a-f]{40}$/))
const Component = Schema.Struct({ gitHead: GitRevision })
const TypeScriptComponent = Schema.Struct({
  gitHead: GitRevision,
  provider: TypeScriptProvider
})
const TsgolintComponent = Schema.Struct({
  gitHead: GitRevision,
  dependencies: Schema.Struct({ typescript: NonEmptyString })
})
const ProfileDependencies = Schema.Record(Schema.String, NonEmptyString)
// tsrs (github.com/oxc-project/tsrs): the Rust port of TypeScript-Go that the Rust port of the Effect code builds
// on. Versions are tsrs npm versions (`<tsrs>-ts<TypeScript>`); `typescript` records the microsoft/TypeScript
// version and commit that the tsrs release ports (tsrs's Cargo.toml `[workspace.metadata.typescript]`). That version
// is the tsrs component's TypeScript dependency, as `dependencies.typescript` is oxlint-tsgolint's: it must be a
// `components.typescript` entry at the same commit (provider `typescript`), which `repoctl submodules setup
// --component tsrs` checks out next to tsrs, so the Go build compared with the Rust one runs the same TypeScript.
const TsrsComponent = Schema.Struct({
  gitHead: GitRevision,
  typescript: Schema.Struct({ version: NonEmptyString, gitHead: GitRevision })
})
const RuntimeProfile = Schema.Struct({
  name: NonEmptyString,
  description: NonEmptyString,
  dependencies: ProfileDependencies
})
export const Upstream = Schema.Struct({
  schemaVersion: Schema.Literal(5),
  tags: Schema.Struct({
    typescript: Schema.Struct({
      latest: NonEmptyString,
      rc: Schema.optionalKey(NonEmptyString),
      beta: Schema.optionalKey(NonEmptyString),
      next: NonEmptyString
    }),
    oxlint: Schema.Struct({ latest: NonEmptyString }),
    "oxlint-tsgolint": Schema.Struct({ latest: NonEmptyString }),
    tsrs: Schema.optionalKey(Schema.Struct({ latest: NonEmptyString }))
  }),
  components: Schema.Struct({
    typescript: Schema.Record(Schema.String, TypeScriptComponent),
    "oxlint-tsgolint": Schema.Record(Schema.String, TsgolintComponent),
    oxlint: Schema.Record(Schema.String, Component),
    tsrs: Schema.optionalKey(Schema.Record(Schema.String, TsrsComponent))
  }),
  profiles: Schema.Array(RuntimeProfile)
})
const UpstreamFromString = Schema.fromJsonString(Upstream)

export class UpstreamManifestError extends Data.TaggedError("UpstreamManifestError")<{
  readonly reason: string
}> {
  get message(): string {
    return `Unable to read _packages/tsgo/upstream.json: ${this.reason}`
  }
}

const validateUpstream = (upstream: typeof Upstream.Type) => {
  const names = new Set<string>()
  for (const profile of upstream.profiles) {
    if (names.has(profile.name)) {
      return Effect.fail(new UpstreamManifestError({ reason: `Duplicate upstream profile: ${profile.name}` }))
    }
    names.add(profile.name)
  }
  for (const tag of ["latest", "rc", "beta", "next"] as const) {
    const version = upstream.tags.typescript[tag]
    if (version !== undefined && upstream.components.typescript[version] === undefined) {
      return Effect.fail(new UpstreamManifestError({
        reason: `TypeScript ${tag} references unknown version ${version}`
      }))
    }
  }
  for (const component of ["oxlint-tsgolint", "oxlint"] as const) {
    const version = upstream.tags[component].latest
    if (upstream.components[component][version] === undefined) {
      return Effect.fail(new UpstreamManifestError({
        reason: `${component} latest references unknown version ${version}`
      }))
    }
  }
  const tsrsLatest = upstream.tags.tsrs?.latest
  if ((tsrsLatest === undefined) !== (upstream.components.tsrs === undefined)) {
    return Effect.fail(new UpstreamManifestError({
      reason: "tsrs must have both a latest tag and components, or neither"
    }))
  }
  if (tsrsLatest !== undefined && upstream.components.tsrs?.[tsrsLatest] === undefined) {
    return Effect.fail(new UpstreamManifestError({
      reason: `tsrs latest references unknown version ${tsrsLatest}`
    }))
  }
  for (const [version, component] of Object.entries(upstream.components.tsrs ?? {})) {
    const typescript = upstream.components.typescript[component.typescript.version]
    if (typescript === undefined) {
      return Effect.fail(new UpstreamManifestError({
        reason: `tsrs ${version} references unknown TypeScript ${component.typescript.version}`
      }))
    }
    if (typescript.provider !== "typescript" || typescript.gitHead !== component.typescript.gitHead) {
      return Effect.fail(new UpstreamManifestError({
        reason: `tsrs ${version} ports TypeScript ${component.typescript.version} at ${component.typescript.gitHead}, ` +
          `but the TypeScript component is ${typescript.provider} ${typescript.gitHead}`
      }))
    }
  }
  for (const [version, component] of Object.entries(upstream.components["oxlint-tsgolint"])) {
    if (upstream.components.typescript[component.dependencies.typescript] === undefined) {
      return Effect.fail(new UpstreamManifestError({
        reason: `oxlint-tsgolint ${version} references unknown TypeScript ${component.dependencies.typescript}`
      }))
    }
  }
  const components = upstream.components as Readonly<Record<string, Readonly<Record<string, unknown>>>>
  for (const profile of upstream.profiles) {
    for (const [component, version] of Object.entries(profile.dependencies)) {
      if (components[component]?.[version] === undefined) {
        return Effect.fail(new UpstreamManifestError({
          reason: `Profile ${profile.name} references unknown ${component} ${version}`
        }))
      }
    }
  }
  for (const name of ["vite-plus"]) {
    const profile = upstream.profiles.find((profile) => profile.name === name)
    if (profile === undefined) {
      return Effect.fail(new UpstreamManifestError({ reason: `Missing upstream profile: ${name}` }))
    }
    if (profile.dependencies.oxlint === undefined) {
      return Effect.fail(new UpstreamManifestError({ reason: `Profile ${name} must depend on oxlint` }))
    }
    // vite-plus ships tsrs as its type-aware linter since 1.7.0, oxlint-tsgolint before.
    if (profile.dependencies["oxlint-tsgolint"] === undefined && profile.dependencies.tsrs === undefined) {
      return Effect.fail(new UpstreamManifestError({
        reason: `Profile ${name} must depend on oxlint-tsgolint or tsrs`
      }))
    }
  }
  if (upstream.profiles.some((profile) =>
    Object.keys(profile.dependencies).some((component) => !(component in upstream.components)))) {
    return Effect.fail(new UpstreamManifestError({
      reason: "Upstream profile contains an unknown component dependency"
    }))
  }
  return Effect.succeed(upstream)
}

export const decodeUpstream = (text: string) =>
  Schema.decodeUnknownEffect(UpstreamFromString)(text).pipe(
    Effect.mapError((error) => new UpstreamManifestError({ reason: error.message })),
    Effect.flatMap(validateUpstream)
  )

export const readUpstream = Effect.fnUntraced(function*(repositoryRoot: string) {
  const fs = yield* FileSystem.FileSystem
  const path = yield* Path.Path
  const manifestPath = path.join(repositoryRoot, "_packages", "tsgo", "upstream.json")
  const text = yield* fs.readFileString(manifestPath).pipe(
    Effect.mapError((error) => new UpstreamManifestError({ reason: error.message }))
  )
  return yield* decodeUpstream(text)
})

export const getComponent = Effect.fnUntraced(function*(
  upstream: typeof Upstream.Type,
  name: ComponentName,
  requestedVersion?: string
) {
  const version = requestedVersion ??
    (name === "typescript" ? upstream.tags.typescript.next : name === "tsrs" ? upstream.tags.tsrs?.latest : undefined)
  if (version === undefined) {
    return yield* new UpstreamManifestError({ reason: `A version is required for component ${name}` })
  }
  const component = name === "oxlint-tsgolint"
    ? upstream.components["oxlint-tsgolint"][version]
    : name === "tsrs"
    ? upstream.components.tsrs?.[version]
    : upstream.components[name][version]
  if (component === undefined) {
    return yield* new UpstreamManifestError({ reason: `Unknown ${name} component version: ${version}` })
  }
  const typescriptVersion = name === "oxlint-tsgolint"
    ? upstream.components["oxlint-tsgolint"][version]!.dependencies.typescript
    : name === "tsrs"
    ? upstream.components.tsrs![version]!.typescript.version
    : name === "typescript" ? version : upstream.tags.typescript.next
  const typescript = upstream.components.typescript[typescriptVersion]
  if (typescript === undefined) {
    return yield* new UpstreamManifestError({
      reason: `Component ${name} ${version} references unknown TypeScript ${typescriptVersion}`
    })
  }
  return {
    name,
    version,
    gitHead: component.gitHead,
    typescript: {
      version: typescriptVersion,
      gitHead: typescript.gitHead,
      provider: typescript.provider
    }
  }
})

// getComponent, with the TypeScript source resolved against the repository's override folders.
export const resolveComponent = Effect.fnUntraced(function*(
  repositoryRoot: string,
  upstream: typeof Upstream.Type,
  name: ComponentName,
  requestedVersion?: string
) {
  const selected = yield* getComponent(upstream, name, requestedVersion)
  return {
    ...selected,
    typescript: {
      ...selected.typescript,
      source: yield* getTypeScriptComponentSource(repositoryRoot, selected.typescript)
    }
  }
})

export const tsrsRepository = "https://github.com/oxc-project/tsrs.git"

// The tsrs patches, by folder naming convention as the TypeScript ones: `_patches/tsrs/` targets the tsrs the Rust port
// follows (`tags.tsrs.latest`); another recorded tsrs release (one a vite-plus runtime pins) whose sources they do not
// fit gets a `_patches/tsrs-<gitHead>/` folder, the same patches file for file rebased on that commit, applied instead
// of `_patches/tsrs/` when that commit is set up. `repoctl check` enforces the same file names and fails on a folder
// naming no recorded tsrs commit.
export const tsrsPatchesFolder = `${typeScriptPatchesRoot}/tsrs`

// The Oxlint patches follow the same convention: `_patches/oxlint/` targets the Oxlint releases they apply to, and a
// recorded Oxlint release whose sources they do not fit gets a `_patches/oxlint-<gitHead>/` folder, applied instead.
export const oxlintPatchesFolder = `${typeScriptPatchesRoot}/oxlint`

// The upstream components whose patches can be overridden per commit, with their canonical patch folder.
export const patchOverrideComponents = {
  tsrs: tsrsPatchesFolder,
  oxlint: oxlintPatchesFolder
} as const

export type PatchOverrideComponent = keyof typeof patchOverrideComponents

export const patchOverrideFolderName = (component: PatchOverrideComponent, gitHead: string) =>
  `${component}-${gitHead}`

// The commit an override folder name of `component` targets, or undefined when the name is not one.
export const parsePatchOverrideFolderName = (component: PatchOverrideComponent, name: string) =>
  new RegExp(`^${component}-([0-9a-f]{40})$`).exec(name)?.[1]

// The tsrs release checked out at `tsrs/` next to the TypeScript compiler, or undefined when the manifest has none.
export const getTsrsComponent = (upstream: typeof Upstream.Type, requestedVersion?: string) => {
  const version = requestedVersion ?? upstream.tags.tsrs?.latest
  if (version === undefined) {
    return Effect.succeed(undefined)
  }
  const component = upstream.components.tsrs?.[version]
  if (component === undefined) {
    return Effect.fail(new UpstreamManifestError({ reason: `Unknown tsrs component version: ${version}` }))
  }
  return Effect.succeed({ name: "tsrs" as const, version, gitHead: component.gitHead, typescript: component.typescript })
}

const NpmMetadata = Schema.fromJsonString(Schema.Struct({
  version: NonEmptyString,
  gitHead: GitRevision
}))

interface ComponentMetadata {
  readonly npmVersion: string
  readonly gitHead: string
}

interface TypeScriptMetadata extends ComponentMetadata {
  readonly provider: TypeScriptProvider
}

interface TypeScriptGoCommit {
  readonly sha: string
  readonly message: string
}

interface OxlintSelection {
  readonly oxlintVersion: string
  readonly tsgolintVersion: string
}

// A runtime pins oxlint and its type-aware linter: oxlint-tsgolint, or (vite-plus since 1.7.0) tsrs.
interface RuntimeSelection {
  readonly oxlintVersion: string
  readonly tsgolintVersion?: string
  readonly tsrsVersion?: string
}

interface VitePlusSelection extends RuntimeSelection {
  readonly vitePlusVersion: string
}

const commitExists = (repository: string, revision: string) => Effect.tryPromise({
  try: async() => {
    const token = process.env.GH_TOKEN ?? process.env.GITHUB_TOKEN
    const response = await fetch(`https://api.github.com/repos/${repository}/commits/${revision}`, {
      method: "HEAD",
      headers: {
        "User-Agent": "effect-tsgo-repoctl",
        ...(token === undefined ? {} : { Authorization: `Bearer ${token}` })
      }
    })
    if (response.status === 404 || response.status === 422) return false
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`)
    }
    return true
  },
  catch: (error) => new UpstreamManifestError({
    reason: `Unable to locate TypeScript commit ${revision}: ${String(error)}`
  })
})

export const resolveTypeScriptProvider = Effect.fnUntraced(function*(revision: string) {
  const providers = Object.values(typeScriptSources)
  const matches = yield* Effect.filter(providers, (source) => commitExists(source.repositorySlug, revision), {
    concurrency: "unbounded"
  })
  if (matches.length === 0) {
    return yield* new UpstreamManifestError({
      reason: `TypeScript commit ${revision} did not match any supported repository`
    })
  }
  const preferred = matches.find((source) => source.provider === "typescript") ?? matches[0]!
  return preferred.provider
})

const fetchTypeScriptMetadata = Effect.fnUntraced(function*(repositoryRoot: string, spec: string) {
  const output = yield* runCommandString("npm", repositoryRoot, ["view", spec, "version", "gitHead", "--json"])
  const metadata = yield* Schema.decodeUnknownEffect(NpmMetadata)(output).pipe(
    Effect.mapError((error) => new UpstreamManifestError({
      reason: `Unable to resolve ${spec}: ${error.message}`
    }))
  )
  return {
    npmVersion: metadata.version,
    gitHead: metadata.gitHead,
    provider: yield* resolveTypeScriptProvider(metadata.gitHead)
  }
})

const NpmVersionResult = Schema.fromJsonString(Schema.Union([
  NonEmptyString,
  Schema.Array(NonEmptyString).check(Schema.isMinLength(1))
]))

export const decodeLatestNpmVersion = (output: string, packageSpec: string, versionSpec: string) =>
  Schema.decodeUnknownEffect(NpmVersionResult)(output).pipe(
    Effect.flatMap((result) => {
      const versions = typeof result === "string" ? [result] : result
      const version = maxSatisfying(versions, versionSpec)
      return version === null
        ? Effect.fail(new UpstreamManifestError({ reason: `No version satisfies ${packageSpec}` }))
        : Effect.succeed(version)
    }),
    Effect.mapError((error) => new UpstreamManifestError({
      reason: `Unable to resolve ${packageSpec}: ${error.message}`
    }))
  )

export const decodeRecentNpmVersions = (output: string, packageName: string) =>
  Schema.decodeUnknownEffect(Schema.fromJsonString(Schema.Struct({
    versions: Schema.Array(NonEmptyString),
    "dist-tags.latest": NonEmptyString
  })))(output).pipe(
    Effect.flatMap((metadata) => {
      const latest = metadata["dist-tags.latest"]
      const versions = [...new Set(metadata.versions)]
        .filter((version) => satisfies(version, `<=${latest}`))
        .sort(rcompare)
        .slice(0, 2)
      return versions[0] === latest
        ? Effect.succeed(versions)
        : Effect.fail(new UpstreamManifestError({ reason: `No stable latest version found for ${packageName}` }))
    }),
    Effect.mapError((error) => new UpstreamManifestError({
      reason: `Unable to resolve recent ${packageName} versions: ${error.message}`
    }))
  )

// The stable release kept next to `typescript@latest`: the newest stable version of the previous minor line, so the
// two latest stable minors are recorded (latest 7.1.2 keeps 7.0.2). Prereleases and versions above latest are ignored.
export const findPreviousStableTypeScriptVersion = (versions: Iterable<string>, latest: string) => {
  const latestMinor = `${major(latest)}.${minor(latest)}`
  return [...versions]
    .filter((version) =>
      valid(version) !== null && prerelease(version) === null && satisfies(version, `<${latest}`) &&
      `${major(version)}.${minor(version)}` !== latestMinor)
    .sort(rcompare)[0]
}

const fetchRecentNpmVersions = Effect.fnUntraced(function*(repositoryRoot: string, packageName: string) {
  const output = yield* runCommandString("npm", repositoryRoot, [
    "view", packageName, "versions", "dist-tags.latest", "--json"
  ])
  return yield* decodeRecentNpmVersions(output, packageName)
})

const resolveLatestMatchingVersion = Effect.fnUntraced(function*(
  repositoryRoot: string,
  packageName: string,
  spec: string
) {
  const packageSpec = `${packageName}@${spec}`
  const output = yield* runCommandString("npm", repositoryRoot, ["view", packageSpec, "version", "--json"])
  return yield* decodeLatestNpmVersion(output, packageSpec, spec)
})

interface TsrsMetadata {
  readonly npmVersion: string
  readonly gitHead: string
  readonly typescript: { readonly version: string; readonly gitHead: string }
}

interface ResolvedOxlintRuntime {
  readonly oxlint: ComponentMetadata
  readonly tsgolint: ComponentMetadata
  readonly ts: TypeScriptMetadata
}

// A runtime without oxlint-tsgolint has no TypeScript of its own: the tsrs it pins records the TypeScript it ports.
interface ResolvedRuntime {
  readonly oxlint: ComponentMetadata
  readonly tsgolint?: ComponentMetadata
  readonly ts?: TypeScriptMetadata
  readonly tsrs?: TsrsMetadata
}

interface BuildUpstreamOptions {
  readonly next: TypeScriptMetadata
  readonly beta: TypeScriptMetadata
  readonly rc: TypeScriptMetadata
  readonly latest: TypeScriptMetadata
  // The previous stable minor kept next to latest (findPreviousStableTypeScriptVersion); recorded without a tag.
  readonly previousLatest?: TypeScriptMetadata
  readonly retainedRuntimes?: ReadonlyArray<ResolvedRuntime & { readonly name: string; readonly description: string }>
  readonly oxlint: ResolvedOxlintRuntime
  readonly vitePlus: ResolvedRuntime & { readonly vitePlusVersion: string }
  // The latest tsrs release (resolveTsrsRelease); the tsrs releases the runtimes pin are recorded next to it.
  readonly tsrs?: {
    readonly tags: NonNullable<typeof Upstream.Type.tags.tsrs>
    readonly components: NonNullable<typeof Upstream.Type.components.tsrs>
  }
}

const sortedRecord = <A>(entries: ReadonlyArray<readonly [string, A]>): Record<string, A> =>
  Object.fromEntries([...entries].sort(([left], [right]) => Buffer.compare(Buffer.from(left), Buffer.from(right))))

export const buildUpstream = ({
  latest, previousLatest, rc, beta, next, oxlint, vitePlus, retainedRuntimes = [], tsrs
}: BuildUpstreamOptions): typeof Upstream.Type => {
  const typescript = new Map<string, typeof TypeScriptComponent.Type>()
  const tsgolint = new Map<string, {
    readonly gitHead: string
    readonly dependencies: { readonly typescript: string }
  }>()
  const oxlintComponents = new Map<string, { readonly gitHead: string }>()
  const tsrsComponents = new Map<string, NonNullable<typeof Upstream.Type.components.tsrs>[string]>(
    Object.entries(tsrs?.components ?? {})
  )

  const runtimes: ReadonlyArray<ResolvedRuntime> = [...retainedRuntimes, oxlint, vitePlus]
  const typescriptReleases = [...(previousLatest === undefined ? [] : [previousLatest]), latest, rc, beta, next]
  for (const metadata of [...typescriptReleases, ...runtimes.flatMap((runtime) => runtime.ts ?? [])]) {
    typescript.set(metadata.npmVersion, {
      gitHead: metadata.gitHead,
      provider: metadata.provider
    })
  }
  for (const runtime of runtimes) {
    if (runtime.tsgolint !== undefined && runtime.ts !== undefined) {
      tsgolint.set(runtime.tsgolint.npmVersion, {
        gitHead: runtime.tsgolint.gitHead,
        dependencies: { typescript: runtime.ts.npmVersion }
      })
    }
    if (runtime.tsrs !== undefined) {
      tsrsComponents.set(runtime.tsrs.npmVersion, { gitHead: runtime.tsrs.gitHead, typescript: runtime.tsrs.typescript })
    }
    oxlintComponents.set(runtime.oxlint.npmVersion, { gitHead: runtime.oxlint.gitHead })
  }
  // The TypeScript each recorded tsrs ports (its dependency), on microsoft/TypeScript: kept while that tsrs is recorded
  // (the latest release, or one a runtime pins), dropped with it.
  for (const component of tsrsComponents.values()) {
    typescript.set(component.typescript.version, {
      gitHead: component.typescript.gitHead,
      provider: "typescript"
    })
  }
  const runtimeDependencies = (runtime: ResolvedRuntime) => ({
    oxlint: runtime.oxlint.npmVersion,
    ...(runtime.tsgolint === undefined ? {} : { "oxlint-tsgolint": runtime.tsgolint.npmVersion }),
    ...(runtime.tsrs === undefined ? {} : { tsrs: runtime.tsrs.npmVersion })
  })

  return {
    schemaVersion: 5,
    tags: {
      typescript: {
        latest: latest.npmVersion,
        rc: rc.npmVersion,
        beta: beta.npmVersion,
        next: next.npmVersion
      },
      oxlint: { latest: oxlint.oxlint.npmVersion },
      "oxlint-tsgolint": { latest: oxlint.tsgolint.npmVersion },
      ...(tsrs === undefined ? {} : { tsrs: tsrs.tags })
    },
    components: {
      typescript: sortedRecord([...typescript]),
      "oxlint-tsgolint": sortedRecord([...tsgolint]),
      oxlint: sortedRecord([...oxlintComponents]),
      ...(tsrs === undefined ? {} : { tsrs: sortedRecord([...tsrsComponents]) })
    },
    profiles: [
      {
        name: "vite-plus",
        description: `Vite+ ${vitePlus.vitePlusVersion} compatibility runtime`,
        dependencies: runtimeDependencies(vitePlus)
      },
      ...retainedRuntimes.map((runtime) => ({
        name: runtime.name,
        description: runtime.description,
        dependencies: runtimeDependencies(runtime)
      }))
    ]
  }
}

export const findTypeScriptVersion = (
  versions: Readonly<Record<string, { readonly gitHead?: unknown }>>,
  gitHead: string
) => Object.entries(versions).find(([, metadata]) => metadata.gitHead === gitHead)?.[0]

export const formatTSConfigSchema = (value: unknown): string | undefined => {
  if (typeof value !== "object" || value === null || Array.isArray(value) ||
    !("definitions" in value) || typeof value.definitions !== "object" || value.definitions === null ||
    Array.isArray(value.definitions)) {
    return undefined
  }
  return `${JSON.stringify(value, null, 2)}\n`
}

export const formatOxlintConfigurationSchema = (value: unknown): string | undefined => {
  if (typeof value !== "object" || value === null || Array.isArray(value) ||
    !("definitions" in value) || typeof value.definitions !== "object" || value.definitions === null ||
    Array.isArray(value.definitions) || !("properties" in value) || typeof value.properties !== "object" ||
    value.properties === null || Array.isArray(value.properties)) {
    return undefined
  }
  return `${JSON.stringify(value, null, 2)}\n`
}

const fetchJson = Effect.fnUntraced(function*(url: string, authenticate = false) {
  const token = authenticate ? process.env.GH_TOKEN ?? process.env.GITHUB_TOKEN : undefined
  const response = yield* Effect.tryPromise({
    try: () => fetch(url, {
      headers: {
        "User-Agent": "effect-tsgo-repoctl",
        ...(token === undefined ? {} : { Authorization: `Bearer ${token}` })
      }
    }),
    catch: (error) => new UpstreamManifestError({ reason: `Unable to fetch ${url}: ${String(error)}` })
  })
  if (!response.ok) {
    return yield* new UpstreamManifestError({ reason: `Unable to fetch ${url}: HTTP ${response.status}` })
  }
  return yield* Effect.tryPromise({
    try: () => response.json(),
    catch: (error) => new UpstreamManifestError({ reason: `Unable to parse ${url}: ${String(error)}` })
  })
})

const GitHubComparison = Schema.Struct({
  total_commits: Schema.Number,
  commits: Schema.Array(Schema.Struct({
    sha: GitRevision,
    commit: Schema.Struct({ message: NonEmptyString })
  }))
})

const fetchTypeScriptCommits = Effect.fnUntraced(function*(before: TypeScriptMetadata, after: TypeScriptMetadata) {
  if (before.gitHead === after.gitHead || before.provider !== after.provider) {
    return []
  }
  const source = getTypeScriptSource(after.provider)
  const commits: Array<TypeScriptGoCommit> = []
  let page = 1
  let totalCommits = 0
  do {
    const url = [
      `https://api.github.com/repos/${source.repositorySlug}/compare/${before.gitHead}...${after.gitHead}`,
      `?per_page=100&page=${page}`
    ].join("")
    const comparison = yield* fetchJson(url, true)
    const decoded = yield* Schema.decodeUnknownEffect(GitHubComparison)(comparison).pipe(
      Effect.mapError((error) => new UpstreamManifestError({
        reason: `Unable to read TypeScript-Go comparison: ${error.message}`
      }))
    )
    totalCommits = decoded.total_commits
    if (decoded.commits.length === 0 && commits.length < totalCommits) {
      return yield* new UpstreamManifestError({ reason: "TypeScript-Go comparison ended before all commits were read" })
    }
    commits.push(...decoded.commits.map(({ commit, sha }) => ({
      sha,
      message: commit.message.split(/[\r\n]/, 1)[0]!
    })))
    page++
  } while (commits.length < totalCommits)
  return commits
})

export interface UpstreamUpdateDescriptionOptions {
  readonly before: typeof Upstream.Type
  readonly after: typeof Upstream.Type
  readonly nextCommits: ReadonlyArray<TypeScriptGoCommit>
  readonly schemaChanged: boolean
  readonly oxlintSchemaChanged: boolean
}

export const formatUpstreamUpdateDescription = ({
  after,
  before,
  nextCommits,
  oxlintSchemaChanged,
  schemaChanged
}: UpstreamUpdateDescriptionOptions): string => {
  const beforeVitePlus = before.profiles.find(({ name }) => name === "vite-plus")!
  const afterVitePlus = after.profiles.find(({ name }) => name === "vite-plus")!
  const beforeVitePlusVersion = /^Vite\+ (.+) compatibility runtime$/.exec(beforeVitePlus.description)?.[1]
  const afterVitePlusVersion = /^Vite\+ (.+) compatibility runtime$/.exec(afterVitePlus.description)?.[1]
  const versionUpdates = [
    {
      label: "TypeScript next",
      packageName: "typescript",
      spec: "typescript@next",
      previous: before.tags.typescript.next,
      updated: after.tags.typescript.next
    },
    {
      label: "TypeScript rc",
      packageName: "typescript",
      spec: "typescript@rc",
      previous: before.tags.typescript.rc,
      updated: after.tags.typescript.rc
    },
    {
      label: "TypeScript beta",
      packageName: "typescript",
      spec: "typescript@beta",
      previous: before.tags.typescript.beta,
      updated: after.tags.typescript.beta
    },
    {
      label: "TypeScript latest",
      packageName: "typescript",
      spec: "typescript@latest",
      previous: before.tags.typescript.latest,
      updated: after.tags.typescript.latest
    },
    {
      label: "Oxlint",
      packageName: "oxlint",
      spec: "oxlint@latest",
      previous: before.tags.oxlint.latest,
      updated: after.tags.oxlint.latest
    },
    {
      label: "Oxlint TypeScript-Go lint plugin",
      packageName: "oxlint-tsgolint",
      spec: "oxlint-tsgolint@latest",
      previous: before.tags["oxlint-tsgolint"].latest,
      updated: after.tags["oxlint-tsgolint"].latest
    },
    {
      label: "Vite+",
      packageName: "vite-plus",
      spec: "vite-plus@latest",
      previous: beforeVitePlusVersion,
      updated: afterVitePlusVersion
    },
    {
      label: "Vite+ Oxlint runtime",
      packageName: "oxlint",
      spec: "oxlint",
      previous: beforeVitePlus.dependencies.oxlint,
      updated: afterVitePlus.dependencies.oxlint
    },
    {
      label: "Vite+ TypeScript-Go lint runtime",
      packageName: "oxlint-tsgolint",
      spec: "oxlint-tsgolint",
      previous: beforeVitePlus.dependencies["oxlint-tsgolint"],
      updated: afterVitePlus.dependencies["oxlint-tsgolint"]
    },
    {
      label: "Vite+ tsrs runtime",
      packageName: "tsrs",
      spec: "tsrs",
      previous: beforeVitePlus.dependencies.tsrs ?? (afterVitePlus.dependencies.tsrs === undefined ? undefined : "none"),
      updated: afterVitePlus.dependencies.tsrs
    }
  ].filter((update): update is typeof update & { readonly previous: string; readonly updated: string } =>
    update.previous !== undefined && update.updated !== undefined && update.previous !== update.updated)
  const previousTsrs = before.tags.tsrs?.latest
  const updatedTsrs = after.tags.tsrs?.latest
  if (updatedTsrs !== undefined && previousTsrs !== updatedTsrs) {
    versionUpdates.push({
      label: "tsrs",
      packageName: "tsrs",
      spec: "tsrs@latest",
      previous: previousTsrs ?? "none",
      updated: updatedTsrs
    })
  }
  const previousNextComponent = before.components.typescript[before.tags.typescript.next]!
  const updatedNextComponent = after.components.typescript[after.tags.typescript.next]!
  const previousNext = previousNextComponent.gitHead
  const updatedNext = updatedNextComponent.gitHead
  const sections = ["Automated update of upstream metadata, generated TypeScript next-tag sources, and Nix inputs."]

  if (versionUpdates.length > 0) {
    sections.push([
      "## Version updates",
      "",
      ...versionUpdates.map(({ label, packageName, previous, spec, updated }) =>
        `- ${label}: [\`${spec}\`](https://www.npmjs.com/package/${packageName}/v/${updated}) \`${previous}\` -> \`${updated}\``)
    ].join("\n"))
  }
  if (previousNext !== updatedNext) {
    const previousSource = getTypeScriptSource(previousNextComponent.provider)
    const updatedSource = getTypeScriptSource(updatedNextComponent.provider)
    const lines = [
      "## TypeScript compiler",
      "",
      `- Previous commit: [\`${previousNext}\`](https://github.com/${previousSource.repositorySlug}/commit/${previousNext})`,
      `- Updated commit: [\`${updatedNext}\`](https://github.com/${updatedSource.repositorySlug}/commit/${updatedNext})`
    ]
    if (previousSource.provider === updatedSource.provider) {
      lines.push(`- Compare: https://github.com/${updatedSource.repositorySlug}/compare/${previousNext}...${updatedNext}`)
    } else {
      lines.push(`- Source migration: \`${previousSource.repositorySlug}\` -> \`${updatedSource.repositorySlug}\``)
    }
    sections.push(lines.join("\n"))
  }
  if (nextCommits.length > 0) {
    sections.push([
      "## Upstream commits",
      "",
      ...nextCommits.map(({ message, sha }) =>
        `- [${sha.slice(0, 7)}](https://github.com/${getTypeScriptSource(updatedNextComponent.provider).repositorySlug}/commit/${sha}) ${message}`)
    ].join("\n"))
  }
  const previousTsrsComponent = previousTsrs === undefined ? undefined : before.components.tsrs?.[previousTsrs]
  const updatedTsrsComponent = updatedTsrs === undefined ? undefined : after.components.tsrs?.[updatedTsrs]
  if (updatedTsrsComponent !== undefined && previousTsrsComponent?.gitHead !== updatedTsrsComponent.gitHead) {
    const repository = "https://github.com/oxc-project/tsrs"
    sections.push([
      "## tsrs",
      "",
      ...(previousTsrsComponent === undefined
        ? []
        : [`- Previous commit: [\`${previousTsrsComponent.gitHead}\`](${repository}/commit/${previousTsrsComponent.gitHead})`]),
      `- Updated commit: [\`${updatedTsrsComponent.gitHead}\`](${repository}/commit/${updatedTsrsComponent.gitHead})`,
      ...(previousTsrsComponent === undefined
        ? []
        : [`- Compare: ${repository}/compare/${previousTsrsComponent.gitHead}...${updatedTsrsComponent.gitHead}`]),
      `- Ports TypeScript \`${updatedTsrsComponent.typescript.version}\` ([\`${updatedTsrsComponent.typescript.gitHead}\`](https://github.com/microsoft/TypeScript/commit/${updatedTsrsComponent.typescript.gitHead}))`,
      "",
      "The Rust port follows tsrs: `_patches/tsrs` must apply with zero fuzz, `rust-toolchain.toml` must be at least",
      "tsrs's, and `[profile.release]` in `Cargo.toml` must match tsrs's (`sync-upstream` skill)."
    ].join("\n"))
  }
  const otherUpdates = [
    ...(schemaChanged ? ["- Refreshed the tsconfig schema from JSON Schema Store."] : []),
    ...(oxlintSchemaChanged ? ["- Refreshed the Oxlint configuration schema from the selected package."] : [])
  ]
  if (otherUpdates.length > 0) {
    sections.push(["## Other updates", "", ...otherUpdates].join("\n"))
  }
  return sections.join("\n\n")
}

export const formatGitHubOutputs = (outputs: Readonly<Record<string, string>>) =>
  Object.entries(outputs).map(([name, value]) => {
    const normalizedValue = value.replace(/\r\n?/g, "\n")
    if (!normalizedValue.includes("\n")) {
      return `${name}=${normalizedValue}\n`
    }
    let delimiter = `repoctl_${name}`
    const lines = new Set(normalizedValue.split("\n"))
    while (lines.has(delimiter)) {
      delimiter += "_"
    }
    return `${name}<<${delimiter}\n${normalizedValue}\n${delimiter}\n`
  }).join("")

const resolveRemoteTag = Effect.fnUntraced(function*(repositoryRoot: string, repository: string, tag: string) {
  const output = yield* runCommandString("git", repositoryRoot, [
    "ls-remote",
    repository,
    `refs/tags/${tag}`,
    `refs/tags/${tag}^{}`
  ])
  const revisions = new Map(output.trim().split("\n").filter(Boolean).map((line) => {
    const [revision, ref] = line.split(/\s+/, 2)
    return [ref, revision] as const
  }))
  const revision = revisions.get(`refs/tags/${tag}^{}`) ?? revisions.get(`refs/tags/${tag}`)
  if (revision === undefined || !/^[0-9a-f]{40}$/.test(revision)) {
    return yield* new UpstreamManifestError({ reason: `Unable to resolve ${repository} tag ${tag}` })
  }
  return revision
})

const readRemoteGitlink = (repository: string, revision: string, gitlink: string) => Effect.scoped(Effect.gen(function*() {
  const directory = yield* Effect.acquireRelease(
    Effect.tryPromise({
      try: () => mkdtemp(join(tmpdir(), "effect-tsgo-upstream-")),
      catch: (error) => new UpstreamManifestError({ reason: `Unable to create temporary repository: ${String(error)}` })
    }),
    (directory) => Effect.promise(() => rm(directory, { recursive: true, force: true }))
  )
  yield* runCommand("git", directory, ["init", "--quiet", "--bare"])
  yield* runCommand("git", directory, ["fetch", "--quiet", "--depth", "1", repository, revision])
  const output = (yield* runCommandString("git", directory, ["ls-tree", "FETCH_HEAD", gitlink])).trim()
  const match = /^160000 commit ([0-9a-f]{40})\s/.exec(output)
  if (match?.[1] === undefined) {
    return yield* new UpstreamManifestError({ reason: `Unable to resolve ${gitlink} at ${revision}` })
  }
  return match[1]
}))

const readRemoteTypeScriptGitlink = Effect.fnUntraced(function*(repository: string, revision: string) {
  const entries = yield* Effect.forEach(Object.values(typeScriptSources), (source) =>
    readRemoteGitlink(repository, revision, source.tsgolintGitlink).pipe(
      Effect.map((gitHead) => ({ gitHead, source })),
      Effect.option
    ), { concurrency: "unbounded" })
  const matches = entries.flatMap((entry) => entry._tag === "Some" ? [entry.value] : [])
  if (matches.length === 0) {
    return yield* new UpstreamManifestError({
      reason: `Unable to resolve a TypeScript gitlink at ${revision}`
    })
  }
  const preferred = matches.find((entry) => entry.source.provider === "typescript") ?? matches[0]!
  return preferred
})

const fetchOxlintSelection = Effect.fnUntraced(function*(repositoryRoot: string, version: string) {
  const oxlintOutput = yield* runCommandString("npm", repositoryRoot, [
    "view",
    `oxlint@${version}`,
    "version",
    "peerDependencies",
    "--json"
  ])
  const oxlintPackage = yield* Schema.decodeUnknownEffect(Schema.fromJsonString(Schema.Struct({
    version: NonEmptyString,
    peerDependencies: Schema.Struct({ "oxlint-tsgolint": NonEmptyString })
  })))(oxlintOutput).pipe(
    Effect.mapError((error) => new UpstreamManifestError({ reason: `Unable to resolve oxlint@${version}: ${error.message}` }))
  )
  return {
    oxlintVersion: oxlintPackage.version,
    tsgolintVersion: yield* resolveLatestMatchingVersion(
      repositoryRoot,
      "oxlint-tsgolint",
      oxlintPackage.peerDependencies["oxlint-tsgolint"]
    )
  }
})

const fetchVitePlusSelection = Effect.fnUntraced(function*(repositoryRoot: string, version: string) {
  const output = yield* runCommandString("npm", repositoryRoot, [
    "view",
    `vite-plus@${version}`,
    "version",
    "dependencies",
    "--json"
  ])
  const vitePlus = yield* Schema.decodeUnknownEffect(Schema.fromJsonString(Schema.Struct({
    version: NonEmptyString,
    dependencies: Schema.Struct({
      oxlint: NonEmptyString,
      "oxlint-tsgolint": Schema.optionalKey(NonEmptyString),
      tsrs: Schema.optionalKey(NonEmptyString)
    })
  })))(output).pipe(
    Effect.mapError((error) => new UpstreamManifestError({
      reason: `Unable to resolve vite-plus@${version}: ${error.message}`
    }))
  )
  const tsgolintSpec = vitePlus.dependencies["oxlint-tsgolint"]
  const tsrsSpec = vitePlus.dependencies.tsrs
  if (tsgolintSpec === undefined && tsrsSpec === undefined) {
    return yield* new UpstreamManifestError({
      reason: `vite-plus@${vitePlus.version} depends on neither oxlint-tsgolint nor tsrs`
    })
  }
  const [oxlintVersion, tsgolintVersion, tsrsVersion] = yield* Effect.all([
    resolveLatestMatchingVersion(repositoryRoot, "oxlint", vitePlus.dependencies.oxlint),
    tsgolintSpec === undefined
      ? Effect.succeed(undefined)
      : resolveLatestMatchingVersion(repositoryRoot, "oxlint-tsgolint", tsgolintSpec),
    tsrsSpec === undefined ? Effect.succeed(undefined) : resolveLatestMatchingVersion(repositoryRoot, "tsrs", tsrsSpec)
  ], { concurrency: "unbounded" })
  return {
    vitePlusVersion: vitePlus.version,
    oxlintVersion,
    ...(tsgolintVersion === undefined ? {} : { tsgolintVersion }),
    ...(tsrsVersion === undefined ? {} : { tsrsVersion })
  } satisfies VitePlusSelection
})

const resolveOxlintComponent = Effect.fnUntraced(function*(repositoryRoot: string, npmVersion: string) {
  const gitHead = yield* resolveRemoteTag(
    repositoryRoot,
    "https://github.com/oxc-project/oxc.git",
    `oxlint_v${npmVersion}`
  )
  return { npmVersion, gitHead }
})

const resolveTsgolintComponent = Effect.fnUntraced(function*(
  repositoryRoot: string,
  npmVersion: string,
  typescriptVersions: Readonly<Record<string, { readonly gitHead?: unknown }>>
) {
  const gitHead = yield* resolveRemoteTag(
    repositoryRoot,
    "https://github.com/oxc-project/tsgolint.git",
    `v${npmVersion}`
  )
  const typescriptGitlink = yield* readRemoteTypeScriptGitlink(
    "https://github.com/oxc-project/tsgolint.git",
    gitHead
  )
  const typescriptVersion = findTypeScriptVersion(
    typescriptVersions,
    typescriptGitlink.gitHead
  )
  if (typescriptVersion === undefined) {
    return yield* new UpstreamManifestError({
      reason: `No TypeScript npm version has git head ${typescriptGitlink.gitHead}`
    })
  }
  return {
    npmVersion,
    gitHead,
    ts: {
      npmVersion: typescriptVersion,
      gitHead: typescriptGitlink.gitHead,
      provider: typescriptGitlink.source.provider
    }
  }
})

// npm `tsrs` versions are either `<crate version>-ts<TypeScript version>`, tagged `v<crate version>`, (since
// 7.1.0-beta.tsrs2, the scheme vite-plus pins) `<TypeScript version>.tsrs<N>` / `<TypeScript version>-tsrs<N>`,
// tagged `v<npm version>`, or (since 7.1.0-rc.1) a plain semver version tagged `v<npm version>` that no longer
// spells out the TypeScript it ports (7.1.0-rc.1 ports 7.1.1-rc): its Cargo.toml metadata is the only source. The
// crate releases never left 0.x, so a plain 0.x version (or a 0.0.0 snapshot) is not a release.
export const parseTsrsNpmVersion = (npmVersion: string): { tag: string; typescriptVersion?: string } | undefined => {
  const crate = /^(\d+\.\d+\.\d+)-ts(\d.*)$/.exec(npmVersion)
  if (crate !== null) return { tag: `v${crate[1]!}`, typescriptVersion: crate[2]! }
  const typescript = /^(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+?)?)[.-]tsrs\d+$/.exec(npmVersion)
  if (typescript !== null) return { tag: `v${npmVersion}`, typescriptVersion: typescript[1]! }
  if (/^[1-9]\d*\.\d+\.\d+(?:-[0-9A-Za-z]+(?:\.[0-9A-Za-z]+)*)?$/.test(npmVersion) && !/[.-]tsrs/.test(npmVersion)) {
    return { tag: `v${npmVersion}` }
  }
  return undefined
}

// Orders tsrs npm versions oldest first. Plain semver misorders them: the build number of `7.1.0-beta.tsrs10` is a
// textual prerelease identifier, below `tsrs2`, and `7.1.0-dev.<date>` sorts above `7.1.0-beta`. The older
// `<crate>-ts<TypeScript>` releases order by their crate version; the TypeScript-aligned ones (tsrs#973) come after
// them and order by the TypeScript version they port, then the build number. Plain semver releases (7.1.0-rc.1)
// order among the aligned ones by their own version: 7.1.0-beta.tsrs9 < 7.1.0-rc.1 < 7.1.0-rc.2.
export const compareTsrsVersions = (left: string, right: string) => {
  const key = (version: string) => {
    const aligned = /^(.+)[.-]tsrs(\d+)$/.exec(version)
    if (aligned !== null) return { scheme: 1, version: aligned[1]!, build: Number(aligned[2]) }
    const crate = /^(\d+\.\d+\.\d+)-ts/.exec(version)
    if (crate !== null) return { scheme: 0, version: crate[1]!, build: 0 }
    return parseTsrsNpmVersion(version) === undefined
      ? { scheme: 0, version: "0.0.0", build: 0 }
      : { scheme: 1, version, build: 0 }
  }
  const a = key(left)
  const b = key(right)
  return a.scheme - b.scheme || compare(a.version, b.version) || a.build - b.build
}

// The microsoft/TypeScript version and commit a tsrs release ports: its Cargo.toml `[workspace.metadata.typescript]`.
export const parseTsrsTypeScriptMetadata = (cargoToml: string) => {
  const lines = cargoToml.split(/\r?\n/)
  const start = lines.findIndex((line) => line.trim() === "[workspace.metadata.typescript]")
  if (start < 0) return undefined
  const fields = new Map<string, string>()
  for (const line of lines.slice(start + 1)) {
    if (line.trim().startsWith("[")) break
    const field = /^\s*([A-Za-z_-]+)\s*=\s*"([^"]*)"/.exec(line)
    if (field !== null) fields.set(field[1]!, field[2]!)
  }
  const version = fields.get("version")
  const gitHead = fields.get("commit")
  return version === undefined || version === "" || gitHead === undefined || !/^[0-9a-f]{40}$/.test(gitHead)
    ? undefined
    : { version, gitHead }
}

const fetchText = Effect.fnUntraced(function*(url: string) {
  const response = yield* Effect.tryPromise({
    try: () => fetch(url, { headers: { "User-Agent": "effect-tsgo-repoctl" } }),
    catch: (error) => new UpstreamManifestError({ reason: `Unable to fetch ${url}: ${String(error)}` })
  })
  if (!response.ok) {
    return yield* new UpstreamManifestError({ reason: `Unable to fetch ${url}: HTTP ${response.status}` })
  }
  return yield* Effect.tryPromise({
    try: () => response.text(),
    catch: (error) => new UpstreamManifestError({ reason: `Unable to read ${url}: ${String(error)}` })
  })
})

// One tsrs release: the commit of its GitHub tag and the TypeScript it ports.
const resolveTsrsComponent = Effect.fnUntraced(function*(
  repositoryRoot: string,
  npmVersion: string
) {
  const parsed = parseTsrsNpmVersion(npmVersion)
  if (parsed === undefined) {
    return yield* new UpstreamManifestError({
      reason: `tsrs ${npmVersion} is not a <version>-ts<TypeScript>, <TypeScript>.tsrs<N> or plain semver (major ≥ 1) release`
    })
  }
  const gitHead = yield* resolveRemoteTag(repositoryRoot, tsrsRepository, parsed.tag)
  const cargoToml = yield* fetchText(`https://raw.githubusercontent.com/oxc-project/tsrs/${gitHead}/Cargo.toml`)
  const typescript = parseTsrsTypeScriptMetadata(cargoToml)
  if (typescript === undefined) {
    return yield* new UpstreamManifestError({
      reason: `tsrs ${parsed.tag} (${gitHead}) has no [workspace.metadata.typescript] version and commit`
    })
  }
  if (parsed.typescriptVersion !== undefined && typescript.version !== parsed.typescriptVersion) {
    return yield* new UpstreamManifestError({
      reason: `tsrs@${npmVersion} ports TypeScript ${parsed.typescriptVersion}, but ${parsed.tag} declares ${typescript.version}`
    })
  }
  return { npmVersion, gitHead, typescript }
})

// The latest tsrs release: npm `tsrs@latest`, the commit of its GitHub tag, and the TypeScript it ports.
export const resolveTsrsRelease = Effect.fnUntraced(function*(repositoryRoot: string) {
  const output = yield* runCommandString("npm", repositoryRoot, ["view", "tsrs@latest", "version", "--json"])
  const npmVersion = yield* Schema.decodeUnknownEffect(Schema.fromJsonString(NonEmptyString))(output).pipe(
    Effect.mapError((error) => new UpstreamManifestError({ reason: `Unable to resolve tsrs@latest: ${error.message}` }))
  )
  const { gitHead, typescript } = yield* resolveTsrsComponent(repositoryRoot, npmVersion)
  return {
    tags: { latest: npmVersion },
    components: { [npmVersion]: { gitHead, typescript } }
  }
})

interface ResolvedComponents {
  readonly oxlint: ReadonlyMap<string, ComponentMetadata>
  readonly tsgolint: ReadonlyMap<string, ComponentMetadata & { readonly ts: TypeScriptMetadata }>
  readonly tsrs: ReadonlyMap<string, TsrsMetadata>
}

const resolveRuntime = Effect.fnUntraced(function*(selection: RuntimeSelection, components: ResolvedComponents) {
  const oxlint = components.oxlint.get(selection.oxlintVersion)
  const tsgolint = selection.tsgolintVersion === undefined
    ? undefined
    : components.tsgolint.get(selection.tsgolintVersion)
  const tsrs = selection.tsrsVersion === undefined ? undefined : components.tsrs.get(selection.tsrsVersion)
  if (
    oxlint === undefined ||
    (selection.tsgolintVersion !== undefined && tsgolint === undefined) ||
    (selection.tsrsVersion !== undefined && tsrs === undefined)
  ) {
    return yield* new UpstreamManifestError({ reason: "Unable to resolve selected Oxlint runtime components" })
  }
  return {
    oxlint,
    ...(tsgolint === undefined ? {} : { tsgolint, ts: tsgolint.ts }),
    ...(tsrs === undefined ? {} : { tsrs })
  } satisfies ResolvedRuntime
})

const resolveOxlintRuntime = Effect.fnUntraced(function*(selection: OxlintSelection, components: ResolvedComponents) {
  const runtime = yield* resolveRuntime(selection, components)
  return { oxlint: runtime.oxlint, tsgolint: runtime.tsgolint!, ts: runtime.ts! } satisfies ResolvedOxlintRuntime
})

export const updateUpstream = Effect.fnUntraced(function*(repositoryRoot: string) {
  const fs = yield* FileSystem.FileSystem
  const path = yield* Path.Path
  const upstream = yield* readUpstream(repositoryRoot)
  const nextBefore = {
    npmVersion: upstream.tags.typescript.next,
    ...upstream.components.typescript[upstream.tags.typescript.next]!
  }
  const betaBeforeVersion = upstream.tags.typescript.beta
  const betaBefore = betaBeforeVersion === undefined ? undefined : {
    npmVersion: betaBeforeVersion,
    ...upstream.components.typescript[betaBeforeVersion]!
  }
  const rcBeforeVersion = upstream.tags.typescript.rc
  const rcBefore = rcBeforeVersion === undefined ? undefined : {
    npmVersion: rcBeforeVersion,
    ...upstream.components.typescript[rcBeforeVersion]!
  }
  const latestBefore = {
    npmVersion: upstream.tags.typescript.latest,
    ...upstream.components.typescript[upstream.tags.typescript.latest]!
  }
  const [next, beta, rc, latest, oxlintSelections, vitePlusSelections, remoteSchema, packument, tsrs] = yield* Effect.all([
    fetchTypeScriptMetadata(repositoryRoot, "typescript@next"),
    fetchTypeScriptMetadata(repositoryRoot, "typescript@beta"),
    fetchTypeScriptMetadata(repositoryRoot, "typescript@rc"),
    fetchTypeScriptMetadata(repositoryRoot, "typescript@latest"),
    fetchRecentNpmVersions(repositoryRoot, "oxlint").pipe(
      Effect.flatMap((versions) => Effect.forEach(versions, (version) => fetchOxlintSelection(repositoryRoot, version), {
        concurrency: "unbounded"
      }))
    ),
    fetchRecentNpmVersions(repositoryRoot, "vite-plus").pipe(
      Effect.flatMap((versions) => Effect.forEach(versions, (version) => fetchVitePlusSelection(repositoryRoot, version), {
        concurrency: "unbounded"
      }))
    ),
    fetchJson("https://json.schemastore.org/tsconfig"),
    fetchJson("https://registry.npmjs.org/typescript"),
    resolveTsrsRelease(repositoryRoot)
  ], { concurrency: "unbounded" })
  if (typeof packument !== "object" || packument === null || !("versions" in packument) ||
    typeof packument.versions !== "object" || packument.versions === null) {
    return yield* new UpstreamManifestError({ reason: "TypeScript npm metadata does not contain versions" })
  }
  const previousLatestVersion = findPreviousStableTypeScriptVersion(Object.keys(packument.versions), latest.npmVersion)
  const previousLatest = previousLatestVersion === undefined
    ? undefined
    : yield* fetchTypeScriptMetadata(repositoryRoot, `typescript@${previousLatestVersion}`)
  const selections: ReadonlyArray<RuntimeSelection & { readonly name: string; readonly description: string }> = [
    ...oxlintSelections.map((selection) => ({
      ...selection,
      name: `oxlint@${selection.oxlintVersion}`,
      description: `Oxlint ${selection.oxlintVersion} compatibility runtime`
    })),
    ...vitePlusSelections.map((selection) => ({
      ...selection,
      name: `vite-plus@${selection.vitePlusVersion}`,
      description: `Vite+ ${selection.vitePlusVersion} compatibility runtime`
    }))
  ]
  const oxlintVersions = Array.from(new Set(selections.map((selection) => selection.oxlintVersion)))
    .sort((left, right) => Buffer.compare(Buffer.from(left), Buffer.from(right)))
  const uniqueVersions = (versions: ReadonlyArray<string | undefined>) =>
    Array.from(new Set(versions.filter((version) => version !== undefined)))
      .sort((left, right) => Buffer.compare(Buffer.from(left), Buffer.from(right)))
  const tsgolintVersions = uniqueVersions(selections.map((selection) => selection.tsgolintVersion))
  // The latest tsrs release is resolved by resolveTsrsRelease already.
  const tsrsVersions = uniqueVersions(selections.map((selection) => selection.tsrsVersion))
    .filter((version) => version !== tsrs.tags.latest)
  const [resolvedOxlint, resolvedTsgolint, resolvedTsrs] = yield* Effect.all([
    Effect.forEach(oxlintVersions, (version) => resolveOxlintComponent(repositoryRoot, version), {
      concurrency: "unbounded"
    }),
    Effect.forEach(tsgolintVersions, (version) => resolveTsgolintComponent(
      repositoryRoot,
      version,
      packument.versions as Record<string, { readonly gitHead?: unknown }>
    ), { concurrency: "unbounded" }),
    Effect.forEach(tsrsVersions, (version) => resolveTsrsComponent(repositoryRoot, version), {
      concurrency: "unbounded"
    })
  ], { concurrency: "unbounded" })
  const components: ResolvedComponents = {
    oxlint: new Map(resolvedOxlint.map((component) => [component.npmVersion, component])),
    tsgolint: new Map(resolvedTsgolint.map((component) => [component.npmVersion, component])),
    tsrs: new Map([
      ...Object.entries(tsrs.components).map(([npmVersion, component]) => [npmVersion, { npmVersion, ...component }] as const),
      ...resolvedTsrs.map((component) => [component.npmVersion, component] as const)
    ])
  }
  const retainedRuntimes = yield* Effect.forEach(selections, (selection) =>
    resolveRuntime(selection, components).pipe(
      Effect.map((runtime) => ({ ...runtime, name: selection.name, description: selection.description }))
    ))
  const oxlint = yield* resolveOxlintRuntime(oxlintSelections[0]!, components)
  const vitePlus = {
    ...(yield* resolveRuntime(vitePlusSelections[0]!, components)),
    vitePlusVersion: vitePlusSelections[0]!.vitePlusVersion
  }
  const schema = formatTSConfigSchema(remoteSchema)
  if (schema === undefined) {
    return yield* new UpstreamManifestError({ reason: "The JSON Schema Store tsconfig schema is invalid" })
  }
  const remoteOxlintSchema = yield* fetchJson(
    `https://unpkg.com/oxlint@${oxlint.oxlint.npmVersion}/configuration_schema.json`
  )
  const oxlintSchema = formatOxlintConfigurationSchema(remoteOxlintSchema)
  if (oxlintSchema === undefined) {
    return yield* new UpstreamManifestError({
      reason: `The oxlint@${oxlint.oxlint.npmVersion} configuration schema is invalid`
    })
  }
  const updated = buildUpstream({ next, beta, rc, latest, previousLatest, oxlint, vitePlus, retainedRuntimes, tsrs })
  const metadataChanged = JSON.stringify(updated) !== JSON.stringify(upstream)
  const schemaPath = path.join(repositoryRoot, "_tools", "tsconfig-base-schema.json")
  const currentSchema = yield* fs.readFileString(schemaPath).pipe(
    Effect.mapError((error) => new UpstreamManifestError({ reason: error.message }))
  )
  const schemaChanged = schema !== currentSchema
  const oxlintSchemaPath = path.join(repositoryRoot, "_tools", "oxlint-configuration-base-schema.json")
  const currentOxlintSchema = yield* fs.readFileString(oxlintSchemaPath).pipe(
    Effect.mapError((error) => new UpstreamManifestError({ reason: error.message }))
  )
  const oxlintSchemaChanged = oxlintSchema !== currentOxlintSchema
  const hasChanges = metadataChanged || schemaChanged || oxlintSchemaChanged

  const nextCommits = yield* fetchTypeScriptCommits(nextBefore, next)
  const description = formatUpstreamUpdateDescription({
    before: upstream,
    after: updated,
    nextCommits,
    schemaChanged,
    oxlintSchemaChanged
  })

  if (metadataChanged) {
    yield* fs.writeFileString(
      path.join(repositoryRoot, "_packages", "tsgo", "upstream.json"),
      `${JSON.stringify(updated, null, 2)}\n`
    ).pipe(Effect.mapError((error) => new UpstreamManifestError({ reason: error.message })))
  }
  if (schemaChanged) {
    yield* fs.writeFileString(schemaPath, schema).pipe(
      Effect.mapError((error) => new UpstreamManifestError({ reason: error.message }))
    )
  }
  if (oxlintSchemaChanged) {
    yield* fs.writeFileString(oxlintSchemaPath, oxlintSchema).pipe(
      Effect.mapError((error) => new UpstreamManifestError({ reason: error.message }))
    )
  }

  const outputs = {
    has_changes: String(hasChanges),
    schema_changed: String(schemaChanged),
    oxlint_schema_changed: String(oxlintSchemaChanged),
    next_spec: "typescript@next",
    next_previous_version: nextBefore.npmVersion,
    next_previous_git_head: nextBefore.gitHead,
    next_version: next.npmVersion,
    next_git_head: next.gitHead,
    beta_spec: "typescript@beta",
    beta_previous_version: betaBefore?.npmVersion ?? "",
    beta_previous_git_head: betaBefore?.gitHead ?? "",
    beta_version: beta.npmVersion,
    beta_git_head: beta.gitHead,
    rc_spec: "typescript@rc",
    rc_previous_version: rcBefore?.npmVersion ?? "",
    rc_previous_git_head: rcBefore?.gitHead ?? "",
    rc_version: rc.npmVersion,
    rc_git_head: rc.gitHead,
    latest_spec: "typescript@latest",
    latest_previous_version: latestBefore.npmVersion,
    latest_previous_git_head: latestBefore.gitHead,
    latest_version: latest.npmVersion,
    latest_git_head: latest.gitHead,
    tsrs_previous_version: upstream.tags.tsrs?.latest ?? "",
    tsrs_version: tsrs.tags.latest,
    tsrs_git_head: tsrs.components[tsrs.tags.latest]!.gitHead,
    description
  }
  if (process.env.GITHUB_OUTPUT !== undefined) {
    yield* Effect.tryPromise(() => appendFile(
      process.env.GITHUB_OUTPUT!,
      formatGitHubOutputs(outputs)
    ))
  }
  yield* Effect.log(hasChanges ? "Updated upstream metadata" : "Upstream metadata is current")
  return outputs
})

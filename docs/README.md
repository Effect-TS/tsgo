# Oxlint Setup

Be sure to have installed both Oxlint and the Effect TypeScript-Go integration. The following commands will install the latest versions of both, along with `oxlint-tsgolint` for the patched Oxlint setup below:

```sh
pnpm add --save-dev @effect/tsgo oxlint oxlint-tsgolint
```

Update the scripts section of your `package.json` to include the following:

```json
{
  "scripts": {
    "prepare": "effect-tsgo patch --oxlint",
  }
}

```
This will patch Oxlint to use the Effect TypeScript-Go integration after any package installation. To avoid patching TypeScript, you can use the `--no-typescript` flag: `effect-tsgo patch --no-typescript --oxlint`. This will patch Oxlint to use the Effect TypeScript-Go integration without patching TypeScript.

## LSP diagnostics

When you have the Effect LSP enabled as well, we recommend setting `diagnostics` to `false` in the LSP plugin settings so that Effect diagnostics are reported only by Oxlint and do not appear twice. This also applies to Oxlint's type check (`--type-check`, or `typeCheck: true` in Vite+) on tsrs: it reports the plugin's diagnostics as `typescript(TS377xxx)` diagnostics, and with `diagnostics` left on every Effect rule runs twice, once for the type check and once for the `effecttsgo/*` rule:

```jsonc
{
  "compilerOptions": {
    "plugins": [
      {
        "name": "@effect/language-service",
        "diagnostics": false
      }
    ]
  }
}
```

Run pnpm install to install the dependencies and run the prepare script to patch Oxlint.

```
pnpm install
```

Effect rules require Oxlint's type-aware mode and the `effecttsgo` plugin. The recommended preset enables both and configures every default-enabled Effect rule. Use the schema shipped with `@effect/tsgo` for validation and completions:

```json
{
  "$schema": "./node_modules/@effect/tsgo/oxlint-schema.json",
  "extends": [
    "./node_modules/@effect/tsgo/oxlint-presets/recommended.json"
  ]
}
```

The package also provides presets for each diagnostic category: `correctness`, `antipattern`, `effect-native`, `style`, and `maintainers`. The `strict` preset promotes every diagnostic enabled by default to an error. Maintainer diagnostics are opt-in: they are disabled by default and excluded from the `recommended` and `strict` presets, so enable the `maintainers` preset to run them. Extended configurations are applied in order, and rules in the project configuration take precedence, so presets can be combined and individual rules can be adjusted:

```json
{
  "$schema": "./node_modules/@effect/tsgo/oxlint-schema.json",
  "extends": [
    "./node_modules/@effect/tsgo/oxlint-presets/correctness.json",
    "./node_modules/@effect/tsgo/oxlint-presets/effect-native.json"
  ],
  "rules": {
    "effecttsgo/global-date": "error",
    "effecttsgo/global-console": "off"
  }
}
```

With `oxlint.config.ts`, import the same configurations from the package:

```ts
import { recommended } from "@effect/tsgo/oxlint-presets"
import { defineConfig } from "oxlint"

export default defineConfig({
  extends: [recommended]
})
```

You can then run Oxlint normally:

```sh
pnpm exec oxlint .
```

The installed `oxlint` version, and the installed `oxlint-tsgolint` version where `oxlint-tsgolint` is installed, must match the versions supported by the installed `@effect/tsgo` release. The patch command validates this before changing either integration.

Use the same integration flags when restoring binaries:

```sh
pnpm exec effect-tsgo unpatch --oxlint
pnpm exec effect-tsgo unpatch --no-typescript --oxlint
```

`effect-tsgo patch --oxlint` is needed when Oxlint is launched directly, such as `pnpm exec oxlint .` above or an editor extension that starts `node_modules/.bin/oxlint`. Without the patch, Oxlint fails with `Unknown plugin: 'effecttsgo'` when the configuration enables the `effecttsgo` plugin, and direct Oxlint launches need `oxlint-tsgolint` installed for type-aware rules. The patch also applies the `effecttsgo` plugin and rule name types to `oxlint.config.ts`.

## Running without patching (`--tsrs-lint`)

To run the same Effect rules without patching `node_modules` and without installing `oxlint-tsgolint`, launch Oxlint through `effect-tsgo --tsrs-lint oxlint`:

```sh
pnpm exec effect-tsgo --tsrs-lint oxlint --type-aware .
```

This runs the installed Oxlint CLI with the Effect-patched binding and uses tsrs (`tsrs --lint`) as the type-aware linter instead of `oxlint-tsgolint`. The installed `oxlint` version must still match the version supported by the installed `@effect/tsgo` release, and the config type augmentation for `oxlint.config.ts` is still applied only by `effect-tsgo patch --oxlint`.

### Oxc VS Code extension

The Oxc VS Code extension launches the configured Oxlint binary directly and `oxc.path.oxlint` accepts a binary path, not a command with arguments. To use `--tsrs-lint` with the extension, create a small executable launcher that forwards the extension's arguments to `effect-tsgo --tsrs-lint oxlint`, and point `oxc.path.oxlint` at it.

For example, create `oxlint-tsrs.sh` in your project root:

```sh
#!/bin/sh
exec "$(dirname "$0")/node_modules/.bin/effect-tsgo" --tsrs-lint oxlint "$@"
```

Make it executable (`chmod +x oxlint-tsrs.sh`), then set its path in your VS Code settings:

```json
{
  "oxc.path.oxlint": "/absolute/path/to/your/project/oxlint-tsrs.sh"
}
```

On Windows, use a `.cmd` launcher with the same forwarding, calling `node_modules\.bin\effect-tsgo.cmd` with `%*`.

With this launcher, the extension needs neither `effect-tsgo patch --oxlint` nor `oxlint-tsgolint`. If `oxc.path.oxlint` is left unset, the extension launches the project's stock `node_modules/.bin/oxlint` directly, so use the patched setup above and keep `oxlint-tsgolint` installed.

## Known limitations

- All rules require Oxlint's type-aware mode, because they rely on type information to provide accurate diagnostics.

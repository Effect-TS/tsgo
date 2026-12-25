import * as Effect from "effect/Effect"
import * as FileSystem from "effect/FileSystem"
import * as Path from "effect/Path"
import type * as PlatformError from "effect/PlatformError"
import type * as Terminal from "effect/Terminal"
import { Prompt } from "effect/cli"
import { FileReadError, TsConfigNotFoundError } from "./errors.js"
import type { FileInput } from "./types.js"

const isJsonConfigFile = (file: string) => {
  const fileName = file.toLowerCase()
  return fileName.endsWith(".json") || fileName.endsWith(".jsonc")
}

export const isTsConfigFile = (file: string) =>
  /^(?:tsconfig(?:[._-].+)?|jsconfig(?:\..+)?|.+\.tsconfig)\.jsonc?$/i.test(file)

const compareTsConfigFiles = (left: string, right: string) => {
  const leftIsDefault = left.toLowerCase() === "tsconfig.json"
  const rightIsDefault = right.toLowerCase() === "tsconfig.json"
  if (leftIsDefault !== rightIsDefault) return leftIsDefault ? -1 : 1
  return left < right ? -1 : left > right ? 1 : 0
}

export const findTsConfigFiles = (
  currentDir: string
): Effect.Effect<ReadonlyArray<string>, PlatformError.PlatformError, FileSystem.FileSystem | Path.Path> =>
  Effect.gen(function*() {
    const fs = yield* FileSystem.FileSystem
    const path = yield* Path.Path

    const files = yield* fs.readDirectory(currentDir)
    const tsconfigFiles = files
      .filter(isTsConfigFile)
      .sort(compareTsConfigFiles)
      .map((file) => path.join(currentDir, file))

    return tsconfigFiles
  })

const promptForTsConfigPath = (currentDir: string) =>
  Prompt.File({
    type: "file",
    message: "Select tsconfig to configure",
    startingPath: currentDir,
    filter: (file) => file === ".." || !file.includes(".") || isJsonConfigFile(file)
  })

export const selectTsConfigFile = (
  currentDir: string
): Effect.Effect<
  FileInput,
  PlatformError.PlatformError | Terminal.QuitError | TsConfigNotFoundError | FileReadError,
  Prompt.Environment
> =>
  Effect.gen(function*() {
    const fs = yield* FileSystem.FileSystem
    const path = yield* Path.Path

    const tsconfigFiles = yield* findTsConfigFiles(currentDir)

    let selectedTsconfigPath: string

    if (tsconfigFiles.length === 0) {
      selectedTsconfigPath = yield* promptForTsConfigPath(currentDir)
    } else {
      const choices = [
        ...tsconfigFiles.map((file) => ({
          title: file,
          value: file
        })),
        {
          title: "Enter path manually",
          value: "__manual__"
        }
      ]

      const selected = yield* Prompt.Select({
        message: "Select tsconfig to configure",
        choices
      })

      if (selected === "__manual__") {
        selectedTsconfigPath = yield* promptForTsConfigPath(currentDir)
      } else {
        selectedTsconfigPath = selected
      }
    }

    return yield* readTsConfigFile(selectedTsconfigPath)
  })

export const readTsConfigFile = (
  tsconfigPath: string
): Effect.Effect<
  FileInput,
  PlatformError.PlatformError | TsConfigNotFoundError | FileReadError,
  FileSystem.FileSystem | Path.Path
> =>
  Effect.gen(function*() {
    const fs = yield* FileSystem.FileSystem
    const path = yield* Path.Path
    const resolvedPath = path.resolve(tsconfigPath)

    if (!(yield* fs.exists(resolvedPath))) {
      return yield* new TsConfigNotFoundError({ path: resolvedPath })
    }

    const text = yield* fs.readFileString(resolvedPath).pipe(
      Effect.mapError((cause) => new FileReadError({ path: resolvedPath, cause }))
    )
    return { fileName: resolvedPath, text }
  })

// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics noStaticLayerOnService:warning
import { Context, Effect, Layer, ManagedRuntime, pipe, Schema } from "effect"

export class Database extends Context.Tag("Database")<Database, {
  readonly query: (sql: string) => Effect.Effect<ReadonlyArray<unknown>>
}>() {}

export class Config extends Context.Tag("Config")<Config, {
  readonly url: string
}>() {}

// Context.Tag service class
export class UserRepo extends Context.Tag("UserRepo")<UserRepo, {
  readonly findById: (id: string) => Effect.Effect<string>
}>() {
  // MUST TRIGGER: static property whose type is a Layer (Layer.effect with `this`)
  static Live = Layer.effect(
    this,
    Effect.gen(function*() {
      const db = yield* Database
      return { findById: (id: string) => db.query(id).pipe(Effect.as(id)) }
    })
  )

  // MUST TRIGGER: test/mock layer stored on the service class (Layer.succeed)
  static Test = Layer.succeed(this, { findById: (id: string) => Effect.succeed(`test-${id}`) })

  // MUST TRIGGER: readonly static property with an explicit Layer type annotation
  static readonly Sync: Layer.Layer<UserRepo> = Layer.sync(UserRepo, () => ({
    findById: (id: string) => Effect.succeed(id)
  }))

  // MUST TRIGGER: a Layer built through a pipe chain is still a Layer
  static LiveWithDatabase = Layer.effect(
    this,
    Effect.gen(function*() {
      const db = yield* Database
      return { findById: (id: string) => db.query(id).pipe(Effect.as(id)) }
    })
  ).pipe(Layer.provide(Layer.succeed(Database, { query: () => Effect.succeed([]) })))

  // MUST TRIGGER: Layer built with data-first pipe(x, f)
  static Piped = pipe(
    Layer.succeed(this, { findById: (id: string) => Effect.succeed(id) }),
    Layer.provide(Layer.succeed(Database, { query: () => Effect.succeed([]) }))
  )

  // MUST TRIGGER: a Layer that provides a different service is still a Layer on a service class
  static ConfigLayer = Layer.succeed(Config, { url: "postgres://localhost" })

  // MUST TRIGGER: static property whose value is an arrow function returning a Layer
  static makeLayer = (prefix: string) => Layer.succeed(this, { findById: (id: string) => Effect.succeed(prefix + id) })

  // MUST TRIGGER: static property whose value is a function expression returning a Layer
  static makeLayerFunction = function(prefix: string) {
    return Layer.succeed(UserRepo, { findById: (id: string) => Effect.succeed(prefix + id) })
  }

  // MUST TRIGGER: static property with a function type annotation returning a Layer
  static makeLayerTyped: (prefix: string) => Layer.Layer<UserRepo> = (prefix) =>
    Layer.succeed(UserRepo, { findById: (id: string) => Effect.succeed(prefix + id) })

  // MUST TRIGGER: static method whose return type is a Layer
  static layerFor(prefix: string) {
    return Layer.succeed(this, { findById: (id: string) => Effect.succeed(prefix + id) })
  }

  // MUST TRIGGER: static getter whose return type is a Layer
  static get Mock() {
    return Layer.succeed(this, { findById: (id: string) => Effect.succeed(`mock-${id}`) })
  }

  // MUST NOT TRIGGER: instance property holding a Layer (not static)
  instanceLayer = Layer.succeed(Config, { url: "instance" })

  // MUST NOT TRIGGER: instance method returning a Layer (not static)
  instanceLayerFor(url: string) {
    return Layer.succeed(Config, { url })
  }

  // MUST NOT TRIGGER: instance getter returning a Layer (not static)
  get instanceGetter() {
    return Layer.succeed(Config, { url: "getter" })
  }

  // MUST NOT TRIGGER: static constant that is not a Layer
  static readonly tableName = "users"

  // MUST NOT TRIGGER: static Schema that is not a Layer
  static readonly UserId = Schema.String

  // MUST NOT TRIGGER: static Effect named like a layer, but not a Layer
  static Default = Effect.succeed({ findById: (id: string) => Effect.succeed(id) })

  // MUST NOT TRIGGER: static arrow function returning an Effect, not a Layer
  static findAll = () => Effect.succeed([] as ReadonlyArray<string>)

  // MUST NOT TRIGGER: static method returning an Effect, not a Layer
  static lookup(id: string) {
    return Effect.flatMap(UserRepo, (repo) => repo.findById(id))
  }

  // MUST NOT TRIGGER: static method that builds a Layer locally but does not return it
  static describe(): string {
    const local = Layer.succeed(Config, { url: "local" })
    return String(local)
  }

  // MUST NOT TRIGGER: static arrow function returning a function that returns a Layer (returns a function, not a Layer)
  static curried = (prefix: string) => (suffix: string) => Layer.succeed(Config, { url: prefix + suffix })

  // MUST NOT TRIGGER: static property holding a ManagedRuntime built from a Layer (not a Layer itself)
  static runtime = ManagedRuntime.make(Layer.succeed(Config, { url: "runtime" }))

  // MUST NOT TRIGGER: static object that groups layers is not itself a Layer (out of scope)
  static layers = {
    config: Layer.succeed(Config, { url: "grouped" })
  }

  // MUST NOT TRIGGER: ambient `declare static` emits no initializer, so nothing ends up in the bundle
  declare static declaredLayer: Layer.Layer<UserRepo>
}

// Effect.Tag service class
export class Notifier extends Effect.Tag("Notifier")<Notifier, {
  readonly notify: (message: string) => Effect.Effect<void>
}>() {
  // MUST TRIGGER: static property whose type is a Layer on an Effect.Tag class
  static Live = Layer.succeed(this, { notify: () => Effect.void })

  // MUST TRIGGER: static arrow function returning a Layer on an Effect.Tag class
  static makeLayer = (prefix: string) =>
    Layer.succeed(this, { notify: (message: string) => Effect.log(prefix + message) })

  // MUST NOT TRIGGER: static Effect, not a Layer
  static ping = Effect.succeed("pong")
}

// MUST NOT TRIGGER (no user-written members): Effect.Service generates `Default` and `DefaultWithoutDependencies`
export class Logger extends Effect.Service<Logger>()("Logger", {
  succeed: { log: (message: string) => Effect.log(message) }
}) {}

// MUST NOT TRIGGER (no user-written members): Effect.Service with dependencies also generates `DefaultWithoutDependencies`
export class Mailer extends Effect.Service<Mailer>()("Mailer", {
  effect: Effect.gen(function*() {
    const logger = yield* Logger
    return { send: (to: string) => logger.log(to) }
  }),
  dependencies: [Logger.Default]
}) {}

// MUST NOT TRIGGER: reading the generated layers at module level
export const MailerLive = Mailer.Default
export const MailerWithoutDependencies = Mailer.DefaultWithoutDependencies

// Effect.Service class with user-written static members
export class Cache extends Effect.Service<Cache>()("Cache", {
  sync: () => ({ get: (key: string) => Effect.succeed(key) })
}) {
  // MUST TRIGGER: user-written test layer on an Effect.Service class
  static Test = Layer.succeed(this, new Cache({ get: (key: string) => Effect.succeed(`test-${key}`) }))

  // MUST TRIGGER: user-written static method returning a Layer on an Effect.Service class
  static layerWith(prefix: string) {
    return Layer.succeed(this, new Cache({ get: (key: string) => Effect.succeed(prefix + key) }))
  }

  // MUST NOT TRIGGER: static constant that is not a Layer
  static readonly maxSize = 100
}

// MUST NOT TRIGGER: the recommended module-level layers, which tree-shake cleanly
export const UserRepoLive = Layer.effect(
  UserRepo,
  Effect.gen(function*() {
    const db = yield* Database
    return { findById: (id: string) => db.query(id).pipe(Effect.as(id)) }
  })
)
export const makeUserRepoLayer = (prefix: string) =>
  Layer.succeed(UserRepo, { findById: (id: string) => Effect.succeed(prefix + id) })

// MUST NOT TRIGGER: static layers on a plain class that is not a service
export class NotAService {
  static layer = Layer.succeed(Config, { url: "plain" })
  static makeLayer = (url: string) => Layer.succeed(Config, { url })
  static layerFor(url: string) {
    return Layer.succeed(Config, { url })
  }
  static get Mock() {
    return Layer.succeed(Config, { url: "mock" })
  }
}

// MUST NOT TRIGGER: a Schema class with a static Layer is not a service class
export class User extends Schema.Class<User>("User")({ id: Schema.String }) {
  static layer = Layer.succeed(Config, { url: "schema" })
}

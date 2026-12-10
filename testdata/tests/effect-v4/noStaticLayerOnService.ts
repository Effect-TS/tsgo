// @effect-diagnostics *:off
// @effect-diagnostics noStaticLayerOnService:warning
import { Context, Effect, Layer, ManagedRuntime, pipe, Schema } from "effect"

export class Database extends Context.Service<Database, {
  readonly query: (sql: string) => Effect.Effect<ReadonlyArray<unknown>>
}>()("Database") {}

export class Config extends Context.Service<Config, {
  readonly url: string
}>()("Config") {}

export class UserRepo extends Context.Service<UserRepo, {
  readonly findById: (id: string) => Effect.Effect<string>
}>()("UserRepo") {
  // MUST TRIGGER: static property whose type is a Layer (Layer.effect with `this`)
  static layer = Layer.effect(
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
  static Live = Layer.effect(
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

  // MUST TRIGGER: static property with a computed name whose value is a Layer
  static ["Computed"] = Layer.succeed(this, { findById: (id: string) => Effect.succeed(id) })

  // MUST TRIGGER: declared union type including undefined, initialized with a Layer
  static Optional: Layer.Layer<UserRepo> | undefined = Layer.succeed(this, { findById: (id: string) => Effect.succeed(id) })

  // MUST TRIGGER: a Layer that provides a different service is still a Layer on a service class
  static ConfigLayer = Layer.succeed(Config, { url: "postgres://localhost" })

  // MUST TRIGGER: Layer.empty is a Layer
  static Empty = Layer.empty

  // MUST TRIGGER: static property whose value is an arrow function returning a Layer
  static makeLayer = (prefix: string) => Layer.succeed(this, { findById: (id: string) => Effect.succeed(prefix + id) })

  // MUST TRIGGER: static property whose value is an arrow function with a block body returning a Layer
  static makeLayerBlock = (prefix: string) => {
    const findById = (id: string) => Effect.succeed(prefix + id)
    return Layer.succeed(UserRepo, { findById })
  }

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

  // MUST TRIGGER: static method with an explicit Layer return type annotation
  static layerWithDatabase(): Layer.Layer<UserRepo, never, Database> {
    return Layer.effect(
      UserRepo,
      Effect.gen(function*() {
        const db = yield* Database
        return { findById: (id: string) => db.query(id).pipe(Effect.as(id)) }
      })
    )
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

  // MUST NOT TRIGGER: static Effect that is not a Layer, even if named like a layer
  static layerEffect = Effect.succeed(1)

  // MUST NOT TRIGGER: static property named `Default` holding a non-Layer value
  static Default = Effect.succeed({ findById: (id: string) => Effect.succeed(id) })

  // MUST NOT TRIGGER: static arrow function returning an Effect, not a Layer
  static findAll = () => Effect.succeed([] as ReadonlyArray<string>)

  // MUST NOT TRIGGER: static method returning an Effect, not a Layer
  static lookup(id: string) {
    return Effect.gen(function*() {
      const repo = yield* UserRepo
      return yield* repo.findById(id)
    })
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

// MUST NOT TRIGGER (no user-written members): Context.Service with a `make` option; the generated `make` is an Effect, not a Layer
export class Clock extends Context.Service<Clock>()("Clock", {
  make: Effect.succeed({ now: () => 0 })
}) {}

// MUST NOT TRIGGER: the generated make is an Effect and has no user-written member node
export class Counter extends Context.Service<Counter>()("Counter", {
  make: Effect.succeed({ next: () => Effect.succeed(1) })
}) {
  // MUST TRIGGER: user-written static layer on a Context.Service built with make (the idiomatic v4 shape)
  static readonly layer = Layer.effect(this, this.make)
}

// MUST NOT TRIGGER: the recommended module-level layers, which tree-shake cleanly
export const UserRepoLayer = Layer.effect(
  UserRepo,
  Effect.gen(function*() {
    const db = yield* Database
    return { findById: (id: string) => db.query(id).pipe(Effect.as(id)) }
  })
)
export const UserRepoTest = Layer.succeed(UserRepo, { findById: (id: string) => Effect.succeed(id) })
export const makeUserRepoLayer = (prefix: string) =>
  Layer.succeed(UserRepo, { findById: (id: string) => Effect.succeed(prefix + id) })
export const ClockLayer = Layer.effect(Clock, Clock.make)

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

class Base {
  readonly name: string = "base"
}

// MUST NOT TRIGGER: static layer on a class extending a non-Effect base class
export class ExtendsPlainBase extends Base {
  static layer = Layer.succeed(Config, { url: "base" })
}

// MUST NOT TRIGGER: a plain holder class whose static is the service tag itself, not a Layer
export class Services {
  static Config = Config
}

// MUST NOT TRIGGER: a Schema class with a static Layer is not a service class
export class User extends Schema.Class<User>("User")({ id: Schema.String }) {
  static layer = Layer.succeed(Config, { url: "schema" })
}

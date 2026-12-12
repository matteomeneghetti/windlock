# Project file schemas

`windlock` manages two YAML files per project, each versioned by its `schema` field:

| File | Version | Definition |
| --- | --- | --- |
| `windlock.lock.yml` | 1 | [`schema/lockfile-v1.json`](../schema/lockfile-v1.json) |
| `windlock.yml` | 1 | [`schema/config-v1.json`](../schema/config-v1.json) |

Go structs in `schema_gen.go` are generated from the current schemas via `go generate ./lockfile` (generator pinned in `generate.go`). Written files include a `# yaml-language-server: $schema=...` header for editor validation.

## Versioning rules

1. `schema` versions the file format. Any field addition, removal, or semantic change bumps it, since decoding is strict and older binaries reject unknown fields.
2. `windlock` reads `[MinSchema, Schema]` for lockfiles and `[MinConfigSchema, ConfigSchema]` for `windlock.yml` (a `windlock.yml` with no `schema` field defaults to 1). Older schemas decode into frozen types in `lockfile/internal/vN` and migrate in memory via pure `migrateN→N+1` functions.
3. Files newer than `Schema` fail asking the user to upgrade `windlock`. Files older than `MinSchema` fail asking the user to rerun `windlock init`.
4. Read-only commands (`sync`, `build`, `flash`, `doctor`) migrate in memory without rewriting the file and print a one-line hint. Mutating commands (`init`, `target add`, ...) write the current schema. A `windlock migrate` command (to rewrite the schema without re-resolving pins) will be added with schema 2.
5. Before 1.0, any release may raise `MinSchema` (with a release note); from 1.0 onward, only major releases may.
6. Released schema files are immutable. `TestReleasedSchemasAreFrozen` checks their SHA-256 hashes. Until `v0.1.0` is tagged, v1 may still be edited in place.

## Bumping a schema version

1. Copy `schema/lockfile-vN.json` to `lockfile-vN+1.json` (or `config-vN.json`) and update `$id`, `schema.const`, and fields.
2. Move vN's generated types into `lockfile/internal/vN` (using the same generator with `-p vN`) and point `generate.go` at vN+1.
3. Bump `Schema` and `SchemaURL` (or `ConfigSchema`/`ConfigSchemaURL`), add the `case N:` decode and migration in `readChecked`, and add a migration test fixture. If `MinSchema` also rises, let `init` replace unreadable older files.
4. Update `orderFields` in `lockfile.go` if field ordering changed.
5. Add an entry below.

## Changelog

- **lockfile 1, config 1** (unreleased): initial versioned formats.

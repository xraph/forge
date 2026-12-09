package typescript

import (
	"fmt"
	"sort"
	"strings"

	"github.com/xraph/forge/internal/client"
)

// OpsManifestGenerator emits src/ops.ts: the data the runtime needs to cache,
// invalidate and bind streams, with no logic in it.
//
// Keeping this a data file rather than generated code is what lets a runtime
// defect be fixed by publishing the runtime instead of regenerating every
// consuming repository.
type OpsManifestGenerator struct{}

func NewOpsManifestGenerator() *OpsManifestGenerator { return &OpsManifestGenerator{} }

// Generate produces ops.ts: the whole-manifest view, self-contained.
//
// Byte-for-byte what it has always emitted, deliberately. The split lives
// entirely in the modules GenerateModules adds beside it -- src/ops/ and the
// three standalone tables -- so this file is pure addition and no consumer
// that imports from './ops' sees a diff, a regeneration or a bundle change.
//
// Self-contained rather than a barrel over those modules, which is what it
// was first built as. A barrel reads better and measured worse: the consumer's
// budget counts the source bytes of every module its entry reaches, and 718
// modules each carrying their own import lines total ~150KB MORE than the one
// file they replaced. Assembling the table from the modules would therefore
// have made the unmigrated import path more expensive than the one it was
// meant to improve on, which is a strange way to deliver a saving.
//
// The duplication is real and is the price: an operation is described here and
// again in its own module. Both come out of writeOperationFields, so there is
// one renderer and the two cannot disagree about an operation -- only about
// whether they both know it exists, which is what the drift check is for.
func (g *OpsManifestGenerator) Generate(spec *client.APISpec, config client.GeneratorConfig) string {
	var buf strings.Builder

	// Whether this run renames anything at all. Everything codec-shaped below
	// -- the two OperationMeta fields, the values emitted into them, and the
	// renaming applied to the entities table -- is gated on it, so a
	// NamingPreserve run with no FieldOverrides emits byte-for-byte what it
	// emitted before any of this existed. That is not merely tidiness: CI
	// byte-diffs this file.
	needsCodecs := codecsNeeded(config)

	// The type is erased and the table is not: ops.ts names every operation
	// anyway, so reading their codecs out of CODECS costs it one import where
	// naming each codec module would have cost it hundreds.
	decodeStreams := needsCodecs && streamsWithCodecs(spec)

	if needsCodecs {
		buf.WriteString("import type { CodecRef } from './codec-runtime';\n")

		// `decode` only when a stream row will call it, so a client of REST
		// operations alone emits the import it always has.
		if decodeStreams {
			buf.WriteString("import { CODECS, decode } from './codecs';\n\n")
		} else {
			buf.WriteString("import { CODECS } from './codecs';\n\n")
		}
	}

	buf.WriteString(g.generateMeta(needsCodecs, anyIdempotent(spec), len(spec.RequestStreams) > 0, anyBinaryResponse(spec)))
	buf.WriteString("\n")

	rows := entityRows(spec, config)

	known := make(map[string]bool, len(rows))
	for _, row := range rows {
		known[row.name] = true
	}

	g.writeSecuritySchemes(&buf, spec)
	g.writeOps(&buf, spec, config, known, needsCodecs)
	g.writeEntities(&buf, rows)
	g.writeStreams(&buf, spec, decodeStreams)

	return buf.String()
}

// GenerateModules produces the tree-shakeable half of the manifest: one module
// per operation, and one per standalone table.
//
// These describe the same operations and the same tables ops.ts does, and
// exist so a consumer can reach ONE of them. `import { entities } from
// './entities'` costs a consumer 9KB where the same binding from './ops' costs
// 184KB, and one operation's module costs a few hundred bytes where the table
// that contains it costs all of them.
//
// Returned as a file map rather than written here so the caller keeps its
// single place that decides what lands on disk.
func (g *OpsManifestGenerator) GenerateModules(
	spec *client.APISpec, config client.GeneratorConfig,
) map[string]string {
	files := make(map[string]string, len(spec.Endpoints)+4)

	// Whether this run renames anything at all. Everything codec-shaped below
	// -- the two OperationMeta fields, the values emitted into them, and the
	// renaming applied to the entities table -- is gated on it, so a
	// NamingPreserve run with no FieldOverrides emits byte-for-byte what it
	// emitted before any of this existed. That is not merely tidiness: CI
	// byte-diffs this file.
	needsCodecs := codecsNeeded(config)

	rows := entityRows(spec, config)

	known := make(map[string]bool, len(rows))
	for _, row := range rows {
		known[row.name] = true
	}

	// The table writers end with the blank line that separates them from the
	// next table inside ops.ts. Emitted as a file of its own that separator is
	// a trailing blank line, so it is trimmed back to the single newline a
	// text file ends with.
	if len(spec.Security) > 0 {
		var buf strings.Builder

		g.writeSecuritySchemes(&buf, spec)
		files["src/security.ts"] = endWithNewline(buf.String())
	}

	// EntityMeta comes from ops.ts, where it is declared, through a type-only
	// import that every bundler erases -- so a consumer that imports this
	// table to union it with another client's carries 9KB and not the 190KB
	// of operations ops.ts also holds. Without the import the emitted file
	// names a type it never brought into scope and does not compile, which no
	// amount of reading the generator would have told us and one tsc run did.
	var entBuf strings.Builder

	entBuf.WriteString("import type { EntityMeta } from './ops';\n\n")
	g.writeEntities(&entBuf, rows)
	files["src/entities.ts"] = endWithNewline(entBuf.String())

	var streamBuf strings.Builder

	// Same gate as ops.ts: the table calls `decode` only when a binding's
	// entity has a codec to decode through.
	decodeStreams := needsCodecs && streamsWithCodecs(spec)
	if decodeStreams {
		streamBuf.WriteString("import { CODECS, decode } from './codecs';\n\n")
	}

	g.writeStreams(&streamBuf, spec, decodeStreams)
	files["src/stream-bindings.ts"] = endWithNewline(streamBuf.String())

	// Over the request streams too, which come after every REST operation, so
	// a stream never renames an existing module.
	naming := newOpModuleNaming(operationKeys(allOperationEndpoints(spec)))

	// The codec modules' own names, not ones rendered here from the id. The
	// codec writer deduplicates filenames case-insensitively and identifiers
	// exactly, so a stem rendered straight from the id names a file that
	// was never written whenever two schemas differ only by case.
	var codecNaming codecModuleNaming
	if needsCodecs {
		codecNaming = codecModuleNamingFor(spec, config)
	}

	for i := range spec.Endpoints {
		var buf strings.Builder

		// A type-only import, which every bundler erases before the module
		// graph is built, so naming ops.ts here does NOT drag the whole table
		// into a bundle that wanted one operation. That is what lets the
		// interface be declared once, in ops.ts, instead of copied into a
		// module of its own.
		buf.WriteString("import type { OperationMeta } from '../ops';\n")

		// Only this operation's codecs, by name, so the module carries about a
		// kilobyte of the document's 333 rather than all of it.
		for _, codecID := range operationCodecIDs(&spec.Endpoints[i], needsCodecs) {
			fmt.Fprintf(&buf, "import { %s } from '../codecs/%s';\n",
				codecNaming.constName(codecID), codecNaming.file(codecID))
		}

		buf.WriteString("\n")
		fmt.Fprintf(&buf, "export const %s = {\n", naming.consts[i])
		writeOperationFields(&buf, &spec.Endpoints[i], spec, config, known, needsCodecs, "  ", codecNaming.constName)
		buf.WriteString("} as const satisfies OperationMeta;\n")

		files["src/ops/"+naming.files[i]+".ts"] = buf.String()
	}

	for i := range spec.RequestStreams {
		rs := &spec.RequestStreams[i]
		n := len(spec.Endpoints) + i

		var buf strings.Builder

		buf.WriteString("import type { OperationMeta } from '../ops';\n")

		if codecID := requestStreamRow(rs, needsCodecs).BodyCodec; codecID != "" {
			fmt.Fprintf(&buf, "import { %s } from '../codecs/%s';\n",
				codecNaming.constName(codecID), codecNaming.file(codecID))
		}

		buf.WriteString("\n")
		fmt.Fprintf(&buf, "export const %s = {\n", naming.consts[n])
		writeRequestStreamFields(&buf, rs, needsCodecs, "  ", codecNaming.constName)
		buf.WriteString("} as const satisfies OperationMeta;\n")

		files["src/ops/"+naming.files[n]+".ts"] = buf.String()
	}

	return files
}

// generateMeta renders the two interfaces the manifest is typed against.
//
// Its own function only so Generate reads as the four tables it writes. The
// per-operation modules do not get a copy: they import the type from './ops'
// with `import type`, which every bundler erases, so naming it costs them
// nothing and there is one declaration rather than two that could drift.
func (g *OpsManifestGenerator) generateMeta(needsCodecs, idempotent, streams, binary bool) string {
	var buf strings.Builder

	buf.WriteString(`/**
 * Operation manifest.
 *
 * Generated. Entity identity was resolved in Go against the response schema, so
 * the runtime never has to guess which field identifies a record -- the class of
 * guess that, made wrong on a type carrying both an id and a tenant id, keys two
 * tenants' records to one cache entry.
 */

export interface OperationMeta {
  readonly method: string;
  readonly path: string;
  /** The entity this operation's cache contract is about. */
  readonly entity?: string;
  /**
   * The typename of the response document itself -- of its ELEMENTS when the
   * response is a bare array -- which is what indexes the entities table below.
   *
   * Not interchangeable with the entity field above. On a paginated read the
   * two differ: entity is 'Order' while rootType is 'PageOrder'. Normalizing
   * such a response against 'Order' would read Order's field edges against an
   * envelope's properties and descend into nothing.
   */
  readonly rootType?: string;
  /** Milliseconds the client considers this operation's result fresh. */
  readonly staleTime?: number;
  readonly provides: readonly string[];
  readonly invalidates: readonly string[];
  /**
   * Keys into securitySchemes below, so an AuthProvider can attach exactly
   * the credential this operation declared instead of blanketing every
   * request with every credential the document happens to carry.
   */
  readonly security?: readonly string[];
`)

	// The codec ids ride on OperationMeta rather than on a table of their own
	// because the runtime's REST transport drives the generated
	// `HTTPClient#request`, not the typed per-endpoint methods -- those take
	// positional, per-endpoint parameters no generic caller holding only an
	// OperationMeta can fill. OperationMeta is already the complete
	// generation-time description of one operation the runtime is handed
	// (method, path, entity, rootType, cache tags); a codec id is another
	// per-operation fact resolved in Go by exactly the same pass, so putting
	// it anywhere else would mean the transport needing a second lookup keyed
	// by the operation it already holds. rest.go writes the SAME ids into the
	// typed methods' RequestConfig from the same resolvers
	// (requestBodyCodecRef/responseCodecRef), which is what makes the two call
	// paths agree instead of contradicting the generated types.
	if needsCodecs {
		buf.WriteString(`  /**
   * Schema id (a key into src/codecs.ts's CODECS table) that renames this
   * operation's JSON request body from its TypeScript shape to the wire shape.
   *
   * Present only when the endpoint's request body is application/json AND
   * resolves to a named component schema -- the same condition under which the
   * generated typed method sets RequestConfig.bodyCodec, because both come
   * from the same resolver.
   */
  readonly bodyCodec?: CodecRef;
  /** The same, for decoding a JSON response back into its TypeScript shape. */
  readonly responseCodec?: CodecRef;
`)
	}

	// Declared only when an operation carries it, so a client with no
	// idempotent route emits the interface it always did.
	if idempotent {
		buf.WriteString(`  /**
   * The route is served behind Forge's idempotency middleware, so an offline
   * outbox may replay this write after an uncertain outcome.
   */
  readonly idempotent?: boolean;
`)
	}

	// Declared only when an operation carries it, like idempotent.
	if binary {
		buf.WriteString(`  /**
   * Media type essences this operation declares as file downloads (a binary
   * string schema) although the content-type rule would read them as JSON or
   * text: an XLIFF or CSV export. A caller holding only this manifest passes it
   * to HTTPClient#request as RequestConfig.binaryResponseTypes, which then
   * returns such a response as a Blob, as the typed method does. Absent on
   * every other operation.
   */
  readonly binaryResponseTypes?: readonly string[];
`)
	}

	// Declared only when a request stream exists, so every other client emits
	// the interface it always did.
	if streams {
		buf.WriteString(`  /**
   * 'sse' marks a request stream: an operation answered as server-sent events,
   * sent with streamRequest or bound with requestStream from
   * @forge-go/client-core, or called as the RESTClient method of the same name.
   * Never a query or a mutation, and never cached.
   */
  readonly stream?: 'sse';
  /** The event names the stream declares. A server may still send others. */
  readonly events?: readonly string[];
`)
	}

	buf.WriteString(`}

/**
 * A row with no idField is a signpost, not a record: an envelope, or a hop
 * between two entities. It is walked for its fields and never stored.
`)

	// Why the property names in this table are the CLIENT-side ones, not the
	// wire ones, whenever anything renames: the runtime normalizes a response
	// that `decode` has already renamed. A table still naming `order_number`
	// against a payload carrying `orderNumber` does not fail loudly -- a type
	// whose id field is absent simply is not an entity -- so the cache would
	// quietly stop caching. Wrong casing is visible; silent non-normalization
	// is not, which is why this half and the codec ids above are one change.
	if needsCodecs {
		buf.WriteString(` *
 * The property names below -- idField, and the KEYS of fields -- are the
 * client-side names this client's field naming produces, because that is what
 * the decoded payload actually carries. The VALUES of fields are typenames,
 * which are not field names and are never renamed.
`)
	}

	buf.WriteString(` */
export interface EntityMeta {
  readonly idField?: string;
  readonly fields?: Readonly<Record<string, string>>;
}
`)

	return buf.String()
}

// entityRow is one line of the `entities` table: an entity, or a type that only
// routes typenames onward.
type entityRow struct {
	name    string
	idField string
	fields  map[string]string
}

// entityRows merges the spec's entities and routing types into the single table
// the runtime reads, sorted by typename.
//
// One table because the runtime has one question -- "given this typename, where
// do I descend and what identifies it" -- and the answer for a routing type is
// just that second half being empty. The two are kept apart in Go, where
// `spec.Entities[name]` is read as "is this an entity"; they are disjoint by
// construction there, so no name can arrive here twice.
//
// Go randomises map iteration and this file is byte-diffed by CI, so the sort
// is load-bearing rather than cosmetic.
//
// EntityRef.IDField and the KEYS of EntityRef.Fields arrive here as verbatim
// wire names -- they trace back to schema.Properties keys, i.e. pre-rename --
// and are renamed here, through tsFieldName, into the names the DECODED
// payload carries. See renameEntityField for why that must happen in the same
// change that lets the runtime decode at all.
func entityRows(spec *client.APISpec, config client.GeneratorConfig) []entityRow {
	rows := make([]entityRow, 0, len(spec.Entities)+len(spec.RoutingTypes))

	for _, table := range []map[string]*client.EntityRef{spec.Entities, spec.RoutingTypes} {
		for name, ref := range table {
			if ref == nil {
				continue
			}

			rows = append(rows, entityRow{
				name:    name,
				idField: renameEntityField(name, ref.IDField, config),
				fields:  renameEntityFields(name, ref.Fields, config),
			})
		}
	}

	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })

	return rows
}

// renameEntityField resolves one wire property name of typeName into the
// client-side name the decoded payload carries.
//
// tsFieldName -- the SAME function generator.go renders every interface
// property through and codecs.go builds every codec entry from -- is what
// does the work, deliberately rather than a second copy of the camel/pascal/
// snake rule here. A second implementation of a naming rule is how the two
// drift, and a drift between the codec table and this one is invisible: the
// normalizer would look for a field the payload does not have, decide the type
// is not an entity, and store nothing, with no error anywhere.
//
// typeName is passed as tsFieldName's schema-name argument because an entity's
// typename IS its component-schema name -- the same id codecIDFor derives for
// that schema's own properties -- so a schema-scoped FieldOverrides entry
// ("Order.order_number") reaches the codec table and this table identically,
// which is the only way they can stay in step.
//
// An empty wireName means "this row has no identity" (an envelope, or a hop
// between entities) and is returned untouched rather than handed to
// tsFieldName, whose FieldOverrides lookup would otherwise consult the
// meaningless key "Order.".
func renameEntityField(typeName, wireName string, config client.GeneratorConfig) string {
	if wireName == "" {
		return ""
	}

	return tsFieldName(typeName, wireName, config)
}

// renameEntityFields renames the KEYS of a field-edge map and copies its
// VALUES verbatim.
//
// The asymmetry is the whole point. A key is a JSON property of typeName and
// gets renamed with everything else the payload carries; a value is a
// TYPENAME -- the name of another row in this very table, and of a generated
// TypeScript interface -- which is not a field name at all. Renaming a value
// would point the edge at a table key that does not exist ("Order.customer ->
// customer" instead of "Customer"), breaking the entities lookup outright for
// every nested entity.
//
// Returns nil for an empty input so writeEntities' `len(row.fields) > 0` check
// still omits the key entirely rather than emitting `fields: {}`.
func renameEntityFields(typeName string, fields map[string]string, config client.GeneratorConfig) map[string]string {
	if len(fields) == 0 {
		return nil
	}

	renamed := make(map[string]string, len(fields))
	for wireName, targetTypeName := range fields {
		renamed[renameEntityField(typeName, wireName, config)] = targetTypeName
	}

	return renamed
}

// renameDerivedIDTags rewrites the one cache tag whose placeholder is a
// schema property name -- the item tag DeriveTags builds as
// `Type:{IDField}` -- into the client-side name, for the same reason
// entityRows renames idField.
//
// The runtime resolves a `provides` template against the request arguments
// and then the RESPONSE (see resolveTags/QueryRegistry#settle), and the
// response it is handed is the one the codec already decoded. A template
// still saying `{order_number}` against a payload carrying `orderNumber`
// resolves to nothing, the query is registered under no item tag at all, and
// a later write to that order invalidates nothing -- the same silent
// stops-caching failure a wire-named idField causes, one table over.
//
// The rewrite is deliberately an EXACT match against the tag DeriveTags
// would have produced for this endpoint's entity, not a general pass over
// every placeholder. A route may declare arbitrary templates
// (`Customer:{req.customerId}`, `Shipment:{res.shipment.id}`), whose
// segments name properties of types this function has no way to resolve; a
// general rewrite would have to guess a namespace per segment, and guessing
// wrong here produces a tag that silently matches nothing. Matching only the
// derived form renames exactly what the generator itself wrote and leaves
// every hand-declared template alone. A declared template that happens to be
// byte-identical to the derived one means the same thing anyway.
//
// Under NamingPreserve with no FieldOverrides the replacement equals the
// original, so this is an identity pass and the emitted bytes do not change.
func renameDerivedIDTags(tags []string, entity *client.EntityRef, config client.GeneratorConfig) []string {
	if entity == nil || entity.IDField == "" || len(tags) == 0 {
		return tags
	}

	derived := entity.Type + ":{" + entity.IDField + "}"
	renamed := entity.Type + ":{" + renameEntityField(entity.Type, entity.IDField, config) + "}"

	if derived == renamed {
		return tags
	}

	out := make([]string, len(tags))

	for i, tag := range tags {
		if tag == derived {
			out[i] = renamed
		} else {
			out[i] = tag
		}
	}

	return out
}

// writeSecuritySchemes emits the securitySchemes table: every scheme the
// document declares, described once and referenced from operations by key.
//
// Normalized rather than inlined per operation, for the same reason the
// entities table is its own table: repeating four fields across two hundred
// operations is bundle weight for data that never varies. An operation
// carries only the scheme keys; an AuthProvider looks the rest up here.
//
// Omitted entirely -- not emitted as `{}` -- when the document declares no
// schemes, matching how writeEntities and writeStreams treat their own empty
// case: bytes for a table nothing will ever look up.
//
// spec.Security arrives already sorted by Key (the parser and introspector
// both guarantee it), so this walks it as-is rather than sorting again or
// ranging a map -- either of which would either be redundant or reintroduce
// the nondeterminism the upstream sort exists to remove.
func (g *OpsManifestGenerator) writeSecuritySchemes(buf *strings.Builder, spec *client.APISpec) {
	if len(spec.Security) == 0 {
		return
	}

	buf.WriteString("/**\n")
	buf.WriteString(" * Every security scheme the document declares, described once.\n")
	buf.WriteString(" *\n")
	buf.WriteString(" * Normalized rather than inlined per operation, for the same reason\n")
	buf.WriteString(" * `entities` is its own table: repeating four fields across two hundred\n")
	buf.WriteString(" * operations is bundle weight for data that never varies. An operation\n")
	buf.WriteString(" * carries the keys; an AuthProvider looks them up here.\n")
	buf.WriteString(" */\n")
	buf.WriteString("export const securitySchemes = {\n")

	for _, s := range spec.Security {
		fmt.Fprintf(buf, "  %s: { type: %s", tsKey(s.Key), tsString(s.Type))

		// in/name are meaningless for http and oauth2 schemes, and scheme is
		// meaningless for apiKey -- each is emitted only when the document
		// actually populated it, so a bearer scheme reads as `{ type: 'http',
		// scheme: 'bearer' }` rather than trailing empty-string fields.
		if s.In != "" {
			fmt.Fprintf(buf, ", in: %s", tsString(s.In))
		}

		if s.ParamName != "" {
			fmt.Fprintf(buf, ", name: %s", tsString(s.ParamName))
		}

		if s.Scheme != "" {
			fmt.Fprintf(buf, ", scheme: %s", tsString(s.Scheme))
		}

		buf.WriteString(" },\n")
	}

	buf.WriteString("} as const;\n\n")
}

// operationSecurityKeys flattens an endpoint's security requirements into the
// scheme keys `security` carries, sorted and deduplicated.
//
// A requirement's own Scopes are dropped here: this table exists to let an
// AuthProvider attach a credential, not to answer capability questions, and
// the scope-aware view of the same data already lives in capabilities.ts.
// Two SecurityRequirement entries naming the same scheme with different
// scopes -- a legal OpenAPI OR-of-scope-sets -- would otherwise emit the key
// twice, so the map dedupes before sorting.
func operationSecurityKeys(reqs []client.SecurityRequirement) []string {
	if len(reqs) == 0 {
		return nil
	}

	seen := make(map[string]bool, len(reqs))

	keys := make([]string, 0, len(reqs))
	for _, req := range reqs {
		if req.SchemeName == "" || seen[req.SchemeName] {
			continue
		}

		seen[req.SchemeName] = true

		keys = append(keys, req.SchemeName)
	}

	sort.Strings(keys)

	return keys
}

// writeOps emits the operation table in endpoint order.
//
// That order is only deterministic because both IR builders now walk paths in
// sorted order and methods in a fixed order (see sortedPathKeys/orderedPathOps
// in package client). They used to range straight over the spec's path map and
// over a `methods` map, so two parses of the same file produced two different
// endpoint orders and this file churned on every regeneration -- which is
// precisely what a CI drift check reports as a diff.
func (g *OpsManifestGenerator) writeOps(
	buf *strings.Builder, spec *client.APISpec, config client.GeneratorConfig,
	known map[string]bool, needsCodecs bool,
) {
	buf.WriteString("export const ops = {\n")

	keys := operationKeys(spec.Endpoints)

	for i := range spec.Endpoints {
		fmt.Fprintf(buf, "  %s: {\n", tsKey(keys[i]))
		writeOperationFields(buf, &spec.Endpoints[i], spec, config, known, needsCodecs, "    ", tableCodecRef)
		buf.WriteString("  },\n")
	}

	// Request streams after every REST operation, so adding one never moves
	// an existing row.
	for i, key := range requestStreamKeys(spec) {
		fmt.Fprintf(buf, "  %s: {\n", tsKey(key))
		writeRequestStreamFields(buf, &spec.RequestStreams[i], needsCodecs, "    ", tableCodecRef)
		buf.WriteString("  },\n")
	}

	buf.WriteString("} as const satisfies Record<string, OperationMeta>;\n\n")
}

// writeOperationFields emits the body of one OperationMeta, one field per
// line, indented by indent.
//
// Extracted from the table writer so the per-operation module in src/ops/ and
// the assembled table in ops.ts cannot describe the same operation
// differently. They no longer both render it -- only this does, and the table
// now holds a reference -- but the extraction is what made that possible.
func writeOperationFields(
	buf *strings.Builder, ep *client.Endpoint, spec *client.APISpec, config client.GeneratorConfig,
	known map[string]bool, needsCodecs bool, indent string, codecRef func(string) string,
) {
	writeOperationRow(buf, operationRow(ep, spec, config, known, needsCodecs), indent, codecRef)

	// The same list the typed method puts on its RequestConfig, for a generic
	// caller that builds the config from this manifest. (client-core's
	// RestTransport does not forward it yet; its size budget has no room.)
	// Dropped when empty, like idempotent. Not part of TableOp: the parity tables describe the cache
	// contract, and this is a decoding hint only the TypeScript runtime reads.
	if binary := binaryResponseMediaTypes(ep, spec); len(binary) > 0 {
		fmt.Fprintf(buf, "%sbinaryResponseTypes: %s,\n", indent, tsStringArray(binary))
	}
}

// writeOperationRow renders a resolved row, one field per line. Shared by REST
// operations and request streams, which resolve their rows differently.
func writeOperationRow(buf *strings.Builder, row client.TableOp, indent string, codecRef func(string) string) {
	fmt.Fprintf(buf, "%smethod: %s,\n", indent, tsString(row.Method))
	fmt.Fprintf(buf, "%spath: %s,\n", indent, tsString(row.Path))

	if row.Entity != "" {
		fmt.Fprintf(buf, "%sentity: %s,\n", indent, tsString(row.Entity))
	}

	if row.RootType != "" {
		fmt.Fprintf(buf, "%srootType: %s,\n", indent, tsString(row.RootType))
	}

	fmt.Fprintf(buf, "%sprovides: %s,\n", indent, tsStringArray(row.Provides))
	fmt.Fprintf(buf, "%sinvalidates: %s,\n", indent, tsStringArray(row.Invalidates))

	// Unlike provides/invalidates above, which always emit `[]` when
	// empty, an unsecured operation drops the field entirely: bundle
	// weight for a lookup an AuthProvider would run and find empty on
	// every one of the (usually many) unauthenticated operations.
	if len(row.Security) > 0 {
		fmt.Fprintf(buf, "%ssecurity: %s,\n", indent, tsStringArray(row.Security))
	}

	// Dropped when undeclared, following `security` rather than
	// `provides`/`invalidates`, which always emit `[]`. An operation that
	// declares nothing must produce the bytes it produced before this field
	// existed, because CI byte-diffs ops.ts.
	if row.StaleTime > 0 {
		fmt.Fprintf(buf, "%sstaleTime: %d,\n", indent, row.StaleTime)
	}

	// Dropped when false for the same reason as staleTime: an operation that
	// is not behind the idempotency middleware emits the bytes it always did.
	if row.Idempotent {
		fmt.Fprintf(buf, "%sidempotent: true,\n", indent)
	}

	// The codec itself, not its id. fetch.ts reads this straight off the
	// request config now, because the runtime it imports has no table to
	// resolve an id against.
	if row.BodyCodec != "" {
		fmt.Fprintf(buf, "%sbodyCodec: %s,\n", indent, codecRef(row.BodyCodec))
	}

	if row.ResponseCodec != "" {
		fmt.Fprintf(buf, "%sresponseCodec: %s,\n", indent, codecRef(row.ResponseCodec))
	}
}

// operationRow resolves every value one OperationMeta carries. The renderer
// above and the parity tables (tables.go) both read it, so what ops.ts says
// and what forge-tables.json says about an operation are the same values.
//
// The method is upper-cased, whatever case the document spells it in: the
// runtimes key the cache by it and compare it against GET and HEAD.
//
// rootType is kept only when the entities table has a row for it: the
// runtime's only use for it is to index that table, and a lookup that misses
// descends with no typename, exactly as an absent field does. Tags are
// renamed for the same reason the entities table is: declared templates
// through the schema graph (renameDeclaredTags), the derived item tag by
// exact match (renameDerivedIDTags). The codec ids come from the same
// resolvers rest.go uses; their warnings are reported there, once.
func operationRow(
	ep *client.Endpoint, spec *client.APISpec, config client.GeneratorConfig,
	known map[string]bool, needsCodecs bool,
) client.TableOp {
	row := client.TableOp{
		Method:     strings.ToUpper(ep.Method),
		Path:       ep.Path,
		StaleTime:  ep.StaleTime,
		Idempotent: ep.Idempotent,
		Security:   operationSecurityKeys(ep.Security),
		Provides: renameDerivedIDTags(
			renameDeclaredTags(ep.CacheTags.Provides, ep, spec, config), ep.Entity, config),
		Invalidates: renameDerivedIDTags(
			renameDeclaredTags(ep.CacheTags.Invalidates, ep, spec, config), ep.Entity, config),
	}

	if ep.Entity != nil {
		row.Entity = ep.Entity.Type
	}

	if known[ep.RootType] {
		row.RootType = ep.RootType
	}

	if needsCodecs {
		row.BodyCodec, _ = requestBodyCodecRef(ep)
		row.ResponseCodec, _ = responseCodecRef(ep)
	}

	return row
}

// anyIdempotent reports whether any operation is behind the idempotency
// middleware, which is the only case OperationMeta declares the field.
func anyIdempotent(spec *client.APISpec) bool {
	for i := range spec.Endpoints {
		if spec.Endpoints[i].Idempotent {
			return true
		}
	}

	return false
}

// writeEntities emits the typename-to-metadata table, sorted by typename.
//
// Each entry carries the id field, and -- when the type has any -- the
// property-to-typename edges the runtime descends through to normalize a
// nested entity. Both are omitted rather than emitted empty. `fields: {}` would
// say in more bytes what an absent key already says; an absent `idField` says
// something stronger, that this row is an envelope or an intermediate hop and
// has no identity to be stored under, which is why it is a legal row rather
// than a malformed one.
//
// The property names inside `fields` are sorted for the same reason the rows
// are: Go randomises map iteration, and this file is byte-diffed by CI, so an
// unsorted walk reports a spurious change on every run.
func (g *OpsManifestGenerator) writeEntities(buf *strings.Builder, rows []entityRow) {
	buf.WriteString("export const entities = {\n")

	for _, row := range rows {
		fmt.Fprintf(buf, "  %s: {", tsKey(row.name))

		parts := make([]string, 0, 2)
		if row.idField != "" {
			parts = append(parts, "idField: "+tsString(row.idField))
		}

		if len(row.fields) > 0 {
			parts = append(parts, "fields: "+tsFieldMap(row.fields))
		}

		if len(parts) > 0 {
			buf.WriteString(" " + strings.Join(parts, ", ") + " ")
		}

		buf.WriteString("},\n")
	}

	buf.WriteString("} as const satisfies Record<string, EntityMeta>;\n\n")
}

// tsFieldMap renders a property-to-typename map as an object literal with its
// keys in sorted order.
func tsFieldMap(fields map[string]string) string {
	props := make([]string, 0, len(fields))
	for prop := range fields {
		props = append(props, prop)
	}

	sort.Strings(props)

	parts := make([]string, 0, len(props))
	for _, prop := range props {
		parts = append(parts, fmt.Sprintf("%s: %s", tsKey(prop), tsString(fields[prop])))
	}

	return "{ " + strings.Join(parts, ", ") + " }"
}

// streamsWithCodecs reports whether any stream binding names an entity the
// codec table can decode: a component schema, whose codec id is its name.
func streamsWithCodecs(spec *client.APISpec) bool {
	for _, bindings := range streamBindingSets(spec) {
		for _, b := range bindings {
			if spec.Schemas[b.EntityType] != nil {
				return true
			}
		}
	}

	return false
}

// streamBindingSets returns every endpoint's bindings, whichever transport
// carries them.
func streamBindingSets(spec *client.APISpec) [][]client.StreamBinding {
	sets := make([][]client.StreamBinding, 0, len(spec.WebSockets)+len(spec.SSEs))

	for i := range spec.WebSockets {
		sets = append(sets, spec.WebSockets[i].StreamBindings)
	}

	for i := range spec.SSEs {
		sets = append(sets, spec.SSEs[i].StreamBindings)
	}

	for i := range spec.WebTransports {
		sets = append(sets, spec.WebTransports[i].StreamBindings)
	}

	return sets
}

// writeStreams emits channel bindings from WebSocket, SSE and WebTransport endpoints.
//
// With decode set, a row whose entity is a component schema carries the
// entity's codec, so the runtime decodes a frame the way it decodes a
// response before normalizing it. Without it -- `preserve` naming, or an
// entity no component describes -- the row is what it always was, and the
// runtime writes the frame as the wire spelled it.
func (g *OpsManifestGenerator) writeStreams(buf *strings.Builder, spec *client.APISpec, decode bool) {
	buf.WriteString("export const streams = [\n")

	for _, row := range streamRows(spec, decode) {
		buf.WriteString("  {\n")
		fmt.Fprintf(buf, "    kind: %s,\n", tsString(row.Kind))
		fmt.Fprintf(buf, "    channel: %s,\n", tsString(row.Channel))

		if row.Kind == "duplex" {
			// A duplex channel: the client speaks on it and no entity stands
			// behind it.
			fmt.Fprintf(buf, "    send: %s,\n", tsString(row.Send))
			fmt.Fprintf(buf, "    receive: %s,\n", tsString(row.Receive))
			buf.WriteString("  },\n")

			continue
		}

		fmt.Fprintf(buf, "    message: %s,\n", tsString(row.Message))
		fmt.Fprintf(buf, "    entity: %s,\n", tsString(row.Entity))
		fmt.Fprintf(buf, "    intent: %s,\n", tsString(row.Intent))
		fmt.Fprintf(buf, "    invalidates: %s,\n", tsStringArray(row.Invalidates))

		if row.Decode != "" {
			// Typed, because the table is `as const` with no contextual
			// type to infer the parameter from, and an implicit `any`
			// does not compile under the generated package's strictness.
			fmt.Fprintf(buf, "    decode: (payload: unknown) => decode(payload, %s),\n",
				tableCodecRef(row.Decode))
		}

		buf.WriteString("  },\n")
	}

	buf.WriteString("] as const;\n")
}

// streamRows lists the stream table's rows in emitted order: entity bindings
// sorted by channel path, then duplex channels sorted by path. With decode
// set, a row whose entity is a component schema names that schema's codec,
// so the runtime decodes a frame the way it decodes a response.
//
// A duplex row is derived from the declared operations alone, so the backend
// needs no extension key for a channel it already describes as send and
// receive.
func streamRows(spec *client.APISpec, decode bool) []client.TableStream {
	type channel struct {
		path     string
		bindings []client.StreamBinding
	}

	channels := make([]channel, 0, len(spec.WebSockets)+len(spec.SSEs))
	duplexes := make([]client.TableStream, 0)

	for i := range spec.WebSockets {
		ws := &spec.WebSockets[i]

		if b := ws.StreamBindings; len(b) > 0 {
			channels = append(channels, channel{ws.Path, b})

			continue
		}

		if ws.SendSchema == nil || ws.ReceiveSchema == nil {
			continue
		}

		send, receive := duplexMessageNames(ws.Metadata)
		duplexes = append(duplexes, client.TableStream{Kind: "duplex", Channel: ws.Path, Send: send, Receive: receive})
	}

	for i := range spec.SSEs {
		if b := spec.SSEs[i].StreamBindings; len(b) > 0 {
			channels = append(channels, channel{spec.SSEs[i].Path, b})
		}
	}

	for i := range spec.WebTransports {
		if b := spec.WebTransports[i].StreamBindings; len(b) > 0 {
			channels = append(channels, channel{spec.WebTransports[i].Path, b})
		}
	}

	sort.SliceStable(channels, func(i, j int) bool { return channels[i].path < channels[j].path })
	sort.SliceStable(duplexes, func(i, j int) bool { return duplexes[i].Channel < duplexes[j].Channel })

	rows := make([]client.TableStream, 0, len(channels)+len(duplexes))

	for _, ch := range channels {
		for _, b := range ch.bindings {
			row := client.TableStream{
				Kind:        "entity",
				Channel:     ch.path,
				Message:     b.Message,
				Entity:      b.EntityType,
				Intent:      string(b.Intent),
				Invalidates: b.Invalidates,
			}

			if decode && spec.Schemas[b.EntityType] != nil {
				row.Decode = b.EntityType
			}

			rows = append(rows, row)
		}
	}

	return append(rows, duplexes...)
}

// duplexMessageNames picks the lowest-sorted message name for each direction,
// the same first-message tie-break applyOperationMessages uses for directional
// schemas, so the output is stable across runs.
func duplexMessageNames(metadata map[string]any) (string, string) {
	names, _ := metadata["messages"].(map[string]string)
	send, receive := "", ""

	for _, name := range sortedKeys(names) {
		switch names[name] {
		case "send":
			if send == "" {
				send = name
			}
		case "receive":
			if receive == "" {
				receive = name
			}
		}
	}

	return send, receive
}

// tsString renders a single-quoted TypeScript string literal.
//
// Escaping is not paranoia: a path or tag reaching the file unescaped closes the
// literal and the generated module stops parsing, which surfaces as a build
// error in a file nobody wrote by hand.
func tsString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`, "\r", `\r`)

	return "'" + r.Replace(s) + "'"
}

// tsStringArray renders a string array literal.
func tsStringArray(items []string) string {
	if len(items) == 0 {
		return "[]"
	}

	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, tsString(item))
	}

	return "[" + strings.Join(parts, ", ") + "]"
}

// tsMember renders a member access on object.
//
// tsKey is correct for an object-literal key but NOT after a dot: every key it
// renders is quoted, and `ops.'getManifest'` is a syntax error. A key that is
// not a bare identifier could not be dotted anyway, so this asks
// isBareIdentifier directly rather than inferring the answer from what tsKey
// returned -- the renderer no longer distinguishes the two cases, and a
// predicate that reads its answer out of a formatting decision breaks the
// moment that decision changes, which is exactly what happened here.
func tsMember(object, key string) string {
	if isBareIdentifier(key) {
		return object + "." + key
	}

	return object + "[" + tsString(key) + "]"
}

// tsKey renders an object key. Every key is quoted, including one that would
// parse bare.
//
// TypeScript accepts `getManifest:` and requires `'schema.datasets.list':`, and
// following that rule emits a table whose keys come out in two shapes decided
// by the source operation id. The generated tables are read by machines as well
// as compilers -- a coverage checker, a codegen step, an audit script -- and a
// consumer that learns the quoted shape from a service whose ids are all dotted
// silently parses zero rows out of one whose ids are camelCase. It reads as an
// empty service rather than as a broken parser, which is the wrong thing to be
// debugging.
//
// One shape costs a few bytes and some redundant quotes. It buys a table that
// can be parsed by a single rule.
//
// Note that .prettierrc sets quoteProps: "preserve" for the same reason: its
// default is "as-needed", which strips these quotes back off on the first
// format and reinstates the two shapes. See GeneratePrettierConfig.
func tsKey(s string) string {
	return tsString(s)
}

// isBareIdentifier reports whether s can appear after a dot, unquoted.
//
// Deliberately conservative: it accepts the ASCII identifier characters and
// nothing else. TypeScript's real grammar admits Unicode identifiers and this
// rejects them, which costs a bracket access on a key that could have been
// dotted and is never wrong in the other direction.
//
// Reserved words are not excluded because they do not need to be: `ops.default`
// is legal property access in every TypeScript version this generates for.
func isBareIdentifier(s string) bool {
	if s == "" {
		return false
	}

	for i, r := range s {
		valid := r == '_' || r == '$' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(i > 0 && r >= '0' && r <= '9')
		if !valid {
			return false
		}
	}

	return true
}

// tableCodecRef renders a codec reference for the whole-table view, which
// reads it out of CODECS rather than naming a module.
func tableCodecRef(codecID string) string {
	return "CODECS[" + tsString(codecID) + "]"
}

// operationCodecIDs returns the codec ids one operation names, deduplicated
// and sorted.
//
// An operation names at most two, and they are frequently the same id on a
// round trip that echoes its own resource back, which is the only reason this
// dedupes at all: importing one binding twice does not compile.
func operationCodecIDs(ep *client.Endpoint, needsCodecs bool) []string {
	if !needsCodecs {
		return nil
	}

	seen := map[string]bool{}

	if codecID, _ := requestBodyCodecRef(ep); codecID != "" {
		seen[codecID] = true
	}

	if codecID, _ := responseCodecRef(ep); codecID != "" {
		seen[codecID] = true
	}

	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}

	sort.Strings(out)

	return out
}

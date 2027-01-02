BEGIN TRANSACTION;
CREATE TABLE bundle_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE input_files (path TEXT PRIMARY KEY, digest TEXT NOT NULL, chars INTEGER NOT NULL);
CREATE TABLE sources (id TEXT PRIMARY KEY, kind TEXT NOT NULL, locator TEXT NOT NULL, title TEXT, retrieved_at TEXT, content_hash TEXT NOT NULL, authority TEXT NOT NULL, metadata_json TEXT);
CREATE TABLE entities (id TEXT PRIMARY KEY, type TEXT NOT NULL, label TEXT NOT NULL, normalized_label TEXT NOT NULL, status TEXT NOT NULL);
CREATE TABLE entity_aliases (entity_id TEXT NOT NULL REFERENCES entities(id), alias TEXT NOT NULL);
CREATE TABLE entity_external_ids (entity_id TEXT NOT NULL REFERENCES entities(id), scheme TEXT NOT NULL, value TEXT NOT NULL);
CREATE TABLE entity_attributes (entity_id TEXT NOT NULL REFERENCES entities(id), key TEXT NOT NULL, value_json TEXT);
CREATE TABLE assertions (id TEXT PRIMARY KEY, subject_id TEXT NOT NULL REFERENCES entities(id), predicate TEXT NOT NULL, object_kind TEXT NOT NULL, object_entity_id TEXT REFERENCES entities(id), object_value_json TEXT, object_datatype TEXT, object_unit TEXT, object_language TEXT, confidence REAL NOT NULL, status TEXT NOT NULL, valid_from TEXT, valid_to TEXT, recorded_at TEXT NOT NULL, rule TEXT);
CREATE TABLE assertion_evidence (assertion_id TEXT NOT NULL REFERENCES assertions(id), source_id TEXT NOT NULL REFERENCES sources(id), locator TEXT NOT NULL, quote TEXT, extraction_method TEXT NOT NULL, extractor TEXT NOT NULL);
CREATE TABLE identity_decisions (id TEXT PRIMARY KEY, left_entity_id TEXT NOT NULL REFERENCES entities(id), right_entity_id TEXT NOT NULL REFERENCES entities(id), decision TEXT NOT NULL, confidence REAL NOT NULL, review_required INTEGER NOT NULL, supporting_json TEXT, conflicting_json TEXT);
CREATE TABLE validation_issues (id TEXT PRIMARY KEY, severity TEXT NOT NULL, rule TEXT NOT NULL, target_kind TEXT NOT NULL, target_id TEXT NOT NULL, message TEXT NOT NULL, suggested_correction TEXT, automatic_correction_safe INTEGER NOT NULL);
CREATE TABLE schema_proposals (id TEXT PRIMARY KEY, term_kind TEXT NOT NULL, term TEXT NOT NULL, definition TEXT NOT NULL, reason TEXT NOT NULL, status TEXT NOT NULL, domain_json TEXT, range_json TEXT, examples_json TEXT, possible_equivalents_json TEXT);
INSERT INTO bundle_meta VALUES ('schema_version', 'boru-kg/1');
INSERT INTO bundle_meta VALUES ('generated_at', '2026-08-07T00:00:00Z');
INSERT INTO bundle_meta VALUES ('input_digest_algorithm', 'fnv64');
INSERT INTO bundle_meta VALUES ('input_digest_combined', '5080857150884980354');
INSERT INTO input_files VALUES ('../AGENTS.md', '5394817525729245870', 37974);
INSERT INTO input_files VALUES ('../CLI.md', '3517770061608278522', 88361);
INSERT INTO input_files VALUES ('../README.md', '4424483858203713788', 19472);
INSERT INTO input_files VALUES ('../STYLE-GUIDE.md', '8760304484427580303', 16194);
INSERT INTO input_files VALUES ('../design/ADR-004-REFINEMENT.0.md', '400739462606610008', 20687);
INSERT INTO input_files VALUES ('../design/BORU-INFOVIEW.0.md', '2090869893701264049', 24408);
INSERT INTO input_files VALUES ('../design/BORU-SCRY.0.md', '4996225539337074850', 17839);
INSERT INTO input_files VALUES ('../design/BORU-VIZ.0.md', '6406208676812601227', 26043);
INSERT INTO input_files VALUES ('../design/CANON-ROUNDTRIP.0.md', '1353161920241380593', 7262);
INSERT INTO input_files VALUES ('../design/CLI-BASE-LAYER.0.md', '8828383695659704632', 368153);
INSERT INTO input_files VALUES ('../design/COMPILER-LANE-REMOVAL.0.md', '4421532214787615649', 16131);
INSERT INTO input_files VALUES ('../design/CONTENT-ADDRESSING.0.md', '164439942193108923', 19058);
INSERT INTO input_files VALUES ('../design/CORE-TS-DIVERGENCES.1.md', '6728885229572724599', 22881);
INSERT INTO input_files VALUES ('../design/DECLARATIVE-GRAMMAR.0.md', '3568725845044312494', 3448);
INSERT INTO input_files VALUES ('../design/DIAGNOSTIC-VALUES.0.md', '1744818756133586638', 6687);
INSERT INTO input_files VALUES ('../design/FN-VALUE-OPEN-WORK.0.md', '5821700511353302967', 32797);
INSERT INTO input_files VALUES ('../design/FUNCTION-VALUE-SCOPE.0.md', '3999631646381324727', 73928);
INSERT INTO input_files VALUES ('../design/GO-TS-PARITY.0.md', '8569249688411132336', 39327);
INSERT INTO input_files VALUES ('../design/HOT-CODE-LOADING.0.md', '824864518838398683', 19169);
INSERT INTO input_files VALUES ('../design/INTERPRETER-PERF-HANDOVER.0.md', '1560819766753754988', 26350);
INSERT INTO input_files VALUES ('../design/MODULE-VIEWS.0.md', '8344661709665474072', 22352);
INSERT INTO input_files VALUES ('../design/NUR-ARCHIVE.0.md', '6572386957341211724', 183945);
INSERT INTO input_files VALUES ('../design/PAREN-RESTEP-RULE.0.md', '6362463872929681453', 16140);
INSERT INTO input_files VALUES ('../design/RELOAD-INVALIDATION.0.md', '1312490503778053452', 25101);
INSERT INTO input_files VALUES ('../design/SESSION-HANDOVER.0.md', '7183302569240128348', 3436);
INSERT INTO input_files VALUES ('../design/STATE-MACHINES.0.md', '3758526191898595228', 90469);
INSERT INTO input_files VALUES ('../design/VALUE-NO-COPY.0.md', '7301909439401638682', 61682);
INSERT INTO input_files VALUES ('../design/WIRE-IDENTITY.0.md', '3855025497964210495', 3585);
INSERT INTO input_files VALUES ('../design/legacy/BASIC-CHECK-CUT.0.ignore', '2999343245563700976', 8203);
INSERT INTO input_files VALUES ('../design/legacy/COMPILE-DECLARATION-MODEL.0.ignore', '5471579664599608073', 28469);
INSERT INTO input_files VALUES ('../design/legacy/CORE-TS-COVERAGE.0.ignore', '5035147551064830801', 10419);
INSERT INTO input_files VALUES ('../design/legacy/ENG-COVERAGE-PARITY.0.ignore', '9166176367028368975', 20202);
INSERT INTO input_files VALUES ('../design/legacy/FN-OUTPUT-SIG.0.ignore', '5680123931664569575', 11346);
INSERT INTO input_files VALUES ('../design/legacy/FULL-COMPILATION-ASSESSMENT.0.ignore', '5273309529523977744', 38332);
INSERT INTO input_files VALUES ('../design/legacy/FULL-COMPILATION-HANDOFF.0.ignore', '2985849997997276570', 1030758);
INSERT INTO input_files VALUES ('../design/legacy/FULL-COMPILATION-REPLAN.0.ignore', '2996764963638601533', 30544);
INSERT INTO input_files VALUES ('../design/legacy/FULL-COMPILATION-REVIEW.0.ignore', '542536140079291977', 47255);
INSERT INTO input_files VALUES ('../design/legacy/FULL-COMPILATION.0.ignore', '3277397549771875776', 258354);
INSERT INTO input_files VALUES ('../design/legacy/GO-MODULE-GRAPH.0.ignore', '1660294992940470352', 28818);
INSERT INTO input_files VALUES ('../design/legacy/HANDLER-MIGRATION-LINE.0.ignore', '5774651396100651588', 18879);
INSERT INTO input_files VALUES ('../design/legacy/HIGHER-ORDER-FUNCTIONS.0.ignore', '3451511449387220089', 88514);
INSERT INTO input_files VALUES ('../design/legacy/LANG-ENG-CONTENT-AUDIT.0.ignore', '6553854310083659527', 43036);
INSERT INTO input_files VALUES ('../design/legacy/NUR-ROUND6-HANDOVER.0.ignore', '8014059356792532768', 14152);
INSERT INTO input_files VALUES ('../design/legacy/NUR-RUN-HANDOFF.0.ignore', '2640723508142864479', 280357);
INSERT INTO input_files VALUES ('../design/legacy/O1-RELITIGATION.0.ignore', '490005561253846997', 11876);
INSERT INTO input_files VALUES ('../design/legacy/ROOT-MODULE-FEASIBILITY.0.ignore', '7261423727769978687', 6321);
INSERT INTO input_files VALUES ('../design/legacy/TS-PARITY-AUDIT.0.ignore', '2607459948929922084', 6455);
INSERT INTO input_files VALUES ('../design/legacy/TYPE-REPRESENTATION.0.ignore', '8325290123298438161', 11319);
INSERT INTO input_files VALUES ('../design/legacy/TYPE-REPRESENTATION.1.ignore', '8512126231640574787', 31258);
INSERT INTO input_files VALUES ('../design/legacy/VOXGIG-BORU-HANDOVER.0.ignore', '6535089044425083822', 27423);
INSERT INTO input_files VALUES ('../design/legacy/checker-compiler-completeness-review.0.ignore', '5006798924669363812', 44251);
INSERT INTO input_files VALUES ('../go.work', '7467125621423882922', 679);
INSERT INTO input_files VALUES ('<go tree: modules + packages>', '7351362692806134122', 1167);
INSERT INTO input_files VALUES ('<go.mod facts: basic/go>', '5607323354053219592', 125);
INSERT INTO input_files VALUES ('<go.mod facts: calc/go>', '1404005790752578511', 124);
INSERT INTO input_files VALUES ('<go.mod facts: check/go>', '4300320419537019926', 82);
INSERT INTO input_files VALUES ('<go.mod facts: cmd/go>', '1242230230402239376', 382);
INSERT INTO input_files VALUES ('<go.mod facts: core/go>', '7140380130053613653', 40);
INSERT INTO input_files VALUES ('<go.mod facts: editors/tree-sitter/bindings/go>', '8084729025295978536', 46);
INSERT INTO input_files VALUES ('<go.mod facts: examples/go>', '2912411896525985244', 434);
INSERT INTO input_files VALUES ('<go.mod facts: host/go>', '1475571893865007925', 249);
INSERT INTO input_files VALUES ('<go.mod facts: host/term/go>', '1046850802220641278', 169);
INSERT INTO input_files VALUES ('<go.mod facts: lang/go>', '8062845948849187243', 525);
INSERT INTO input_files VALUES ('<go.mod facts: parser/go>', '169438972264310199', 83);
INSERT INTO input_files VALUES ('<go.mod facts: praxis/go>', '9074622495212958777', 299);
INSERT INTO input_files VALUES ('<go.mod facts: praxis/sdk/go>', '6670929029711969743', 298);
INSERT INTO input_files VALUES ('<go.mod facts: praxis/sqlite/go>', '6848467675390947634', 259);
INSERT INTO input_files VALUES ('<go.mod facts: pure/format/go>', '2209742063710822386', 214);
INSERT INTO input_files VALUES ('<go.mod facts: pure/go>', '5456013434488717637', 166);
INSERT INTO input_files VALUES ('<go.mod facts: pure/query/go>', '64966977007273921', 213);
INSERT INTO input_files VALUES ('<go.mod facts: test/go>', '667844445989026558', 519);
INSERT INTO input_files VALUES ('<go.mod facts: test/solardemo>', '7428748878139125520', 47);
INSERT INTO input_files VALUES ('<go.mod facts: test/specfix>', '505309287054365071', 171);
INSERT INTO input_files VALUES ('<go.mod facts: tools/puritygate>', '1664599687538051023', 49);
INSERT INTO input_files VALUES ('<go.mod facts: tools/vetcopies>', '4274848809397154137', 48);
INSERT INTO input_files VALUES ('<go.mod facts: wpg>', '2968202315823409099', 161);
INSERT INTO input_files VALUES ('project/boru-project.jsonic', '7144660030663374480', 116638);
INSERT INTO sources VALUES ('src:adr-004-refinement', 'text', 'design/ADR-004-REFINEMENT.0.md', 'ADR-004 refinement — argument-handling categories', NULL, 'adr-004-refinement-2026-08-15', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:agents', 'text', 'AGENTS.md', 'AGENTS.md agent guide', NULL, 'agents-2026-07', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:audit', 'text', 'design/legacy/LANG-ENG-CONTENT-AUDIT.0.ignore', 'lang/eng content audit — ADR-012 evidence', NULL, 'audit-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:basic-check-cut', 'text', 'design/legacy/BASIC-CHECK-CUT.0.ignore', 'removing basic''s dependency on check', NULL, 'basic-check-cut-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:boru-infoview', 'text', 'design/BORU-INFOVIEW.0.md', 'boru infoview proposal — the stack at the cursor', NULL, 'boru-infoview-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:boru-scry', 'text', 'design/BORU-SCRY.0.md', 'boru:scry introspection-as-data proposal', NULL, 'boru-scry-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:boru-viz', 'text', 'design/BORU-VIZ.0.md', 'boru:viz diagram source generation proposal', NULL, 'boru-viz-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:canon-roundtrip', 'text', 'design/CANON-ROUNDTRIP.0.md', 'CANON-ROUNDTRIP — canon always round-trips', NULL, 'canon-roundtrip-2026-08-15', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:cli-base-layer', 'text', 'design/CLI-BASE-LAYER.0.md', 'the ruled plan for boru as a base layer for command-line tools: the rulings, the modules divided by effect, the purity rule and its gate, the host embedding API and REPL, the kernel''s bounds, the one release and the work list', NULL, 'cli-base-layer-2026-12-03', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:cli-md', 'text', 'CLI.md', 'CLI.md subcommand reference', NULL, 'cli-md-2026-09-19', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:compile-declaration-model', 'text', 'design/legacy/COMPILE-DECLARATION-MODEL.0.ignore', 'the compile declaration model: one general solution, or fifteen special cases?', NULL, 'compile-declaration-model-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:compiler-lane-removal', 'text', 'design/COMPILER-LANE-REMOVAL.0.md', 'the 2026-10-16 removal of the compiler lane: what went, why behaviour did not change, the residue to prune', NULL, 'compiler-lane-removal-2026-10-16', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:completeness-review', 'text', 'design/legacy/checker-compiler-completeness-review.0.ignore', 'Type checker + bytecode compiler — completeness review', NULL, 'completeness-review-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:content-addressing', 'text', 'design/CONTENT-ADDRESSING.0.md', 'content addressing: identity by hash, and what it would actually take', NULL, 'content-addressing-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:core-ts-coverage', 'text', 'design/legacy/CORE-TS-COVERAGE.0.ignore', 'core/ts coverage program', NULL, 'core-ts-coverage-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:core-ts-divergences', 'text', 'design/CORE-TS-DIVERGENCES.1.md', '135 measured core-level Go/TS divergences', NULL, 'core-ts-divergences-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:coverage-parity', 'text', 'design/legacy/ENG-COVERAGE-PARITY.0.ignore', 'eng standalone coverage-parity program', NULL, 'coverage-parity-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:decl-grammar', 'text', 'design/DECLARATIVE-GRAMMAR.0.md', 'declarative grammar artifact for both parser twins', NULL, 'decl-grammar-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:diagnostic-values', 'text', 'design/DIAGNOSTIC-VALUES.0.md', 'diagnostic values: a diagnostic names the values it is about', NULL, 'diagnostic-values-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:fn-output-sig', 'text', 'design/legacy/FN-OUTPUT-SIG.0.ignore', 'fn output sig: the output slot is types, and only types', NULL, 'fn-output-sig-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:fn-value-open-work', 'text', 'design/FN-VALUE-OPEN-WORK.0.md', 'function values: the open work, re-measured', NULL, 'fn-value-open-work-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:full-compilation', 'text', 'design/legacy/FULL-COMPILATION.0.ignore', 'full compilation: the total lowering design', NULL, 'full-compilation-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:full-compilation-assessment', 'text', 'design/legacy/FULL-COMPILATION-ASSESSMENT.0.ignore', 'full compilation: progress assessment and forecast', NULL, 'full-compilation-assessment-2026-09-14', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:full-compilation-handoff', 'text', 'design/legacy/FULL-COMPILATION-HANDOFF.0.ignore', 'full compilation: handoff for the bind-twin line', NULL, 'full-compilation-handoff-2026-08-30', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:full-compilation-replan', 'text', 'design/legacy/FULL-COMPILATION-REPLAN.0.ignore', 'full compilation — re-planned and re-estimated after the velocity work', NULL, 'full-compilation-replan-2026-09-18', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:full-compilation-review', 'text', 'design/legacy/FULL-COMPILATION-REVIEW.0.ignore', 'full compilation — the plan re-examined: realism, strategy, algorithm', NULL, 'full-compilation-review-2026-09-17', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:function-value-scope', 'text', 'design/FUNCTION-VALUE-SCOPE.0.md', 'function value scope: where a fn value''s free words resolve', NULL, 'function-value-scope-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:go-module-graph', 'text', 'design/legacy/GO-MODULE-GRAPH.0.ignore', 'Go module graph and per-module coverage, measured', NULL, 'go-module-graph-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:go-tree', 'api', 'workspace tree', 'Go package discovery (filesystem walk)', NULL, 'go-tree', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:go-ts-parity', 'text', 'design/GO-TS-PARITY.0.md', 'full functional parity on core, parser and basic', NULL, 'go-ts-parity-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:go-work', 'text', 'go.work', 'Go workspace file', NULL, 'go-work', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:basic-go', 'text', 'basic/go/go.mod', 'basic/go go.mod', NULL, 'gomod-basic-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:calc-go', 'text', 'calc/go/go.mod', 'calc/go go.mod', NULL, 'gomod-calc-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:check-go', 'text', 'check/go/go.mod', 'check/go go.mod', NULL, 'gomod-check-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:cmd-go', 'text', 'cmd/go/go.mod', 'cmd/go go.mod', NULL, 'gomod-cmd-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:core-go', 'text', 'core/go/go.mod', 'core/go go.mod', NULL, 'gomod-core-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:editors-tree-sitter-bindings-go', 'text', 'editors/tree-sitter/bindings/go/go.mod', 'editors/tree-sitter/bindings/go go.mod', NULL, 'gomod-editors-tree-sitter-bindings-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:examples-go', 'text', 'examples/go/go.mod', 'examples/go go.mod', NULL, 'gomod-examples-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:host-go', 'text', 'host/go/go.mod', 'host/go go.mod', NULL, 'gomod-host-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:host-term-go', 'text', 'host/term/go/go.mod', 'host/term/go go.mod', NULL, 'gomod-host-term-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:lang-go', 'text', 'lang/go/go.mod', 'lang/go go.mod', NULL, 'gomod-lang-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:parser-go', 'text', 'parser/go/go.mod', 'parser/go go.mod', NULL, 'gomod-parser-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:praxis-go', 'text', 'praxis/go/go.mod', 'praxis/go go.mod', NULL, 'gomod-praxis-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:praxis-sdk-go', 'text', 'praxis/sdk/go/go.mod', 'praxis/sdk/go go.mod', NULL, 'gomod-praxis-sdk-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:praxis-sqlite-go', 'text', 'praxis/sqlite/go/go.mod', 'praxis/sqlite/go go.mod', NULL, 'gomod-praxis-sqlite-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:pure-format-go', 'text', 'pure/format/go/go.mod', 'pure/format/go go.mod', NULL, 'gomod-pure-format-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:pure-go', 'text', 'pure/go/go.mod', 'pure/go go.mod', NULL, 'gomod-pure-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:pure-query-go', 'text', 'pure/query/go/go.mod', 'pure/query/go go.mod', NULL, 'gomod-pure-query-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:test-go', 'text', 'test/go/go.mod', 'test/go go.mod', NULL, 'gomod-test-go', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:test-solardemo', 'text', 'test/solardemo/go.mod', 'test/solardemo go.mod', NULL, 'gomod-test-solardemo', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:test-specfix', 'text', 'test/specfix/go.mod', 'test/specfix go.mod', NULL, 'gomod-test-specfix', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:tools-puritygate', 'text', 'tools/puritygate/go.mod', 'tools/puritygate go.mod', NULL, 'gomod-tools-puritygate', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:tools-vetcopies', 'text', 'tools/vetcopies/go.mod', 'tools/vetcopies go.mod', NULL, 'gomod-tools-vetcopies', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:gomod:wpg', 'text', 'wpg/go.mod', 'wpg go.mod', NULL, 'gomod-wpg', 'primary', '{
  "derived_from": "code",
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:handler-migration-line', 'text', 'design/legacy/HANDLER-MIGRATION-LINE.0.ignore', 'the handler-migration line — a second session''s brief', NULL, 'handler-migration-line-2026-09-17', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:higher-order-functions', 'text', 'design/legacy/HIGHER-ORDER-FUNCTIONS.0.ignore', 'higher-order functions: an empirical capability audit', NULL, 'higher-order-functions-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:hot-code-loading', 'text', 'design/HOT-CODE-LOADING.0.md', 'hot code loading: the mechanism report and reload design', NULL, 'hot-code-loading-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:interpreter-perf-handover', 'text', 'design/INTERPRETER-PERF-HANDOVER.0.md', 'handover of the interpreter-performance sessions (#532, #533, and the 2026-10-17 dispatch-cost work) and the Value no-copy review: the interpreter line''s plan and the levers left, the state at stop, the open decisions, the follow-ups, the saved inventories, patches and probe corpora', NULL, 'interpreter-perf-handover-2026-10-09', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:module-views', 'text', 'design/MODULE-VIEWS.0.md', 'module-provided views and widgets proposal', NULL, 'module-views-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:nur-archive', 'text', 'design/NUR-ARCHIVE.0.md', 'the Non-Uniformity Register''s archive: fixed records'' full bodies, split out of NUR.md', NULL, 'nur-archive-2026-09-27', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:nur-round6-handover', 'text', 'design/legacy/NUR-ROUND6-HANDOVER.0.ignore', 'handover of the NUR rounds, stopped mid round 6: the open records, the saved patches, how a round was run', NULL, 'nur-round6-handover-2026-10-05', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:nur-run-handoff', 'text', 'design/legacy/NUR-RUN-HANDOFF.0.ignore', 'the reverse-order NUR run: its handoff log, split out of the full-compilation handoff', NULL, 'nur-run-handoff-2026-09-26', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:o1-relitigation', 'text', 'design/legacy/O1-RELITIGATION.0.ignore', 'O1: re-litigating the NUR101 / NUR078 rulings', NULL, 'o1-relitigation-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:paren-restep-rule', 'text', 'design/PAREN-RESTEP-RULE.0.md', 'the paren re-step rule — what actually decides place-vs-apply', NULL, 'paren-restep-rule-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:readme', 'text', 'README.md', 'boru README', NULL, 'readme-2026-07', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:reload-invalidation', 'text', 'design/RELOAD-INVALIDATION.0.md', 'reload invalidation: hot reload with transparent compilation at zero hot-path cost', NULL, 'reload-invalidation-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:root-module', 'text', 'design/legacy/ROOT-MODULE-FEASIBILITY.0.ignore', 'root module below core and parser, measured', NULL, 'root-module-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:session-handover', 'text', 'design/SESSION-HANDOVER.0.md', 'session handover for the interpreter project', NULL, 'session-handover-2026-10-16', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:state-machines', 'text', 'design/STATE-MACHINES.0.md', 'general-purpose state machines: the boru:state module', NULL, 'state-machines-2026-08-14', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:style-guide', 'text', 'STYLE-GUIDE.md', 'boru style guide: house style for boru source', NULL, 'style-guide-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:ts-parity-audit', 'text', 'design/legacy/TS-PARITY-AUDIT.0.ignore', 'parser twin parity audit', NULL, 'ts-parity-audit-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:type-node-fusion', 'text', 'design/legacy/TYPE-REPRESENTATION.1.ignore', 'One object, one seam — the type-node fusion design', NULL, 'type-node-fusion-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:type-representation-audit', 'text', 'design/legacy/TYPE-REPRESENTATION.0.ignore', 'What a type name denotes — a representation audit', NULL, 'type-representation-audit-2026-08', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:value-no-copy', 'text', 'design/VALUE-NO-COPY.0.md', 'the Value no-copy policy: impact, refactor plan and performance estimate', NULL, 'value-no-copy-2026-10-09', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:voxgig-boru-handover', 'text', 'design/legacy/VOXGIG-BORU-HANDOVER.0.ignore', 'handover of the voxgig-boru libraries on main: the interpreter-entry census, the defects found, the saved patches', NULL, 'voxgig-boru-handover-2026-10-05', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO sources VALUES ('src:wire-identity', 'text', 'design/WIRE-IDENTITY.0.md', 'Wire identity across product renames', NULL, 'wire-identity-2026-09-14', 'primary', '{
  "repository": "boru-lang/boru"
}');
INSERT INTO entities VALUES ('ent:Concept:2039420555596601682', 'Concept', 'secrets vault', 'secrets vault', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Concept:2039420555596601682', 'role', 'encrypted API-key / token store, driven by the boru vault subcommand');
INSERT INTO entities VALUES ('ent:Concept:3854395902791518463', 'Concept', 'boru language', 'boru language', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Concept:3854395902791518463', 'paradigm', 'concatenative, typed, word-based');
INSERT INTO entities VALUES ('ent:Concept:4587555710592773395', 'Concept', 'Forward arguments', 'forward arguments', 'accepted');
INSERT INTO entities VALUES ('ent:Concept:4841193570246608846', 'Concept', 'Value stack', 'value stack', 'accepted');
INSERT INTO entities VALUES ('ent:Concept:5837115061456563631', 'Concept', 'boru describe discovery', 'boru describe discovery', 'accepted');
INSERT INTO entities VALUES ('ent:Concept:6094411313845087998', 'Concept', 'vault wire protocol', 'vault wire protocol', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Concept:6094411313845087998', 'role', 'read-only, HashiCorp-style HTTP API for secret provision (boru vault serve), authenticated by capability tokens');
INSERT INTO entities VALUES ('ent:Concept:7376417356888575267', 'Concept', 'Executable language spec', 'executable language spec', 'accepted');
INSERT INTO entities VALUES ('ent:Document:1091391126198004904', 'Document', 'pure/format/go/README.md', 'pure/format/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:1104253780949538907', 'Document', 'design/legacy/FULL-COMPILATION-ASSESSMENT.0.ignore', 'design/legacy/full-compilation-assessment.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:1104253780949538907', 'role', 'the dated (2026-09-14) progress assessment and forecast for the full-compilation project, measured on main at c34a2fb (increment 59) rather than transcribed from the design''s status lines: it separates the two progress curves the project has — the corpus SAMPLE (frontier ledger 127 -> 29, interp-entry census 184 -> 28 in seventeen days) and the gate INVENTORY the mission is actually defined against (92 MarkUncompilable sites of 96, 114 undeclared handlers of 114, 5 defers of 5 across 17 vmDefer sites, 281 unattributed engine entries under a 505 ceiling never lowered, OpFallback and the drift window and BORU_COMPILE_FALLBACK all live, OpCollect and OpDispatchGeneric declared nowhere) — and reads the stage table against the tree (0-2 landed, 3 mostly, 4 half: twins flipped and the dispatch half unbuilt, 5 in narrow form, 6 started by rows, 7-9 not started). It classifies the remaining 29 ledger rows and 28 census rows by mechanism and reach (about 20 row-level, about 25 needing a Stage 5 or 7 slice, about 12 structural), gives calibrated probabilities per end state (corpus-native with rulings roughly 70% within a month and 90% by year end; T1 + T2 as written under 5% within a month, about 25% by year end, about 55% eventually; with an amended carve-out list 45% by year end), and sizes the remaining effort in session-days (18-33 to corpus-native with rulings, a further 65-115 to T1 + T2 with carve-outs, against about 20 spent). Its recommendations: rule O2, O4 and the attributed set in writing; build the generic lane''s first executing slice on the k pair next; stop taking rows whose fix is a Stage 5 or 7 slice as row-level increments; assign every refusal site a disposition in one census pass; fence the registry at the spawn seam; keep the one-in-seven negative-result rate; refresh this note at the end of each tier');
INSERT INTO entities VALUES ('ent:Document:1344160336771235777', 'Document', 'EXPLANATION.md', 'explanation.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:151563006077061819', 'Document', 'design/legacy/COMPILE-DECLARATION-MODEL.0.ignore', 'design/legacy/compile-declaration-model.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:151563006077061819', 'role', 'the proposal for what a word must tell the bytecode recorder, measured rather than argued: boru already has TWO general solutions — interpreter islands (OpFallback), used at scale then ratcheted to islandCeiling 0, and a CompileEffect taxonomy that grew to fifteen flags to replace them. The measurement (declaration counts taken from CompileEffect ASSIGNMENTS, not identifier occurrences, after a first draft inflated every row with the flags own comments): CompileExecutesBody has ZERO declaration sites, a dead member of a vocabulary that only grows; four further per-slot fields carry compile-relevant facts (CallableSpec, FnInertArgs, FnDataArgs, StoredBodies); 153 ledgered frontier rows of which ~43 are fn-value shapes and ~36 provenance, frontier-hof-audit.tsv alone 65 or 43% of the ledger; and SEVEN rows that compile and answer correctly but are ledgered as failures purely because the program embeds an island. The diagnosis: CompileDefault = 0 is not an absence of information but the substantive claim that the handler re-steps fn operands on the tape, false for most words that receive one, and the flags are a patch set withdrawing it one word at a time — the same defect three times (var, service/add, boru:fn-util). The proposal: collapse the ten operand-facing flags to three orthogonal per-position facts (tapeBound, the representation needed, the env where names resolve — the last already reasoned about at emit.go:4827 with no field to hold it), subject to four constraints verified in review (tapeBound must be tri-state because Go zero-values a bool to the PERMISSIVE answer, needs must be a set because stored-body words accept RawTokens OR CompiledUnit, env must be derived per slot because is and as are None where parselang is not, and cross-field validity must be asserted because independence increases the expressible states); and let an island carry a result contract, which is an extension of dynOutNativeOK and ReturnsFn rather than a new mechanism, since an island output already HAS provenance and only lacks a type. What it explicitly does not claim: boru:fn-util is NOT the demonstrator — its rows refuse in resolveDynamicApply on the NUR101 application model, not on an island result type; the benefit of typed islands is unmeasurable until the islandCeiling ban lifts, since no frontier row cites the downstream-of-dynamic refusal; the ~36 provenance rows are a separate axis; and two lanes that must agree is a bug detector, NUR101 having been found BY the disagreement with the compiled lane correct');
INSERT INTO entities VALUES ('ent:Document:1661432640943029033', 'Document', 'design/legacy/TS-PARITY-AUDIT.0.ignore', 'design/legacy/ts-parity-audit.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:1661432640943029033', 'role', 'the parser twin parity audit: the render defects the stream oracle found, the parser/spec corpus that replaced the self-referential battery, and the open divergences');
INSERT INTO entities VALUES ('ent:Document:1850714206785125371', 'Document', 'design/legacy/HIGHER-ORDER-FUNCTIONS.0.ignore', 'design/legacy/higher-order-functions.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:1850714206785125371', 'role', 'the empirical audit of higher-order support and combinator expressibility, run against a built binary rather than read from the design notes (a POINT-IN-TIME report, 2026-08-19): what was actually built and run — SKI with I derived as S K K, BCKW, U-combinator anonymous recursion, Church numerals and pairs, CPS, a parser-combinator library, closures over fn-locals that outlive their scope — and the one construction that resisted every spelling, Church and/or; a capability comparison against Haskell, Scheme, JavaScript and Factor; and the call-vs-value gotcha cluster that only surfaces once a function value flows through a PARAMETER: a bare name calls where /r refused so no name-based read was total over both kinds — CLOSED by the 2026-08-19 /r->/v rename that made the value read total (NUR085, retired), the four code-body iterators taking a Function callback over a Map but not a List where filter takes both (NUR086), a branch-local def lost to the checker after a Function-parameter call so boru run refuses a working program (NUR087), the capitalised-name predicate-type collision, the context-dependent application of a paren-collapsed function, and the confirmation that NUR073 reproduces with the PLAIN default invocation siding with the compiler while -no-compile disagrees, exit 0 both ways');
INSERT INTO entities VALUES ('ent:Document:1883819548225057950', 'Document', 'check/go/README.md', 'check/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:1913611373576952100', 'Document', 'design/STATE-MACHINES.0.md', 'design/state-machines.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:1913611373576952100', 'role', 'the design RFC for general-purpose state machines: a mixed Go+boru boru:state module (definition/bindings/snapshot split, pure step, thirteen-item semantic freeze, in-definition input classification via classes:/classify:, state_* check diagnostics, service and process hosts) and the argued decision to add words, not syntax — revised against Noble''s Forth FSM paper for the tabular lineage the statechart survey had missed');
INSERT INTO entities VALUES ('ent:Document:203047846460430642', 'Document', 'design/DECLARATIVE-GRAMMAR.0.md', 'design/declarative-grammar.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:203047846460430642', 'role', 'the shared declarative tabnas grammar artifact (parser/go/grammar.json): contract, loader pair, and the batch-migration state');
INSERT INTO entities VALUES ('ent:Document:203462101593576208', 'Document', 'design/VALUE-NO-COPY.0.md', 'design/value-no-copy.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:203462101593576208', 'role', 'the review of the maintainer''s 2026-10-09 policy that Value structures are never copied and may be modified in situ, written before any code changed: the policy is three changes in one sentence (a representation change, since core.Value is a 104-byte struct go vet counts 15,235 non-test single-value copies of, bulk slice copies on top; a storage change, since the per-occurrence state a copy protects must move from the shared value into the slot that holds it; and a language change for list and map value semantics), the seven hazard classes in-situ writes would hit, the design the plan converges on (an immutable shared value, an occurrence record in each slot, contents constructed per evaluation), a phased plan with a go vet no-copy ratchet, the five decisions it needed (made on 2026-10-12: a new container sharing its elements is construction, lists and maps keep value semantics, phase 4 is decided on phase 3''s numbers, the sanctioned copies are approved as written, type Type = Value stays), and the estimate: copy and zero routines are 23-25% of CPU on both lanes, pointer receivers alone gave 11%, phases 1-3 are estimated at 20-30%, and a heap-allocated pointer representation measured 2.7x slower than today on a copy-dominated loop. Its companions are VALUE-NO-COPY-EXCEPTIONS.0.md (the sanctioned copies) and VALUE-NO-COPY-MEASUREMENTS.0.md');
INSERT INTO entities VALUES ('ent:Document:2072292866942232780', 'Document', 'core/go/README.md', 'core/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:208373100487963948', 'Document', 'design/PAREN-RESTEP-RULE.0.md', 'design/paren-restep-rule.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:208373100487963948', 'role', 'the measured statement of when a paren-collapsed function is PLACED and when it is re-stepped into a CALL, superseding NUR101''s 2026-08-26 place-uniformly ruling whose premise it falsifies. The rule: a Function a paren placed is re-stepped exactly when it leads TWO OR MORE survivors of an enclosing group that closes with a paren rewind — a user paren, an fn frame, or an if/for/do body — while the program top level, list literals and map literals do not rewind; placement is the one-survivor case and the enclosing group is a SECOND decision taken one paren out, not a context that modifies the first. The ruling had been implemented by deleting fnReturnPark''s survivor-count clause on the reasoning that the count was never the right question; it is, and deleting it turned (x:Integer => [x mul 2] 5) from 10 into fn (Integer) 5 and broke seven suites. The defect was the COMPILER''S, in both directions, and there were five silent miscompiles: (mk 1) 2 and (mk2 5) 10 applied what the interpreter places, while [((mk 1) 2)] and two if-arm shapes placed what it applies — ((mk 1) 2) compiling correctly at the top level only by ACCIDENT, because the outer paren collapses and the pair reaches the program residual where the carrier arm applies it. The fix is a matched PAIR of records taken at the collapse, the last moment the two spellings are distinguishable — ParenPlacedFnIDs and the new ParenReSteppedFnIDs — read by the residual lowering, the branch-arm merge and the list-literal assembly, which is what lets [(mk 1) 2] keep compiling while [((mk 1) 2)], byte-identical in its elements, refuses. Value divergences on the 16-shape probe: five to zero. Also the finding of how they survived a 100%-covered parity suite (NUR106): Stage J flipped lang.Run to the compiled path and 75 parity assertions across five files still read it as their interpreter oracle, comparing the compiled lane against itself; the sweep to RunInterp surfaced NUR107 on the very test that had pinned that claim as non-reproducing');
INSERT INTO entities VALUES ('ent:Document:2131831812786897008', 'Document', 'design/legacy/ENG-COVERAGE-PARITY.0.ignore', 'design/legacy/eng-coverage-parity.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:2131831812786897008', 'role', 'the standalone 100%/100% coverage program for the retired eng/go module and its TS twin: the ratcheting gate floors, the gap inventories, and the staged plans; core/go''s own gate (make cover-gate-core) is at 100');
INSERT INTO entities VALUES ('ent:Document:2168448879393025844', 'Document', 'design/BORU-VIZ.0.md', 'design/boru-viz.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:2168448879393025844', 'role', 'the boru:viz proposal: pure diagram-source generation (Mermaid + DOT, D2 later) from arbitrary data structures — code generation only, written in boru, with the shared graph/tree/trace/schema contract its §3 pins for boru:scry and every other producer');
INSERT INTO entities VALUES ('ent:Document:2308799538575712501', 'Document', 'design/CORE-TS-DIVERGENCES.1.md', 'design/core-ts-divergences.1.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:2308799538575712501', 'role', 'the ten classes of measured core/go-vs-core/ts divergence behind core/spec/divergent.tsv, why the 1808-row crossdiff was blind to all of them, and the hit rate that makes the uncovered surface the place to look');
INSERT INTO entities VALUES ('ent:Document:2617474075383556899', 'Document', 'design/legacy/FULL-COMPILATION-HANDOFF.0.ignore', 'design/legacy/full-compilation-handoff.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:2617474075383556899', 'role', 'the RUNNING LOG of the bind-twin line (FULL-COMPILATION.0.md §6.5), recording state and measurement rather than restating design, and appended to as work lands so an earlier section''s dated figures stand beside the later one that overtook them — because what a measurement said BEFORE a fix is half of why the fix is what it is. The twins are LANDED AND FLIPPED (2026-09-01/02): rollback-and-replay is the only regime, the keep-installs path is deleted, and the rollback base rides with the Program (EmitState.BindRegistry snapshots at its first bind, Finalize stamps ReplayBase/ReplayReg, eng.runProgram restores on that registry only, for a program that recorded a transition, from a clone so a program can run twice). The line as logged: the measured population that sized every increment (7644 lang/spec rows, 4290 with transitions, 7441 total — def 6361 at 85%, type-install 1048, undef 30, def-replace 2, deepest single row 36 not 1672, which reversed the earlier claim that per-transition twin cost is a budget concern), then the staged sequence that must not be inverted (close the live-depth oracle, emit the def twin while installs are still KEPT so it is inert, only then flip), then the flip rehearsal that made the flip a deletion rather than a migration by running every module suite with the flag forced on — which closed three classes with principled accounts (post-trap twins are unreachable not lost, superseded fixed-point rounds record speculative twins, the sibling multi-run words graduate on the measured mechanism), surfaced NUR116 and bounded NUR115, and left three annotation-only goldens. Then the variation lane''s exposure, the population the rehearsal missed because it only runs under make test''s 35-minute timeouts: fifteen variants that now refuse (open defects, not closures) where the old default compiled them on kept installs (pinned as one named bucket with a representative frontier row per shape), and one known miscompile graduated. THE PAYOFF GATES, MEASURED (2026-09-02) is the section that matters most for planning: §6.5 named four gates the twins would delete — the frozen-read refusals, the interim stored-handler latches, family L''s conditional fn shadow, NUR037''s fn-local-fn refusal — and ALL FOUR ARE LOAD-BEARING, each for a different reason, under one root: the twins fix WHERE THE REGISTRY IS, and these gates defend against WHAT IS IN THE BYTECODE. Rollback-and-replay does not un-bake a const (frozen-read''s stale value is a PUSH_CONST inside a compiled unit, so deleting the gate answers 1 1 for the interpreter''s 1 2, silently), does not supply a runtime lookup (the stored-handler fallback still reads the pass-final binding — that is §6.9''s OpDispatchGeneric), cannot replay a transition the check pass never recorded (a rolled-back arm notes none, and the rollback now makes the registry disagree with the baked OpCallUser where the old default had them agree), and never sees fn-body defs at all (excluded BY CONSTRUCTION at FnBodyDepth > 0, a deliberate exclusion worth 69254 ledger entries down to 6110). All four re-file under §6.9''s lookup half, family L and NUR037 additionally needing a BINDER half; the design doc carries each correction inline beside the sentence it falsifies, along with the fact that OpCollect and OpDispatchGeneric do not exist (Program.Regions had zero writers and zero readers until Stage 4a gave it the first writer, below). Also here: the LATCH-TO-STACK DESIGN for nested multi-run bodies, which the handoff had been citing for a day without it existing anywhere — reconstructed from the code and measured, correcting three of the four remembered parts (a stack of OPEN brackets is empty exactly when adoption needs it, so the structure is a persistent tree walked by a second compile-time descent; supersede must compare against the previous SIBLING; owned-set subtraction must subtract superseded ranges as well as child ranges; and the remembered root-fence relaxation names a condition that does not exist there), with fold-nested-multirun shown to be FOUR stacked declines rather than one. Its Part 1, the publication gate (MultiRunBodyGuard publishes only at FnBodyDepth == 0, exactly when a twin can be noted at all), LANDED and graduated two shapes from refusal to parity. Method lessons the line paid for and the next reader should not re-derive: a green gate over a corpus that cannot contain the case is not evidence; a count of call sites is not a count of transitions (a review found 1750 missing transitions, 23% of the population, and one site-table row that was false); -compile falls back silently so only -force-compile can measure a gate; and boru check --emit settles a baked-instruction question before any gate is disabled. STAGE 4a, the region table INERT (2026-09-03), is the line''s next section and repeats the twins'' own method: Program.Regions gets its first writer while nothing reads it, gated over the whole corpus by TestRegionTableWellFormed. It opens by recording what the target is NOT — the obvious "collect the simplest dispatches" slice was already built once and reverted, because TestEmitSplitFormsIdentical requires the three spellings of one assignment to lower identically and a descriptor carries the split — so the target is the dispatches the ordinary lowering CANNOT handle, which of §6.5''s latches is the frozen-read k pair alone, verified refusing at the CLI and still open as OpCollect''s acceptance test. Four things the corpus said that the design did not: Phase B is an INDEX rather than the SEARCH three reverted models built (matching fills sig positions from the forward tokens in written order, so slot i is sig position i and the source is ops[i] — checked by value identity, never assumed, stopping where the correspondence stops, which is NFwd); a word slot''s answer is decided by where its BINDING lives rather than by where the dispatch sits, and the discriminator is the CLOSURE-CAPTURE rule verbatim (Defs.Depth(name) > FnBaselines[top][name]) because captures and descriptors ask the same question — a frame-bound name takes SlotLocal when the operand names its slot and STOPS the claim otherwise (a body-local def bakes a const, and a computed one is promoted only after completion), while a module-scope name read inside a fn body stays LIVE because that is the k pair OpCollect exists for; of 6361 claimed word-token slots only 848 are live wordRefs and 5513 are frame slots, and the first cut of this rule was wrong twice (keyed on the operand it described body-locals as live; keyed on "inside a fn unit" it would have deleted the k pair''s own descriptor), both caught in review; a word slot also resolves against the DISPATCH''s registry rather than the recorder''s es.reg, which after a call into a boru-implemented module is that module''s sub-registry; a recorder-side table is not rollback-safe, so the descriptor rides its call EVENT and the LOWERER appends it like DispatchSpec, which removed 55 descriptors belonging to discarded loop-analysis rounds; and the claim is a small prefix of the region (22958 of 65959 span slots, with 17650 descriptors claiming nothing forward at all), which is why NFwd exists and why the alternative measured +9.9%. The table''s bound is pinned rather than noted: Phase B is seated on RecordCall alone, 38734 descriptors over 5629 programs — a fraction of the dispatches Phase A offers a capture to — and the e2e pin fails if a seat widens without the claim widening with it');
INSERT INTO entities VALUES ('ent:Document:3033449033081344602', 'Document', 'host/go/CLAUDE.md', 'host/go/claude.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:3037297855229661334', 'Document', 'pure/query/go/README.md', 'pure/query/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:3080274854606714513', 'Document', 'ADR.md', 'adr.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:3112195439682013779', 'Document', 'design/legacy/FULL-COMPILATION-REVIEW.0.ignore', 'design/legacy/full-compilation-review.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:3112195439682013779', 'role', 'the dated (2026-09-17) review of the full-compilation plan against the ruled definition of done, measured on PR #471''s head 658fc85 three days after the assessment: the architecture is right and the plan as staged is not yet realistic. Three measurements say so — the corpus expansion (about 710 rows of ordinary idioms) took the daily instruments from 0 refusals / 0 islands / 28 interpreter-entering rows to 113 / 12 / 54 and exposed five silent miscompiles, so the ratchets over the hand-written corpus measure the corpus and not the language; the generic lane''s first slices (increments 60-66, 676 routed dispatches, an oracle reproducing 94.5% of 473,151 descriptor executions) moved none of the static inventory (92 refusal sites, 114 undeclared handlers, the terminal arm still MarkUncompilable) because the lane grew from the typed end and its VM host declines every evaluation, while its own runtime added ten named vmDefer arms; and the debt is fn values and code bodies (59 of 113 refusals, all 12 islands, 23 of 54 census rows and all five miscompiles are fn-value lowerings; 23 refusals and 22 census rows are code bodies) for which the plan has per-shape increments and an unstarted handler worklist. It re-estimates the remainder at about 105-175 session-days (the assessment said 83-148) and T1 + T2 by year end at 15% (was 25%), reviews the algorithm (the descriptor + live-kernel model reproduces the interpreter''s claim; the three unbuilt cores are the evaluating host for group and active slots at 29% of tokens, the lane''s runtime totality which needs Stage 5''s count-generic downstream inside Stage 4, and the non-word leads on Apply; the split-identity invariant is a typed-lane property and not the reason the terminal arm cannot flip), and re-stages the work as S0-S7 (the generated word-inventory sweep first, fn values as one convention with handler migration in parallel, runtime compilation on the spine, the lane completed as a baseline, then regions, the checker sentinel and the valves) with a gate per step and a recommendation for each ruling the steps wait on (NUR153, O2, O4, O5, the attributed set, NUR110, NUR078). FULL-COMPILATION.0.md section 10.1 carries the re-staging as the design''s own dated amendment');
INSERT INTO entities VALUES ('ent:Document:344775029881685624', 'Document', 'design/CLI-BASE-LAYER.0.md', 'design/cli-base-layer.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:344775029881685624', 'role', 'the plan, ruled by the maintainer on 2026-12-03, for making boru a base layer that a Go program builds its own command line on: the rulings (fifteen of 2026-12-03, and three of 2026-12-17 that removed boru:struct-util and the flat install of a module''s words and refuse aontu''s include unless file access is unrestricted); lang''s words divided by effect into the pure modules (no side effects, on the kernel''s dependencies alone, with the format and query families) and the praxis modules (the words that act on the outside world, with the SQLite and SDK families), lang staying as the umbrella; the purity rule and the CI gate that enforces it; the host embedding API and REPL library; the kernel''s run budget, cancellation and escaped output; the one release of fourteen modules; and the work list, one pull request per item');
INSERT INTO entities VALUES ('ent:Document:3534903004749141856', 'Document', 'design/CONTENT-ADDRESSING.0.md', 'design/content-addressing.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:3534903004749141856', 'role', 'the design note for deriving a definition''s identity from its content rather than its name: the three costs that share that root cause (the per-invoke DepsFresh walk, the AOT codec''s symbolic-reference refusals, the pre-1.0 rename tax), the split between an ARTIFACT digest over file bytes — unblocked, already specified by boru-vendor §5 — and a DEFINITION digest over meaning, which needs canonicity, alpha normalisation, macro expansion, referent substitution and cycle components; three options for referent substitution under call-time binding, recommending a (text digest, world digest) compound key; a five-phase sequence; and the rejections — codebase-as-database, hash-based type identity, immutable definitions as a language rule. Measured by design/legacy/unison-hash-identity-probe.0.ignore and scripts/hash-identity-probe.sh');
INSERT INTO entities VALUES ('ent:Document:3599323751959718490', 'Document', 'praxis/sdk/go/README.md', 'praxis/sdk/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:3705708237177253615', 'Document', 'design/legacy/FULL-COMPILATION.0.ignore', 'design/legacy/full-compilation.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:3705708237177253615', 'role', 'the total-lowering design for full compilation, answering the directive that islands are unacceptable, the interpreter is not an escape hatch, and failure to compile is a hard error: the compiler becomes TOTAL by changing its worst verdict from refuse to lower generically — every dispatch the checker cannot resolve compiles into opcodes that make the interpreter''s own decisions at runtime by calling the same kernel routines (one kernel, two lanes: typed where the checker has proof, generic elsewhere, decided per event not per program). The measured corrections to the frame: islandCeiling 0 counts only OpFallback while the compiled lane still re-enters Engine.Run via OpCallDynFrame value windows, the drift window''s source-token stepping, the callDynamic non-closure arms and ~15 vmDefer whole-program re-runs; and the 153-row ledger samples ~30 of ~130 distinct refusal reasons, so totality is proven against the gate inventory with generated sweeps. The mechanisms: statement descriptors plus an extracted collection kernel carrying the forward-collection/barrier state that selects between two raise texts (the §9d finding a bare stack window cannot repair); universal open-closure-converted fn values with lazy first-apply compilation; one Apply kernel implementing the NUR101 application model (name-read lead is WORD dispatch through the live def stack, anonymous value is data); bind twins making VM-time def order real; production-order mark regions dissolving the provenance families; the resident compiler for eval-class code with an induction argument for totality through runtime compilation; checker totality by compiling statically-definite errors to traps under an erasure discipline with lump boundaries; and retirement of every vmDefer valve onto compiled landing pads (the Self deopt-to-compiled precedent). Adopts COMPILE-DECLARATION-MODEL''s declaration triple, rejects its typed islands (the seven working island rows graduate natively via the universal fn-value lane), keeps the interpreter as the reference oracle so the two-lane bug detector survives, and stages the work behind new ratchets — engineEntryCeiling and deferCeiling — that make the live island residue measurable for the first time');
INSERT INTO entities VALUES ('ent:Document:379453762462536068', 'Document', 'praxis/sqlite/go/README.md', 'praxis/sqlite/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:3904106568037504161', 'Document', 'AGENTS.md', 'agents.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:3955423872539901697', 'Document', 'HOWTO.md', 'howto.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:3975315604926968422', 'Document', 'core/go/CLAUDE.md', 'core/go/claude.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:4099203920617049978', 'Document', 'design/INTERPRETER-PERF-HANDOVER.0.md', 'design/interpreter-perf-handover.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:4099203920617049978', 'role', 'the handover page for the interpreter-performance session of 2026-10-08/09: main at 6780a6030 after #452, #532 (fn-call paths inline on the caller''s tape, twelve fn kinds 41% faster on the interpreter lane) and #533 (the collection words driven as loops on the tape, container literals as sealed regions, a native''s tail body run returned as a call region); which natives still run a sub-engine and why; the Value no-copy policy the maintainer set on 2026-10-09, reviewed but not started, with where to begin; the seven decisions it handed to the maintainer (the no-copy review''s five, made on 2026-10-12; the leaf rule''s call-time hole recorded as U16 and the callback seam''s contract, still open); the follow-ups found and not done; answers given in the session that exist nowhere else; the lessons that cost time; and the saved work in design/handover/interpreter-perf/ (four copy inventories, a vet no-copy marker patch, a pointer-receiver patch, nine two-lane probe corpora with their outputs on main, and every scratch harness and benchmark source)');
INSERT INTO entities VALUES ('ent:Document:4163489813681141089', 'Document', 'README.md', 'readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:4348651878951052075', 'Document', 'design/legacy/HANDLER-MIGRATION-LINE.0.ignore', 'design/legacy/handler-migration-line.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:4348651878951052075', 'role', 'the brief for a second session that runs the handler-migration line (FULL-COMPILATION.0.md §6.8, Stage 6; the review''s §5 step S2) beside the compiler line: why it is the one track that does not contend for compiler/go and had no owner since its worklist was measured on 2026-08-25 (114 declaration-relevant signatures with no compile declaration, of 172 among 522 — code-body 59, quoted 44, fn-operand 11), what it accounts for (23 of the 113 corpus refusals, 14 raw-token code-body census rows, the eight boru:test quotation-body rows), where the worklist comes from (`make handler-worklist`, the declaration census''s listing), the per-word procedure (declaration versus rewrite by the reason, the corpus filter over the word''s rows, the gates in order, the ceiling lowered in the same change), what done looks like (the ceiling at 0, the code-body refusal buckets at 0, the RunResolved seam gone) and the rules the line inherits (generic lane first, never a token-returning handler, RunInterp as the oracle)');
INSERT INTO entities VALUES ('ent:Document:4472215996454426427', 'Document', 'design/legacy/GO-MODULE-GRAPH.0.ignore', 'design/legacy/go-module-graph.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:4472215996454426427', 'role', 'the measured Go-side snapshot: the module inventory, the direct-require graph and its twelve-edge transitive reduction, and per-module coverage in both columns — the merged ADR-008 gate and each module''s own standalone suite');
INSERT INTO entities VALUES ('ent:Document:4529681846923033548', 'Document', 'design/MODULE-VIEWS.0.md', 'design/module-views.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:4529681846923033548', 'role', 'the rich-display sequel BORU-VIZ.0.md deferred: how any module exposes views and widgets of its own semantics — producer words over the viz data contract with kind-tag vocabulary, TUI widgets by composition, the view word''s display bundles via open-word extension, and dashboard alignment with DEBUG-MODULE §7');
INSERT INTO entities VALUES ('ent:Document:4594023570607286819', 'Document', 'design/legacy/LANG-ENG-CONTENT-AUDIT.0.ignore', 'design/legacy/lang-eng-content-audit.0.ignore', 'accepted');
INSERT INTO entities VALUES ('ent:Document:4618181878588391523', 'Document', 'design/legacy/CORE-TS-COVERAGE.0.ignore', 'design/legacy/core-ts-coverage.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:4618181878588391523', 'role', 'the coverage program for core/ts (the sibling of ENG-COVERAGE-PARITY, one layer down): the staged work list, the ratcheting TS_CORE_GATE_LINES floor, and the measurement that core/spec is a cross-engine SPEC and not a coverage instrument');
INSERT INTO entities VALUES ('ent:Document:481508614007064969', 'Document', 'REFERENCE.md', 'reference.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:4880036076125012648', 'Document', 'design/HOT-CODE-LOADING.0.md', 'design/hot-code-loading.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:4880036076125012648', 'role', 'the report on boru''s hot code loading ability — late binding end to end, uncached file modules, GC-generational old code, fork snapshot semantics, the aless re-anchor precedent, the BEAM comparison — and the reload-as-a-protocol design: a reload word with keep-old-on-failure, supervisor-broadcast propagation, the Plugin.migrate state hook, handler-stack hygiene, a persistent Vm.open sub-engine');
INSERT INTO entities VALUES ('ent:Document:4967568806387328379', 'Document', 'design/legacy/TABNAS-DOT-BOUNDARY-REPORT.0.ignore', 'design/legacy/tabnas-dot-boundary-report.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:4967568806387328379', 'role', 'the file-ready upstream defect report for the last live tabnas shim: both ports'' runnable reproduction against the bare dependency, the follow-character table showing the divergence is conditional (0xFF.5 differs, 0xFF.x agrees), and the acceptance criterion that a regression test must cover both');
INSERT INTO entities VALUES ('ent:Document:4990200910103175455', 'Document', 'CLI.md', 'cli.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:4990200910103175455', 'role', 'the subcommand reference: every boru subcommand, its flags, its exit codes and the permission model, with the vault and the LSP');
INSERT INTO entities VALUES ('ent:Document:5175176782070740682', 'Document', 'design/BORU-INFOVIEW.0.md', 'design/boru-infoview.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:5175176782070740682', 'role', 'the boru infoview proposal: position-indexed stack display learned from the Lean 4 infoview — carriers at the cursor via a trace-armed Check, actual values via the debugger''s ring and replay, LSP-first delivery (inlay hints, hover, code actions, boru/stackAt), then a binary-served panel rendering scry data through viz');
INSERT INTO entities VALUES ('ent:Document:520435226487613788', 'Document', 'design/ notes', 'design/ notes', 'accepted');
INSERT INTO entities VALUES ('ent:Document:5292060467150439417', 'Document', 'NUR.md', 'nur.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:5313783338663858074', 'Document', 'design/RELOAD-INVALIDATION.0.md', 'design/reload-invalidation.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:5313783338663858074', 'role', 'how hot reload and transparent compilation coexist without slowing compiled code: per-ref valid flags flipped push-style through a reverse dependency index (the HotSpot/Truffle/Julia equilibrium), ref unification at Finalize, world-pinned whole-program units, per-world restamp budgets — plus the confirmed F1 pass-hoisting divergence and its interim whole-program-refusal fix');
INSERT INTO entities VALUES ('ent:Document:5425351325296214717', 'Document', 'examples/README.md', 'examples/readme.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:5425351325296214717', 'role', 'Building a CLI on boru: a CLI on each tier, from the kernel alone to the whole language, tiers 0 to 4 built on the host engine, what each links, how data goes in and results come out, a REPL and the REPL at a terminal, and what a host decides for a program it did not write');
INSERT INTO entities VALUES ('ent:Document:5573904745661124236', 'Document', 'parser/go/README.md', 'parser/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:5625436605810639871', 'Document', 'design/legacy/VOXGIG-BORU-HANDOVER.0.ignore', 'design/legacy/voxgig-boru-handover.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:5625436605810639871', 'role', 'the handover page for the downstream voxgig-boru libraries on boru main (2026-10-02): where the nine libraries'' migration PRs stand, the three levels of distance from full compilation (every suite compiles, every runtime callback stamps, and an instrumented build still counts 415,854 run-time interpreter entries in 30 of 58 suites from six root shapes R1–R6), the stopped interpreter-entry pass saved as patches in design/handover/voxgig-interp-wip/ with the trace build and the two-lane probe, and the defects found: NUR366–NUR383 and the §5 refusals, each measured on both lanes');
INSERT INTO entities VALUES ('ent:Document:57595549560044982', 'Document', 'design/legacy/TYPE-REPRESENTATION.1.ignore', 'design/legacy/type-representation.1.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:57595549560044982', 'role', 'the follow-up design: fuse the minted node and the structural body into one object for named types (evaluation pushes the node; aliases adopt; structure recoverable FROM the node), one three-operation seam over every type value, Match+Unify as uniform node Behaviors, the five-stage migration plan, and the semantic deltas to pin — records NUR093 and NUR094');
INSERT INTO entities VALUES ('ent:Document:5774741150031044365', 'Document', 'design/legacy/checker-compiler-completeness-review.0.ignore', 'design/legacy/checker-compiler-completeness-review.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:5774741150031044365', 'role', 'the 2026-08 checker/compiler completeness review and its §9 implementation record — the living index of the HOF-compilation graduations and the remaining frontier work');
INSERT INTO entities VALUES ('ent:Document:5807284485979550128', 'Document', 'design/ADR-004-REFINEMENT.0.md', 'design/adr-004-refinement.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:5807284485979550128', 'role', 'ADR-004''s reasoning note, PROMOTED 2026-08-15 into the record''s four-categories amendment (NUR023, retired): the four argument-handling categories (forward-eligible, mixed-barrier, stack-only, quoting slots), BarrierPos semantics and its five resolution sites, the stack-only closed list with a two-criterion admission test that admits both apply and __casematch, and the composition rationale — measured at 97 intermediate-barrier signatures of 493, distinguished from the 20-word mixed-overload count');
INSERT INTO entities VALUES ('ent:Document:5811601143762689460', 'Document', 'praxis/go/README.md', 'praxis/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:6123925152653429040', 'Document', 'design/COMPILER-LANE-REMOVAL.0.md', 'design/compiler-lane-removal.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:6123925152653429040', 'role', 'the record of the 2026-10-16 compiler-lane removal: the modules, seams, declarations, gates, tooling and documents that went; why plain boru run and boru check did not change (the recorder was core''s inactive no-op on the plain pass, so every reach into it constant-folded); the residue left in core to prune; the compiler-legacy branch that keeps the code');
INSERT INTO entities VALUES ('ent:Document:6176355086953937469', 'Document', 'TUTORIAL.md', 'tutorial.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:6186742803977787158', 'Document', 'design/BORU-SCRY.0.md', 'design/boru-scry.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:6186742803977787158', 'role', 'the boru:scry proposal: the mechanism whereby a boru system gains knowledge of itself as plain data — census, per-word, graph, schema and trace words curated over existing engine seams, and the plan for resolving the overlap with boru:debug');
INSERT INTO entities VALUES ('ent:Document:6365117728439220984', 'Document', 'host/go/README.md', 'host/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:6381106884443446512', 'Document', 'lang/go/README.md', 'lang/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:6399157315994008191', 'Document', 'STYLE-GUIDE.md', 'style-guide.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:6482726874773933255', 'Document', 'design/legacy/BASIC-CHECK-CUT.0.ignore', 'design/legacy/basic-check-cut.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:6482726874773933255', 'role', 'why basic no longer depends on check: the 23 symbols it used, which moved into core as pure primitives, which became a core-owned analysis seam, and the two gates that keep the edge from coming back');
INSERT INTO entities VALUES ('ent:Document:6530492092199848435', 'Document', 'design/legacy/NUR-ROUND6-HANDOVER.0.ignore', 'design/legacy/nur-round6-handover.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:6530492092199848435', 'role', 'the handover page for the Non-Uniformity Register rounds (#520–#526, 2026-09-29/30), written when round 6 was stopped on request: the state at stop and the gate table, the six open records with what remains of each and the tests that pin it, the four round-6 agents'' unmerged work saved as patches in design/handover/round6-wip/ with each patch''s measured state on the baseline (what builds, what its own record tests and the module unit suites say), how a round was run, and the lessons that cost a day');
INSERT INTO entities VALUES ('ent:Document:6731753747468347914', 'Document', 'cmd/go/README.md', 'cmd/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:6779251111015546106', 'Document', 'design/DIAGNOSTIC-VALUES.0.md', 'design/diagnostic-values.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:6779251111015546106', 'role', 'the proposed rule that a diagnostic names the values it is about rather than describing them — recorded in design, not ADR.md, pending a maintainer ruling: the return-count error reported arithmetic and withheld the one thing identifying the fault, the count-and-values agreement corollary (callers pass exactly the slice the count was taken over), the single-builder byte-identity contract across interpreter, VM and checker, the abbreviate-never-truncate policy and its two nesting levels through diagMaxListHead, and the open sweep across no_signature, the arity errors and describeStackTypes');
INSERT INTO entities VALUES ('ent:Document:6813571866310634100', 'Document', 'design/SESSION-HANDOVER.0.md', 'design/session-handover.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:6813571866310634100', 'role', 'the CURRENT-STATE page for the interpreter project, and the one file a fresh session reads first: the direction (the interpreter is the one execution path since the compiler lane''s removal on 2026-10-16), the state of the gates, and what comes next; the page written for the full-compilation programme is archived beside it');
INSERT INTO entities VALUES ('ent:Document:6826301367689934786', 'Document', 'basic/go/README.md', 'basic/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:708422683319430475', 'Document', 'design/legacy/FULL-COMPILATION-REPLAN.0.ignore', 'design/legacy/full-compilation-replan.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:708422683319430475', 'role', 'the dated (2026-09-18) re-plan and re-estimate of the full-compilation project, measured on PR #471 head fb094de, superseding the session-day numbers in FULL-COMPILATION-REVIEW.0.md section 2.3 and the session-days column of FULL-COMPILATION.0.md section 10.1 while leaving the review''s architecture findings and S0-S7 content standing. Its premise is a timestamp: the review''s 105-175 session-days were taken at 19:31 on 2026-09-17, two hours before 7178699 (two lanes, the corpus filter, sharded CI) and five before a9cb212 (the three-minute contract, parallel walks), so it prices a verification loop that no longer exists. It measures what actually got faster - the pre-commit ritual about 60 min to a 66 s commit gate (about 50x, and partly a scope change because cover-gate left the per-commit loop), CI 12 min 30 s to 1 min 58 s (about 6x), ten gates over one spec family to 6 s (about 20x) - against the loop that binds, the full unfiltered langspec corpus, which went from about 25 min to about 12 and so only halved. It re-measures the debt (8513 rows, 8054 compiled, 113 failing to compile; root causes 80 coverage, 32 soundness, 1 correct-error, 0 scheduling, 0 opcode) and finds three clusters of exactly nineteen, of which the third - each/fold/filter/scan over a gradual-Any collection, ambiguous List vs Map - is a type-commitment question one operand to the left of the callback rather than a fn-value lowering, and is carved out as S1a ahead of S1. Four plan changes: P0 per-file compile-failure ratchets first (BORU_SPEC_FILES reports counts instead of asserting them, which is how two regressions reached a working tree on 2026-09-18 while six-second filtered runs stayed green); S1a carved out; S2 split into 35 declaration-only signatures and 59 code-body signatures that need a mechanism depending on S1b; and S2 judged by undeclaredHandlerCeiling rather than by the compile-failure count, since on 2026-09-18 the census moved 114 to 94 while compile failures moved by zero. The re-estimate is 75-130 session-days (65-115 conditional on P0 delivering), which is about 1.4x faster overall and not fifty; year end is about 75 session-days away so only the low end with zero overrun reaches it, and T1 + T2 by year end moves 15% to about 20%. It calibrates against one measured session''s throughput and records that zero of the 113 compile failures were fixed that day, naming S1a, S1b, S2b and S4 as the only steps that move the headline number');
INSERT INTO entities VALUES ('ent:Document:7308074811740152317', 'Document', 'design/legacy/TYPE-REPRESENTATION.0.ignore', 'design/legacy/type-representation.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:7308074811740152317', 'role', 'the issue #392 / NUR090 audit: the three-layer diagnosis (uniform lattice, 18-shape type-as-value, InstallType''s 11 branches and 3 binding strategies), why the minted node is invisible to evaluation, the measured spelling table, the ResolveSigType fix that was built and backed out, and the §6 bring-(b)-and-(c)-onto-(a) recommendation');
INSERT INTO entities VALUES ('ent:Document:7349944459851435202', 'Document', 'design/WIRE-IDENTITY.0.md', 'design/wire-identity.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:7349944459851435202', 'role', 'preserving shipped vault and executable markers and credential namespaces across product renames, with compatibility fixtures and a scoped rename inventory');
INSERT INTO entities VALUES ('ent:Document:7583878321315113890', 'Document', 'design/TABNAS-UPSTREAM-FIRST.0.md', 'design/tabnas-upstream-first.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:7583878321315113890', 'role', 'ADR-014''s case study: why a tabnas parser defect is fixed upstream and never behind a boru shim — the five shims the 2026-08-10 upgrade retired, the two-workarounds-deep episode that earned the rule, and the boundary against boru''s own grammar-layer divergences');
INSERT INTO entities VALUES ('ent:Document:7594380001231677524', 'Document', 'design/FUNCTION-VALUE-SCOPE.0.md', 'design/function-value-scope.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:7594380001231677524', 'role', 'the defect report and design for free-word resolution in function values: the interpreter resolves them in the RUNNING module while the bytecode compiler resolves them in the DEFINING one, so a cross-module fn value can silently bind a same-named word in the caller and return a wrong number with boru check clean; the mechanism (FnDefInfo.Registry set at export, honoured on the value path and by the VM, dropped by name dispatch and by the native-callback seam), why closure capture cannot carry it, the phased fix, the tree-wide migration audit measuring 0 migration sites and 0 silent-change sites against 224+ repaired (the cost is nil because the ecosystem already worked around it in writing — 12 utils unroll Cli.main, aless ships a wrapper, sort.aql is one file), the finding that every divergence runner in the ecosystem runs compile-preferring mode in its INTERPRETER column and is structurally blind, and the three-clause target semantics for function values');
INSERT INTO entities VALUES ('ent:Document:7656991804093821644', 'Document', 'design/FN-VALUE-OPEN-WORK.0.md', 'design/fn-value-open-work.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:7656991804093821644', 'role', 'the open-work inventory for the function-value line after PRs #366/#375/#378: four remaining items, all unblocked since the 2026-08-17 maintainer rulings (§1.1) — clause 3 (parens do not re-step) ruled BROAD, clause 2 (passing a function requires /r) enabled by the ADR-011 amendment with all four engine sites retiring together (re-opening the NUR038 call-head question, registered as NUR078), break 2 (the compiler refuses a 0-arg fn read from a plain container — an open defect, not a sanctioned outcome), and the StackForm apply — ruled a new dedicated Apply Op — every figure re-measured against 8732662, correcting three that the earlier notes carry: the clause-3 row count is 30 not 31, the clause-2 bare-name count is 3 not 9, and narrow-vs-broad ARE separable, by FnDefInfo.Name rather than by a rejected value-borne marker; plus the finding that break 2 is an arity-0 extension of tryMemberFnArrivalDispatch rather than Phase 3 work, that its refusal masks a confirmed miscompile and is untracked by any frontier row, and that the apply Op''s sketched target has two holes — a 0-arg anonymous fn is silently not applied, and `apply` itself double-records so a replay applies twice');
INSERT INTO entities VALUES ('ent:Document:7770110494347118706', 'Document', 'lang/go/CLAUDE.md', 'lang/go/claude.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:7909760892914179248', 'Document', 'host/term/go/CLAUDE.md', 'host/term/go/claude.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:8089430617621044304', 'Document', 'pure/go/README.md', 'pure/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:8507898865095625255', 'Document', 'design/legacy/FN-OUTPUT-SIG.0.ignore', 'design/legacy/fn-output-sig.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:8507898865095625255', 'role', 'why an fn triple''s output slot is always the types the returns must match, never values to splice: the return-by-value sugar classified the slot before parsing it, so the implicit map a `name:Type` pair lowers to was read as a concrete return and appended to the body — a spurious return-count error, or a silently wrong answer with a clean `check --pedantic` when the body''s net stack effect was zero; why patching IsSigTypeValue a fourth time was the wrong fix (three prior arms record the identical symptom, and the predicate fails OPEN into a semantic change); the rule that a literal in the output slot is a literal TYPE admitting exactly itself (ADR-010); the String/Atom literal fallback gated on type-name SHAPE so a misspelled `Integr` stays a loud error; the one behaviour lost (the bodiless base case); the declaration-span fix that makes both spellings diagnose alike; the describe/inspect under-report; and the open interpreter-vs-VM divergence on an empty body''s frame residual that deleting the sugar made reachable');
INSERT INTO entities VALUES ('ent:Document:8514639994279285633', 'Document', 'design/legacy/ROOT-MODULE-FEASIBILITY.0.ignore', 'design/legacy/root-module-feasibility.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:8514639994279285633', 'role', 'the measured verdict on a shared module below core and parser: Value alone closes over 75.7% of core/go, so the cut as posed is a rename — includes the piecetool -closure method and the priced seam alternatives');
INSERT INTO entities VALUES ('ent:Document:8578453943490299819', 'Document', 'design/legacy/O1-RELITIGATION.0.ignore', 'design/legacy/o1-relitigation.0.ignore', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:8578453943490299819', 'role', 'the re-litigation brief for FULL-COMPILATION open question O1, which blocks Stage 3: both rulings Stage 3 depends on are re-measured rather than re-argued, and both records turn out to be out of date. The finding that actually blocks implementation is that NUR.md holds TWO entries titled NUR101, both Status Pending, both claiming the anchor #nur101, ruling the OPPOSITE way on the same program — line 243 holds the compiled lane correct and the interpreter in need of fixing, line 439 states the compiled lane is the defect — with line 243 recording that line 439''s reading was reverted while the superseded record was never deleted, so O1 cannot be implemented as ruled because the register does not record one ruling, and the duplicate anchor makes every #nur101 link resolve to the first. Re-measurement then narrows the question twice: NUR101''s top-level half is ALREADY FIXED (all five placement cases place, including the two the record calls defective — (mk 1) 2 answers fn (Integer) 2 where the record says 3), so what remains is not about list literals at all but the single question of whether a COMPUTED function applied inside an enclosing group places or dispatches ((mk 1) 2 places, ((mk 1) 2) dispatches, and the list literal merely inherits it), with ADR-011''s carve-out for a bare WORD inside a group neither clearly covering nor excluding a computed group result — which is how two records read it two ways; and NUR078''s divergence is confirmed live (h zero answers 42 through the struck TFunction intercept while hany zero is a barrier error, so the slot type decides) but its prescribed replacement names /r, a modifier ADR-011 collapsed into /v, so the ruling as literally written removes the only working path and directs users to one that does not exist. Three rulings are needed to unblock Stage 3: delete one NUR101 entry, decide place-vs-dispatch-vs-context-dependent for the enclosing-group case, and decide implement-as-amended-respelled-to-/v vs reverse-the-amendment for NUR078 — the latter given no recommendation, since the tree pins the exception as designed behaviour in path-modifier.tsv:67 while the register records it as struck');
INSERT INTO entities VALUES ('ent:Document:866015581567520418', 'Document', 'host/term/go/README.md', 'host/term/go/readme.md', 'accepted');
INSERT INTO entities VALUES ('ent:Document:8751021793288559660', 'Document', 'design/CANON-ROUNDTRIP.0.md', 'design/canon-roundtrip.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:8751021793288559660', 'role', 'ADR-015''s reasoning: why canon is a VALUE round-trip (deq) rather than a textual fixpoint, why no kind is exempt, the 2026-08-15 measurements showing functions render as a debug spelling keyed on the binding name and Store as a pointer-bearing Go struct dump, NUR031 as the equality prerequisite, and the two-port property gate that lands with a shrinking failure ledger');
INSERT INTO entities VALUES ('ent:Document:8875579216819453768', 'Document', 'design/GO-TS-PARITY.0.md', 'design/go-ts-parity.0.md', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Document:8875579216819453768', 'role', 'the Go/TS parity program for core, parser and basic: the three shared TSV corpora and their two-runner rule, the capability table that forces core/ts before basic/ts, the divergence ledger, and the finding that an uncovered branch in one port is where a divergence hides');
INSERT INTO entities VALUES ('ent:Document:9071667555031388966', 'Document', 'parser/go/CLAUDE.md', 'parser/go/claude.md', 'accepted');
INSERT INTO entities VALUES ('ent:Organization:8832543031059216933', 'Organization', 'boru-lang', 'boru-lang', 'accepted');
INSERT INTO entities VALUES ('ent:Product:1553508488248212663', 'Product', 'spec Lean kernel specification', 'spec lean kernel specification', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Product:1553508488248212663', 'language', 'lean');
INSERT INTO entity_attributes VALUES ('ent:Product:1553508488248212663', 'path', 'spec');
INSERT INTO entities VALUES ('ent:Product:2046405728378673079', 'Product', 'kg knowledge-graph pipeline', 'kg knowledge-graph pipeline', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Product:2046405728378673079', 'path', 'kg');
INSERT INTO entities VALUES ('ent:Product:4032424380612892464', 'Product', 'boru-lang/boru repository', 'boru-lang/boru repository', 'accepted');
INSERT INTO entity_external_ids VALUES ('ent:Product:4032424380612892464', 'github', 'boru-lang/boru');
INSERT INTO entities VALUES ('ent:Product:4976123614970806523', 'Product', 'boru:cli module', 'boru:cli module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Product:4976123614970806523', 'language', 'boru');
INSERT INTO entity_attributes VALUES ('ent:Product:4976123614970806523', 'path', 'praxis/go/modules/cli/cli.boru');
INSERT INTO entities VALUES ('ent:Product:5770789618934008141', 'Product', 'lang/spec directory', 'lang/spec directory', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Product:5770789618934008141', 'path', 'lang/spec');
INSERT INTO entities VALUES ('ent:Product:8635404738244704660', 'Product', 'utils coreutils subset', 'utils coreutils subset', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Product:8635404738244704660', 'path', 'utils');
INSERT INTO entities VALUES ('ent:Product:9122085017676103232', 'Product', 'boru binary', 'boru binary', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:Product:9122085017676103232', 'role', 'CLI, REPL, type checker, formatter, LSP, registry client, vault, supervisor');
INSERT INTO entities VALUES ('ent:SoftwareModule:1233405937600519274', 'SoftwareModule', 'praxis/go/capabilities package', 'praxis/go/capabilities package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1233405937600519274', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1233405937600519274', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1233405937600519274', 'path', 'praxis/go/capabilities');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1233405937600519274', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1309582964259687440', 'SoftwareModule', 'examples/go/tier3 package', 'examples/go/tier3 package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1309582964259687440', 'go_module', 'github.com/boru-lang/boru/examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1309582964259687440', 'parent_module', 'examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1309582964259687440', 'path', 'examples/go/tier3');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1309582964259687440', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1512478893295979458', 'SoftwareModule', 'test/go/sentinelgate package', 'test/go/sentinelgate package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1512478893295979458', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1512478893295979458', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1512478893295979458', 'path', 'test/go/sentinelgate');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1512478893295979458', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1529704399546216258', 'SoftwareModule', 'wpg/serve package', 'wpg/serve package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1529704399546216258', 'go_module', 'github.com/boru-lang/boru/wpg');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1529704399546216258', 'parent_module', 'wpg');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1529704399546216258', 'path', 'wpg/serve');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1529704399546216258', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1545463725748991690', 'SoftwareModule', 'examples/go/terminal package', 'examples/go/terminal package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1545463725748991690', 'go_module', 'github.com/boru-lang/boru/examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1545463725748991690', 'parent_module', 'examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1545463725748991690', 'path', 'examples/go/terminal');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1545463725748991690', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1570202445143575918', 'SoftwareModule', 'test/go/register package', 'test/go/register package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1570202445143575918', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1570202445143575918', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1570202445143575918', 'path', 'test/go/register');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1570202445143575918', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1633412495372444656', 'SoftwareModule', 'lang/go/modules package', 'lang/go/modules package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1633412495372444656', 'go_module', 'github.com/boru-lang/boru/lang/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1633412495372444656', 'parent_module', 'lang/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1633412495372444656', 'path', 'lang/go/modules');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1633412495372444656', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1636697040392971906', 'SoftwareModule', 'test/go/tiergate package', 'test/go/tiergate package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1636697040392971906', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1636697040392971906', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1636697040392971906', 'path', 'test/go/tiergate');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1636697040392971906', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1733274458918947012', 'SoftwareModule', 'pure/query/go module', 'pure/query/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1733274458918947012', 'go_module', 'github.com/boru-lang/boru/pure/query/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1733274458918947012', 'path', 'pure/query/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1733274458918947012', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1733274458918947012', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:1784901280776431866', 'SoftwareModule', 'tools/puritygate module', 'tools/puritygate module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1784901280776431866', 'go_module', 'github.com/boru-lang/boru/tools/puritygate');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1784901280776431866', 'path', 'tools/puritygate');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1784901280776431866', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1784901280776431866', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:1803770975490284134', 'SoftwareModule', 'basic/go/content package', 'basic/go/content package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1803770975490284134', 'go_module', 'github.com/boru-lang/boru/basic/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1803770975490284134', 'parent_module', 'basic/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1803770975490284134', 'path', 'basic/go/content');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1803770975490284134', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1914904035458649572', 'SoftwareModule', 'praxis/go/describe package', 'praxis/go/describe package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1914904035458649572', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1914904035458649572', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1914904035458649572', 'path', 'praxis/go/describe');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1914904035458649572', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:1969239217058330938', 'SoftwareModule', 'praxis/go/policy package', 'praxis/go/policy package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1969239217058330938', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1969239217058330938', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1969239217058330938', 'path', 'praxis/go/policy');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:1969239217058330938', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:2013670336276694550', 'SoftwareModule', 'core/go module', 'core/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2013670336276694550', 'go_module', 'github.com/boru-lang/boru/core/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2013670336276694550', 'path', 'core/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2013670336276694550', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2013670336276694550', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:2056558553029598576', 'SoftwareModule', 'host/term/go module', 'host/term/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2056558553029598576', 'go_module', 'github.com/boru-lang/boru/host/term/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2056558553029598576', 'path', 'host/term/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2056558553029598576', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2056558553029598576', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:2224184413468547100', 'SoftwareModule', 'lang/go/test package', 'lang/go/test package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2224184413468547100', 'go_module', 'github.com/boru-lang/boru/lang/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2224184413468547100', 'parent_module', 'lang/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2224184413468547100', 'path', 'lang/go/test');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2224184413468547100', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:2743447555017947252', 'SoftwareModule', 'praxis/go/stackform package', 'praxis/go/stackform package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2743447555017947252', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2743447555017947252', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2743447555017947252', 'path', 'praxis/go/stackform');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2743447555017947252', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:2976867914237416856', 'SoftwareModule', 'pure/format/go/grammar package', 'pure/format/go/grammar package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2976867914237416856', 'go_module', 'github.com/boru-lang/boru/pure/format/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2976867914237416856', 'parent_module', 'pure/format/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2976867914237416856', 'path', 'pure/format/go/grammar');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:2976867914237416856', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:3206322704985101556', 'SoftwareModule', 'examples/go/tier2 package', 'examples/go/tier2 package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3206322704985101556', 'go_module', 'github.com/boru-lang/boru/examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3206322704985101556', 'parent_module', 'examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3206322704985101556', 'path', 'examples/go/tier2');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3206322704985101556', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:3392918186289062290', 'SoftwareModule', 'host/go/repl package', 'host/go/repl package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3392918186289062290', 'go_module', 'github.com/boru-lang/boru/host/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3392918186289062290', 'parent_module', 'host/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3392918186289062290', 'path', 'host/go/repl');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3392918186289062290', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:3568378724923050340', 'SoftwareModule', 'test/go/specgen package', 'test/go/specgen package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3568378724923050340', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3568378724923050340', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3568378724923050340', 'path', 'test/go/specgen');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3568378724923050340', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:3641482396164462740', 'SoftwareModule', 'test/go/docexamples package', 'test/go/docexamples package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3641482396164462740', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3641482396164462740', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3641482396164462740', 'path', 'test/go/docexamples');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3641482396164462740', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:3811109287133014370', 'SoftwareModule', 'praxis/go/tuikit package', 'praxis/go/tuikit package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3811109287133014370', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3811109287133014370', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3811109287133014370', 'path', 'praxis/go/tuikit');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:3811109287133014370', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:4116347247488215916', 'SoftwareModule', 'test/go/covergate package', 'test/go/covergate package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4116347247488215916', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4116347247488215916', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4116347247488215916', 'path', 'test/go/covergate');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4116347247488215916', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:4125120573695539350', 'SoftwareModule', 'test/go/langspec package', 'test/go/langspec package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4125120573695539350', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4125120573695539350', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4125120573695539350', 'path', 'test/go/langspec');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4125120573695539350', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:4192460694199531608', 'SoftwareModule', 'wpg module', 'wpg module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4192460694199531608', 'go_module', 'github.com/boru-lang/boru/wpg');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4192460694199531608', 'path', 'wpg');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4192460694199531608', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4192460694199531608', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:4361728672720029650', 'SoftwareModule', 'cmd/go module', 'cmd/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4361728672720029650', 'go_module', 'github.com/boru-lang/boru/cmd/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4361728672720029650', 'path', 'cmd/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4361728672720029650', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4361728672720029650', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:4386785925506277682', 'SoftwareModule', 'test/specfix module', 'test/specfix module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4386785925506277682', 'go_module', 'github.com/boru-lang/boru/test/specfix');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4386785925506277682', 'path', 'test/specfix');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4386785925506277682', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4386785925506277682', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:4517151722362921484', 'SoftwareModule', 'test/go/fissiongate package', 'test/go/fissiongate package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4517151722362921484', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4517151722362921484', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4517151722362921484', 'path', 'test/go/fissiongate');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4517151722362921484', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:4559967244660037230', 'SoftwareModule', 'basic/go module', 'basic/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4559967244660037230', 'go_module', 'github.com/boru-lang/boru/basic/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4559967244660037230', 'path', 'basic/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4559967244660037230', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4559967244660037230', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:4589894982256403754', 'SoftwareModule', 'cmd/go/genhelp package', 'cmd/go/genhelp package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4589894982256403754', 'go_module', 'github.com/boru-lang/boru/cmd/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4589894982256403754', 'parent_module', 'cmd/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4589894982256403754', 'path', 'cmd/go/genhelp');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4589894982256403754', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:4598127138166596702', 'SoftwareModule', 'test/solardemo module', 'test/solardemo module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4598127138166596702', 'go_module', 'github.com/boru-lang/boru/test/solardemo');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4598127138166596702', 'path', 'test/solardemo');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4598127138166596702', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4598127138166596702', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:4629987360876655630', 'SoftwareModule', 'lang/go/native package', 'lang/go/native package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4629987360876655630', 'go_module', 'github.com/boru-lang/boru/lang/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4629987360876655630', 'parent_module', 'lang/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4629987360876655630', 'path', 'lang/go/native');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4629987360876655630', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:4648368824093240216', 'SoftwareModule', 'editors/tree-sitter/bindings/go module', 'editors/tree-sitter/bindings/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4648368824093240216', 'go_module', 'github.com/tree-sitter/tree-sitter-boru');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4648368824093240216', 'path', 'editors/tree-sitter/bindings/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4648368824093240216', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4648368824093240216', 'workspace_member', 'false');
INSERT INTO entities VALUES ('ent:SoftwareModule:4649213611129802780', 'SoftwareModule', 'test/go/startupgate package', 'test/go/startupgate package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4649213611129802780', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4649213611129802780', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4649213611129802780', 'path', 'test/go/startupgate');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4649213611129802780', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:4765954660468613608', 'SoftwareModule', 'test/go/cliexamples package', 'test/go/cliexamples package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4765954660468613608', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4765954660468613608', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4765954660468613608', 'path', 'test/go/cliexamples');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4765954660468613608', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:4818611538248276434', 'SoftwareModule', 'praxis/go module', 'praxis/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4818611538248276434', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4818611538248276434', 'path', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4818611538248276434', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:4818611538248276434', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:5061749163868631096', 'SoftwareModule', 'test/go/aritygate package', 'test/go/aritygate package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5061749163868631096', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5061749163868631096', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5061749163868631096', 'path', 'test/go/aritygate');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5061749163868631096', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:5138375578915662736', 'SoftwareModule', 'test/go module', 'test/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5138375578915662736', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5138375578915662736', 'path', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5138375578915662736', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5138375578915662736', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:5367147322922170554', 'SoftwareModule', 'pure/query/go/modules package', 'pure/query/go/modules package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5367147322922170554', 'go_module', 'github.com/boru-lang/boru/pure/query/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5367147322922170554', 'parent_module', 'pure/query/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5367147322922170554', 'path', 'pure/query/go/modules');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5367147322922170554', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:5454512477633663024', 'SoftwareModule', 'praxis/go/loader package', 'praxis/go/loader package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5454512477633663024', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5454512477633663024', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5454512477633663024', 'path', 'praxis/go/loader');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5454512477633663024', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:5456904822186475802', 'SoftwareModule', 'praxis/sdk/go/model package', 'praxis/sdk/go/model package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5456904822186475802', 'go_module', 'github.com/boru-lang/boru/praxis/sdk/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5456904822186475802', 'parent_module', 'praxis/sdk/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5456904822186475802', 'path', 'praxis/sdk/go/model');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5456904822186475802', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:5496311751268331054', 'SoftwareModule', 'praxis/go/debugserve package', 'praxis/go/debugserve package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5496311751268331054', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5496311751268331054', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5496311751268331054', 'path', 'praxis/go/debugserve');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5496311751268331054', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:5538679669608111902', 'SoftwareModule', 'praxis/go/fileinfo package', 'praxis/go/fileinfo package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5538679669608111902', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5538679669608111902', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5538679669608111902', 'path', 'praxis/go/fileinfo');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5538679669608111902', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:559301050642427014', 'SoftwareModule', 'check/go module', 'check/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:559301050642427014', 'go_module', 'github.com/boru-lang/boru/check/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:559301050642427014', 'path', 'check/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:559301050642427014', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:559301050642427014', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:591370078981669488', 'SoftwareModule', 'test/go/engspec package', 'test/go/engspec package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:591370078981669488', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:591370078981669488', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:591370078981669488', 'path', 'test/go/engspec');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:591370078981669488', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:5919856352625365594', 'SoftwareModule', 'calc/go module', 'calc/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5919856352625365594', 'go_module', 'github.com/boru-lang/boru/calc/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5919856352625365594', 'path', 'calc/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5919856352625365594', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5919856352625365594', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:5973499514960272820', 'SoftwareModule', 'pure/format/go module', 'pure/format/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5973499514960272820', 'go_module', 'github.com/boru-lang/boru/pure/format/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5973499514960272820', 'path', 'pure/format/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5973499514960272820', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:5973499514960272820', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:6029919627391929458', 'SoftwareModule', 'praxis/sdk/go module', 'praxis/sdk/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6029919627391929458', 'go_module', 'github.com/boru-lang/boru/praxis/sdk/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6029919627391929458', 'path', 'praxis/sdk/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6029919627391929458', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6029919627391929458', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:6075939839110930914', 'SoftwareModule', 'pure/go/help package', 'pure/go/help package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6075939839110930914', 'go_module', 'github.com/boru-lang/boru/pure/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6075939839110930914', 'parent_module', 'pure/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6075939839110930914', 'path', 'pure/go/help');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6075939839110930914', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:6138890772745567556', 'SoftwareModule', 'examples/go/tier0 package', 'examples/go/tier0 package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6138890772745567556', 'go_module', 'github.com/boru-lang/boru/examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6138890772745567556', 'parent_module', 'examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6138890772745567556', 'path', 'examples/go/tier0');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6138890772745567556', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:6209305093772670448', 'SoftwareModule', 'pure/format/go/modules package', 'pure/format/go/modules package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6209305093772670448', 'go_module', 'github.com/boru-lang/boru/pure/format/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6209305093772670448', 'parent_module', 'pure/format/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6209305093772670448', 'path', 'pure/format/go/modules');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6209305093772670448', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:6296420112282882624', 'SoftwareModule', 'host/go module', 'host/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6296420112282882624', 'go_module', 'github.com/boru-lang/boru/host/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6296420112282882624', 'path', 'host/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6296420112282882624', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6296420112282882624', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:6519065918608370232', 'SoftwareModule', 'wpg/wasm package', 'wpg/wasm package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6519065918608370232', 'go_module', 'github.com/boru-lang/boru/wpg');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6519065918608370232', 'parent_module', 'wpg');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6519065918608370232', 'path', 'wpg/wasm');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6519065918608370232', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:6593066646693189802', 'SoftwareModule', 'tools/vetcopies module', 'tools/vetcopies module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6593066646693189802', 'go_module', 'github.com/boru-lang/boru/tools/vetcopies');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6593066646693189802', 'path', 'tools/vetcopies');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6593066646693189802', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6593066646693189802', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:6636280040905192596', 'SoftwareModule', 'praxis/go/bodymod package', 'praxis/go/bodymod package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6636280040905192596', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6636280040905192596', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6636280040905192596', 'path', 'praxis/go/bodymod');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6636280040905192596', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:6706536563979604982', 'SoftwareModule', 'parser/go module', 'parser/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6706536563979604982', 'go_module', 'github.com/boru-lang/boru/parser/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6706536563979604982', 'path', 'parser/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6706536563979604982', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6706536563979604982', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:6880925540299607712', 'SoftwareModule', 'praxis/go/process package', 'praxis/go/process package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6880925540299607712', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6880925540299607712', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6880925540299607712', 'path', 'praxis/go/process');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:6880925540299607712', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:7001947078799393000', 'SoftwareModule', 'examples/go/tier1 package', 'examples/go/tier1 package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7001947078799393000', 'go_module', 'github.com/boru-lang/boru/examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7001947078799393000', 'parent_module', 'examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7001947078799393000', 'path', 'examples/go/tier1');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7001947078799393000', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:7077459973438563088', 'SoftwareModule', 'praxis/go/output package', 'praxis/go/output package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7077459973438563088', 'go_module', 'github.com/boru-lang/boru/praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7077459973438563088', 'parent_module', 'praxis/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7077459973438563088', 'path', 'praxis/go/output');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7077459973438563088', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:7751674243328693612', 'SoftwareModule', 'pure/go/modules package', 'pure/go/modules package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7751674243328693612', 'go_module', 'github.com/boru-lang/boru/pure/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7751674243328693612', 'parent_module', 'pure/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7751674243328693612', 'path', 'pure/go/modules');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:7751674243328693612', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:8008904276462120244', 'SoftwareModule', 'pure/go/formatter package', 'pure/go/formatter package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8008904276462120244', 'go_module', 'github.com/boru-lang/boru/pure/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8008904276462120244', 'parent_module', 'pure/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8008904276462120244', 'path', 'pure/go/formatter');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8008904276462120244', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:8129687512580623684', 'SoftwareModule', 'pure/format/go/normalize package', 'pure/format/go/normalize package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8129687512580623684', 'go_module', 'github.com/boru-lang/boru/pure/format/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8129687512580623684', 'parent_module', 'pure/format/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8129687512580623684', 'path', 'pure/format/go/normalize');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8129687512580623684', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:8229824688576755094', 'SoftwareModule', 'praxis/sqlite/go/query package', 'praxis/sqlite/go/query package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8229824688576755094', 'go_module', 'github.com/boru-lang/boru/praxis/sqlite/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8229824688576755094', 'parent_module', 'praxis/sqlite/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8229824688576755094', 'path', 'praxis/sqlite/go/query');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8229824688576755094', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:8275629451197117420', 'SoftwareModule', 'lang/go module', 'lang/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8275629451197117420', 'go_module', 'github.com/boru-lang/boru/lang/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8275629451197117420', 'path', 'lang/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8275629451197117420', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8275629451197117420', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:8388100742731023016', 'SoftwareModule', 'praxis/sqlite/go module', 'praxis/sqlite/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8388100742731023016', 'go_module', 'github.com/boru-lang/boru/praxis/sqlite/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8388100742731023016', 'path', 'praxis/sqlite/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8388100742731023016', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8388100742731023016', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:8458944579440782000', 'SoftwareModule', 'pure/go module', 'pure/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8458944579440782000', 'go_module', 'github.com/boru-lang/boru/pure/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8458944579440782000', 'path', 'pure/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8458944579440782000', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8458944579440782000', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:8510456149577622584', 'SoftwareModule', 'examples/go/tier5 package', 'examples/go/tier5 package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8510456149577622584', 'go_module', 'github.com/boru-lang/boru/examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8510456149577622584', 'parent_module', 'examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8510456149577622584', 'path', 'examples/go/tier5');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8510456149577622584', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:8569464042484896084', 'SoftwareModule', 'test/go/release package', 'test/go/release package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8569464042484896084', 'go_module', 'github.com/boru-lang/boru/test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8569464042484896084', 'parent_module', 'test/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8569464042484896084', 'path', 'test/go/release');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8569464042484896084', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:8594944161399602486', 'SoftwareModule', 'examples/go module', 'examples/go module', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8594944161399602486', 'go_module', 'github.com/boru-lang/boru/examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8594944161399602486', 'path', 'examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8594944161399602486', 'unit', 'go-module');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8594944161399602486', 'workspace_member', 'true');
INSERT INTO entities VALUES ('ent:SoftwareModule:8650101979302333988', 'SoftwareModule', 'cmd/go/boru package', 'cmd/go/boru package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8650101979302333988', 'go_module', 'github.com/boru-lang/boru/cmd/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8650101979302333988', 'parent_module', 'cmd/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8650101979302333988', 'path', 'cmd/go/boru');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:8650101979302333988', 'unit', 'go-package');
INSERT INTO entities VALUES ('ent:SoftwareModule:930920910533794572', 'SoftwareModule', 'examples/go/tier4 package', 'examples/go/tier4 package', 'accepted');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:930920910533794572', 'go_module', 'github.com/boru-lang/boru/examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:930920910533794572', 'parent_module', 'examples/go');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:930920910533794572', 'path', 'examples/go/tier4');
INSERT INTO entity_attributes VALUES ('ent:SoftwareModule:930920910533794572', 'unit', 'go-package');
INSERT INTO assertions VALUES ('ast:1005706839475592766', 'ent:SoftwareModule:6138890772745567556', 'part_of', 'entity', 'ent:SoftwareModule:8594944161399602486', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1005706839475592766', 'src:go-tree', 'examples/go/tier0', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1029885292363430004', 'ent:Document:1661432640943029033', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1029885292363430004', 'src:ts-parity-audit', 'title', 'TS-PARITY-AUDIT.0 — the parser battery does not agree with parser/go', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1048763594130214961', 'ent:SoftwareModule:591370078981669488', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1048763594130214961', 'src:go-tree', 'test/go/engspec', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1059710798929659786', 'ent:Document:5573904745661124236', 'supports', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1059710798929659786', 'src:readme', 'Use boru from Go', '[`parser`](parser/go/README.md) | source text to values', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1060716383875432237', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:2056558553029598576', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1060716383875432237', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/host/term/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1126534628156470241', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1126534628156470241', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1147348943755751326', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:4386785925506277682', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1147348943755751326', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/test/specfix v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1208969867833784922', 'ent:SoftwareModule:8594944161399602486', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1208969867833784922', 'src:go-work', 'use block', './examples/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1291087365743607224', 'ent:SoftwareModule:8275629451197117420', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/lang/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1291087365743607224', 'src:gomod:lang-go', 'module directive', 'module github.com/boru-lang/boru/lang/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:131476052991904432', 'ent:Document:57595549560044982', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:131476052991904432', 'src:type-node-fusion', 'title', 'One object, one seam — the type-node fusion design', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1342996952713881298', 'ent:Document:344775029881685624', 'related_to', 'entity', 'ent:Document:4099203920617049978', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1342996952713881298', 'src:cli-base-layer', '2.4 Defects found by this review', 'Open item 4 of `INTERPRETER-PERF-HANDOVER.0.md`', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1374144917814367558', 'ent:Concept:3854395902791518463', 'has_attribute', 'literal', NULL, '"concatenative"', 'String', NULL, NULL, 0.98, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1374144917814367558', 'src:readme', 'intro', 'Underneath, boru is concatenative: words can equally take their arguments from a value stack', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1536707264993433580', 'ent:SoftwareModule:4559967244660037230', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1536707264993433580', 'src:gomod:basic-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1545039560413506195', 'ent:Document:3599323751959718490', 'supports', 'entity', 'ent:SoftwareModule:6029919627391929458', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1545039560413506195', 'src:readme', 'Use boru from Go', '[`sdk`](praxis/sdk/go/README.md) | the API words: `list`, `create`, `load`, `update` and `remove` over an entity of a service''s API', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1615036799797522109', 'ent:Document:2168448879393025844', 'supports', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1615036799797522109', 'src:boru-viz', 'Architecture — what is new', '`lang/go/modules/viz.go` — `BuildVizModule` scaffold', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1706642363786993352', 'ent:SoftwareModule:2056558553029598576', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/host/term/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1706642363786993352', 'src:gomod:host-term-go', 'module directive', 'module github.com/boru-lang/boru/host/term/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1731838044320190440', 'ent:Product:9122085017676103232', 'part_of', 'entity', 'ent:SoftwareModule:4361728672720029650', NULL, NULL, NULL, NULL, 0.97, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1731838044320190440', 'src:readme', 'Repository layout', 'cmd/go/ | The boru CLI / REPL', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1778398845817128450', 'ent:SoftwareModule:4629987360876655630', 'part_of', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1778398845817128450', 'src:go-tree', 'lang/go/native', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1787176291360062660', 'ent:Document:5807284485979550128', 'supports', 'entity', 'ent:Concept:4587555710592773395', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1787176291360062660', 'src:adr-004-refinement', 'Why it exists', 'ADR-004 describes a default but not a system.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1795605286754417159', 'ent:SoftwareModule:4386785925506277682', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/test/specfix"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1795605286754417159', 'src:gomod:test-specfix', 'module directive', 'module github.com/boru-lang/boru/test/specfix', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1803749198783100155', 'ent:SoftwareModule:5919856352625365594', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1803749198783100155', 'src:gomod:calc-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1819161060859095213', 'ent:Document:5425351325296214717', 'supports', 'entity', 'ent:SoftwareModule:8594944161399602486', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1819161060859095213', 'src:agents', 'Repository layout', 'examples/go/ | A CLI on each tier, 0 to 5, from the kernel alone to the whole language — the code of examples/README.md, "Building a CLI on boru".', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:182716198357888821', 'ent:Document:7308074811740152317', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:182716198357888821', 'src:type-representation-audit', '0. The three layers', 'The bug lives entirely in the third layer.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:186766647389051370', 'ent:SoftwareModule:1733274458918947012', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:186766647389051370', 'src:gomod:pure-query-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:1870579735210236434', 'ent:Document:2168448879393025844', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1870579735210236434', 'src:boru-viz', 'title', 'boru:viz — diagram source generation from arbitrary data structures', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:1910960561653111690', 'ent:SoftwareModule:4765954660468613608', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:1910960561653111690', 'src:go-tree', 'test/go/cliexamples', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2005187523008322207', 'ent:SoftwareModule:2056558553029598576', 'depends_on', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2005187523008322207', 'src:gomod:host-term-go', 'require block', 'github.com/boru-lang/boru/basic/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2029270893906776774', 'ent:SoftwareModule:8510456149577622584', 'part_of', 'entity', 'ent:SoftwareModule:8594944161399602486', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2029270893906776774', 'src:go-tree', 'examples/go/tier5', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2056162200929114702', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:8388100742731023016', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2056162200929114702', 'src:cli-base-layer', '3.6 What moves where', 'Done for `praxis-sqlite`, part 1. The table store is a module,', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2070835762610911946', 'ent:Document:6399157315994008191', 'supports', 'entity', 'ent:Concept:3854395902791518463', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2070835762610911946', 'src:readme', 'Documentation', 'Style Guide', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:208113263610685059', 'ent:Document:6365117728439220984', 'supports', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:208113263610685059', 'src:readme', 'Use boru from Go', '[`host`](host/go/README.md) | the engine a Go program embeds boru with', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2099674608751247787', 'ent:SoftwareModule:5138375578915662736', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2099674608751247787', 'src:go-work', 'use block', './test/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2174589708589527462', 'ent:SoftwareModule:5138375578915662736', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/test/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2174589708589527462', 'src:gomod:test-go', 'module directive', 'module github.com/boru-lang/boru/test/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2188570018987729818', 'ent:Document:4594023570607286819', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.98, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2188570018987729818', 'src:audit', 'title', 'Lang/Eng Content Audit — and the Types-Module Proposal', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2190303907985753377', 'ent:Document:3955423872539901697', 'supports', 'entity', 'ent:Concept:3854395902791518463', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2190303907985753377', 'src:readme', 'Documentation', 'How-To Guides | You have a specific task and want a recipe.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2248842587382518882', 'ent:SoftwareModule:6880925540299607712', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2248842587382518882', 'src:go-tree', 'praxis/go/process', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2279686727310442005', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:2056558553029598576', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2279686727310442005', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/host/term/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2284355385633002247', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2284355385633002247', 'src:cli-base-layer', '3.6 What moves where', 'Done for `praxis`, slice 1. The module `praxis/go` exists', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2308356135508106004', 'ent:Document:5292060467150439417', 'mentions', 'entity', 'ent:Concept:3854395902791518463', NULL, NULL, NULL, NULL, 0.9, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2308356135508106004', 'src:readme', 'Documentation', 'Non-Uniformity Register | You want the recorded deviations from the language''s uniform rules, each pending, resolved, or explicitly allowed.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2313048313946518913', 'ent:Product:8635404738244704660', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 0.98, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2313048313946518913', 'src:agents', 'Repository layout', 'utils/ | A coreutils subset written in boru — real programs that prove the CLI story (argv, exit codes, streams, baked permissions).', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2321418037316607481', 'ent:SoftwareModule:5919856352625365594', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2321418037316607481', 'src:gomod:calc-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2336430562124966644', 'ent:SoftwareModule:7001947078799393000', 'part_of', 'entity', 'ent:SoftwareModule:8594944161399602486', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2336430562124966644', 'src:go-tree', 'examples/go/tier1', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2358255856336626513', 'ent:SoftwareModule:1570202445143575918', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2358255856336626513', 'src:go-tree', 'test/go/register', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2358589511589821952', 'ent:Document:2617474075383556899', 'related_to', 'entity', 'ent:Document:3705708237177253615', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2358589511589821952', 'src:full-compilation-handoff', 'Where the work is', 'What remains of Stage 4 is the bind twins', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2392523954814741926', 'ent:Document:2131831812786897008', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2392523954814741926', 'src:coverage-parity', 'title', 'ENG-COVERAGE-PARITY.0 — the standalone 100%/100% program for the kernel twins', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2457753349338579625', 'ent:Document:4990200910103175455', 'supports', 'entity', 'ent:Product:9122085017676103232', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2457753349338579625', 'src:readme', 'Documentation', 'CLI Reference | You want to drive the boru binary from the shell.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2510153559955756366', 'ent:Concept:7376417356888575267', 'part_of', 'entity', 'ent:Product:5770789618934008141', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2510153559955756366', 'src:agents', 'Task router', 'The executable language spec (the rows tests run against) | lang/spec/*.tsv', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2525203554473907205', 'ent:SoftwareModule:930920910533794572', 'part_of', 'entity', 'ent:SoftwareModule:8594944161399602486', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2525203554473907205', 'src:go-tree', 'examples/go/tier4', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2540468806428749134', 'ent:Document:6530492092199848435', 'related_to', 'entity', 'ent:Document:6813571866310634100', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2540468806428749134', 'src:nur-round6-handover', 'introduction', 'project-wide state page is', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2546454704586227304', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2546454704586227304', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/basic/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2561606394978857508', 'ent:SoftwareModule:6296420112282882624', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2561606394978857508', 'src:gomod:host-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2569313105367337926', 'ent:SoftwareModule:5973499514960272820', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2569313105367337926', 'src:gomod:pure-format-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2608375789644467266', 'ent:Document:5807284485979550128', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2608375789644467266', 'src:adr-004-refinement', 'title', 'ADR-004 refinement — argument-handling categories', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2628697702460836063', 'ent:SoftwareModule:4818611538248276434', 'depends_on', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2628697702460836063', 'src:gomod:praxis-go', 'require block', 'github.com/boru-lang/boru/basic/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2650141132074711437', 'ent:Product:9122085017676103232', 'supports', 'entity', 'ent:Concept:5837115061456563631', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2650141132074711437', 'src:agents', 'First: let the tool document itself', 'The boru CLI documents both the language and itself, and that output is generated from the live engine', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2715059142140383747', 'ent:Document:6826301367689934786', 'supports', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2715059142140383747', 'src:readme', 'Use boru from Go', '[`basic`](basic/go/README.md) | definitions, functions, generics, the control and stack words', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2723634099132606794', 'ent:SoftwareModule:6593066646693189802', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/tools/vetcopies"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2723634099132606794', 'src:gomod:tools-vetcopies', 'module directive', 'module github.com/boru-lang/boru/tools/vetcopies', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:277882240079428598', 'ent:Document:866015581567520418', 'supports', 'entity', 'ent:SoftwareModule:2056558553029598576', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:277882240079428598', 'src:readme', 'Use boru from Go', '[`term`](host/term/go/README.md) | the terminal a REPL built on `host` reads at', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2833908045867145051', 'ent:Document:2072292866942232780', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2833908045867145051', 'src:readme', 'Use boru from Go', '[`core`](core/go/README.md) | the kernel: values, the step loop, and the host''s own words', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2885829807177355299', 'ent:Document:1850714206785125371', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2885829807177355299', 'src:higher-order-functions', '3. The one rule that explains most of the surprises', 'That rule is coherent, and it is the source of every', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2891527885725975632', 'ent:Document:4099203920617049978', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2891527885725975632', 'src:interpreter-perf-handover', 'title', 'Handover: interpreter performance and the Value no-copy policy', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:2916090675985768180', 'ent:SoftwareModule:1636697040392971906', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2916090675985768180', 'src:go-tree', 'test/go/tiergate', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2931359232105213441', 'ent:SoftwareModule:6029919627391929458', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2931359232105213441', 'src:gomod:praxis-sdk-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2952545359687614650', 'ent:SoftwareModule:4818611538248276434', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2952545359687614650', 'src:gomod:praxis-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2978727556764038786', 'ent:SoftwareModule:1545463725748991690', 'part_of', 'entity', 'ent:SoftwareModule:8594944161399602486', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2978727556764038786', 'src:go-tree', 'examples/go/terminal', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2979279625592738698', 'ent:SoftwareModule:1529704399546216258', 'part_of', 'entity', 'ent:SoftwareModule:4192460694199531608', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2979279625592738698', 'src:go-tree', 'wpg/serve', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:2992002734803509463', 'ent:SoftwareModule:4361728672720029650', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:2992002734803509463', 'src:gomod:cmd-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3002920817860690706', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3002920817860690706', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/basic/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:303023300656590935', 'ent:Document:1344160336771235777', 'supports', 'entity', 'ent:Concept:3854395902791518463', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:303023300656590935', 'src:readme', 'Documentation', 'Explanation | You want to understand why boru is the way it is.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3035410735853612785', 'ent:Document:379453762462536068', 'supports', 'entity', 'ent:SoftwareModule:8388100742731023016', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3035410735853612785', 'src:readme', 'Use boru from Go', '[`sqlite`](praxis/sqlite/go/README.md) | the SQLite table store a read of a table fills and `boru:query` reads', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3058533058051473204', 'ent:SoftwareModule:4361728672720029650', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3058533058051473204', 'src:gomod:cmd-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3093192153548235870', 'ent:Document:3112195439682013779', 'related_to', 'entity', 'ent:Document:3705708237177253615', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3093192153548235870', 'src:full-compilation-review', 'Status', 'The staging correction is also written into the design itself as §10''s dated amendment, so the design stays the authority on what is planned.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3106644752964685585', 'ent:Document:1091391126198004904', 'supports', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3106644752964685585', 'src:readme', 'Use boru from Go', '[`format`](pure/format/go/README.md) | the formats a value is read from and written as', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:311117795035296475', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:311117795035296475', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:314582934812456120', 'ent:Document:3904106568037504161', 'mentions', 'entity', 'ent:Concept:5837115061456563631', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:314582934812456120', 'src:agents', 'First: let the tool document itself', 'Before grepping source or guessing a word''s signature, ask the binary.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3155371871007005577', 'ent:Document:8875579216819453768', 'supports', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3155371871007005577', 'src:go-ts-parity', 'The measurement', 'the parity gap is the uncovered surface', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3159062906562483873', 'ent:SoftwareModule:8458944579440782000', 'depends_on', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3159062906562483873', 'src:gomod:pure-go', 'require block', 'github.com/boru-lang/boru/check/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3161899718602361262', 'ent:Document:1104253780949538907', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3161899718602361262', 'src:full-compilation-assessment', 'title', 'Full compilation: progress assessment and forecast', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3178522596510652426', 'ent:SoftwareModule:6706536563979604982', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3178522596510652426', 'src:gomod:parser-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3211344478610580799', 'ent:Concept:3854395902791518463', 'related_to', 'entity', 'ent:Concept:4587555710592773395', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3211344478610580799', 'src:readme', 'Forward arguments', 'the defining feature of the surface syntax is forward arguments', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3217052068632183309', 'ent:Document:5175176782070740682', 'supports', 'entity', 'ent:SoftwareModule:4361728672720029650', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3217052068632183309', 'src:boru-infoview', 'Architecture — what is new', '`cmd/go/internal/lsp/` — inlay hints, hover, code actions, `boru/stackAt`', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3221355754289489647', 'ent:SoftwareModule:4818611538248276434', 'depends_on', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3221355754289489647', 'src:gomod:praxis-go', 'require block', 'github.com/boru-lang/boru/pure/format/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3240903324070016799', 'ent:SoftwareModule:5061749163868631096', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3240903324070016799', 'src:go-tree', 'test/go/aritygate', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3249308603671750244', 'ent:Document:208373100487963948', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3249308603671750244', 'src:paren-restep-rule', 'title', 'The paren re-step rule', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3261162321000951212', 'ent:SoftwareModule:4386785925506277682', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3261162321000951212', 'src:go-work', 'use block', './test/specfix', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3331323702860281119', 'ent:Document:203462101593576208', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.9, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3331323702860281119', 'src:value-no-copy', '1. Verdict', 'is a 104-byte struct that the', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3352851866239796159', 'ent:SoftwareModule:4361728672720029650', 'depends_on', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3352851866239796159', 'src:gomod:cmd-go', 'require block', 'github.com/boru-lang/boru/praxis/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3372630092638621091', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3372630092638621091', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3381327632236631634', 'ent:SoftwareModule:6296420112282882624', 'depends_on', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3381327632236631634', 'src:gomod:host-go', 'require block', 'github.com/boru-lang/boru/basic/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3403696920751819838', 'ent:Document:203462101593576208', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3403696920751819838', 'src:value-no-copy', 'title', 'The no-copy policy for Values: impact, refactor plan, performance estimate', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3427363101233560350', 'ent:Document:8751021793288559660', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3427363101233560350', 'src:canon-roundtrip', 'title', 'CANON-ROUNDTRIP — canon always round-trips', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3438862149494160814', 'ent:SoftwareModule:4589894982256403754', 'part_of', 'entity', 'ent:SoftwareModule:4361728672720029650', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3438862149494160814', 'src:go-tree', 'cmd/go/genhelp', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3465348414959820610', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:8388100742731023016', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3465348414959820610', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/praxis/sqlite/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:351832070028345115', 'ent:SoftwareModule:4125120573695539350', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:351832070028345115', 'src:go-tree', 'test/go/langspec', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3523129879307305369', 'ent:SoftwareModule:6636280040905192596', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3523129879307305369', 'src:go-tree', 'praxis/go/bodymod', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3559970336766921819', 'ent:SoftwareModule:6029919627391929458', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3559970336766921819', 'src:gomod:praxis-sdk-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:362581806158443442', 'ent:Document:4472215996454426427', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:362581806158443442', 'src:go-module-graph', 'title', 'Go module graph and per-module coverage', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3638585912070898551', 'ent:SoftwareModule:2743447555017947252', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3638585912070898551', 'src:go-tree', 'praxis/go/stackform', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3655429823898545841', 'ent:Document:5313783338663858074', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3655429823898545841', 'src:reload-invalidation', '5. The design', 'replace the per-invoke DepSnap walk with a per-ref valid', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3681406073244961439', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:1733274458918947012', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3681406073244961439', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/pure/query/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3691658807573243591', 'ent:SoftwareModule:8594944161399602486', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/examples/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3691658807573243591', 'src:gomod:examples-go', 'module directive', 'module github.com/boru-lang/boru/examples/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3727255686445494517', 'ent:SoftwareModule:3568378724923050340', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3727255686445494517', 'src:go-tree', 'test/go/specgen', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3757837650084282130', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3757837650084282130', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/pure/format/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3820981091835606929', 'ent:SoftwareModule:4361728672720029650', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3820981091835606929', 'src:gomod:cmd-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3846050056300141651', 'ent:Document:4594023570607286819', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3846050056300141651', 'src:audit', '7A', 'the parser emits kernel STRUCTURAL MARKERS; the engine lowers each marker to word dispatches', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:390873653478678347', 'ent:SoftwareModule:2056558553029598576', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:390873653478678347', 'src:go-work', 'use block', './host/term/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3920652462130679270', 'ent:SoftwareModule:4818611538248276434', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/praxis/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3920652462130679270', 'src:gomod:praxis-go', 'module directive', 'module github.com/boru-lang/boru/praxis/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3940080421122549792', 'ent:Document:203047846460430642', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3940080421122549792', 'src:decl-grammar', 'title', 'DECLARATIVE-GRAMMAR.0 — one grammar artifact for both parser twins', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3943803469274392275', 'ent:Document:6482726874773933255', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3943803469274392275', 'src:basic-check-cut', 'title', 'BASIC-CHECK-CUT.0 — removing `basic`''s dependency on `check`', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3961582000450228247', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:6029919627391929458', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3961582000450228247', 'src:cli-base-layer', '3.6 What moves where', 'Done for `praxis-sdk`, part 1. The API words are a module,', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:3975062872275949762', 'ent:SoftwareModule:1914904035458649572', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3975062872275949762', 'src:go-tree', 'praxis/go/describe', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:3984877318443726884', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:3984877318443726884', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/pure/format/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:398845294685249776', 'ent:Document:3112195439682013779', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:398845294685249776', 'src:full-compilation-review', 'title', 'Full compilation — the plan re-examined: realism, strategy, algorithm', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:404427535572241456', 'ent:SoftwareModule:8388100742731023016', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:404427535572241456', 'src:gomod:praxis-sqlite-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4109835522011898628', 'ent:Concept:3854395902791518463', 'has_attribute', 'literal', NULL, '"typed, word-based query language"', 'String', NULL, NULL, 0.98, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4109835522011898628', 'src:readme', 'intro', 'boru is a typed, word-based query language.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4129485658791420324', 'ent:Concept:2039420555596601682', 'part_of', 'entity', 'ent:Product:9122085017676103232', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4129485658791420324', 'src:readme', 'Overview', 'a secrets vault', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4132647548202864129', 'ent:Document:4618181878588391523', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4132647548202864129', 'src:core-ts-coverage', 'title', 'CORE-TS-COVERAGE.0 — taking core/ts from 62% to 100%', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4168312183629642253', 'ent:Document:4348651878951052075', 'related_to', 'entity', 'ent:Document:3112195439682013779', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4168312183629642253', 'src:handler-migration-line', 'Status', 'from the velocity review (FULL-COMPILATION-REVIEW.0.md §3.4 and §5, step S2)', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4197564821761191420', 'ent:Document:6813571866310634100', 'related_to', 'entity', 'ent:Document:6123925152653429040', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4197564821761191420', 'src:session-handover', 'Direction', 'records the removal', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4235718707717393125', 'ent:SoftwareModule:4648368824093240216', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 0.98, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4235718707717393125', 'src:go-tree', 'editors/tree-sitter/bindings/go/go.mod', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4247002761012787571', 'ent:Document:4529681846923033548', 'supports', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4247002761012787571', 'src:module-views', 'Context', 'the renderer''s kind set is **closed**', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4284414042410976901', 'ent:Document:3037297855229661334', 'supports', 'entity', 'ent:SoftwareModule:1733274458918947012', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4284414042410976901', 'src:readme', 'Use boru from Go', '[`query`](pure/query/go/README.md) | the query languages behind `mini`', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4297851351192324164', 'ent:Document:7308074811740152317', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4297851351192324164', 'src:type-representation-audit', 'title', 'What a type name denotes — a representation audit', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4299279342547359938', 'ent:Document:5175176782070740682', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4299279342547359938', 'src:boru-infoview', 'title', 'boru infoview — the stack at the cursor', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:432367821372965973', 'ent:Document:5625436605810639871', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:432367821372965973', 'src:voxgig-boru-handover', 'title', 'Handover: the voxgig-boru libraries on main, stopped mid interpreter-entry pass', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4367944145334365650', 'ent:SoftwareModule:4559967244660037230', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4367944145334365650', 'src:go-work', 'use block', './basic/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:43779695538883082', 'ent:SoftwareModule:6029919627391929458', 'depends_on', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:43779695538883082', 'src:gomod:praxis-sdk-go', 'require block', 'github.com/boru-lang/boru/check/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4463562080559594699', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4463562080559594699', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/praxis/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4480815059052716842', 'ent:Document:3033449033081344602', 'supports', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4480815059052716842', 'src:agents', 'Working in the code', 'The embedding layer — the engine a Go program embeds boru with: the one recipe every registry is built by, the twin registry the static check runs on, the one error type made at the boundary, the session whose line is a transaction, and the REPL loop over it | host/go/CLAUDE.md', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4539802379148808939', 'ent:Document:3080274854606714513', 'mentions', 'entity', 'ent:Concept:3854395902791518463', NULL, NULL, NULL, NULL, 0.9, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4539802379148808939', 'src:readme', 'Documentation', 'Architecture Design Record | You want the key architectural decisions and the reasoning behind them.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4576340804138760341', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4576340804138760341', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/praxis/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:459410346719323347', 'ent:Document:520435226487613788', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 0.9, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:459410346719323347', 'src:readme', 'Repository layout', 'Internal design notes and proposals.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4605160037939659790', 'ent:Document:4880036076125012648', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4605160037939659790', 'src:hot-code-loading', 'title', 'A report on boru''s **hot code loading** ability', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4612415069094517838', 'ent:Document:4099203920617049978', 'related_to', 'entity', 'ent:Document:6813571866310634100', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4612415069094517838', 'src:interpreter-perf-handover', 'introduction', 'project-wide current-state page is', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4716977050145600549', 'ent:SoftwareModule:7751674243328693612', 'part_of', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4716977050145600549', 'src:go-tree', 'pure/go/modules', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4765339225869748057', 'ent:SoftwareModule:4386785925506277682', 'depends_on', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4765339225869748057', 'src:gomod:test-specfix', 'require block', 'github.com/boru-lang/boru/check/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4783786480412209514', 'ent:SoftwareModule:4192460694199531608', 'depends_on', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4783786480412209514', 'src:gomod:wpg', 'require block', 'github.com/boru-lang/boru/praxis/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4824686162410486976', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4824686162410486976', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/pure/format/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4877857793539633559', 'ent:SoftwareModule:4361728672720029650', 'depends_on', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4877857793539633559', 'src:gomod:cmd-go', 'require block', 'github.com/boru-lang/boru/lang/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4898603144641696747', 'ent:Document:1913611373576952100', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4898603144641696747', 'src:state-machines', 'title', 'Design for general-purpose **state machines** in boru — a builtin', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4900830337470257954', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4900830337470257954', 'src:cli-base-layer', '3.6 What moves where', '**Content types move to their own package and set**', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:4943879939398873664', 'ent:SoftwareModule:8458944579440782000', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4943879939398873664', 'src:gomod:pure-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:4950098273738144333', 'ent:SoftwareModule:4598127138166596702', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/test/solardemo"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:4950098273738144333', 'src:gomod:test-solardemo', 'module directive', 'module github.com/boru-lang/boru/test/solardemo', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:498719354177418635', 'ent:Document:1883819548225057950', 'supports', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:498719354177418635', 'src:readme', 'Use boru from Go', '[`check`](check/go/README.md) | the static check', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5008162639212879284', 'ent:SoftwareModule:8229824688576755094', 'part_of', 'entity', 'ent:SoftwareModule:8388100742731023016', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5008162639212879284', 'src:go-tree', 'praxis/sqlite/go/query', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5011058689829957126', 'ent:SoftwareModule:8388100742731023016', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5011058689829957126', 'src:gomod:praxis-sqlite-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5023113838925304513', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5023113838925304513', 'src:cli-base-layer', '4.6 As built', 'Done for `host`. The engine is a module, `host/go`, whose package `host`', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5120386744242056981', 'ent:SoftwareModule:6593066646693189802', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5120386744242056981', 'src:go-work', 'use block', './tools/vetcopies', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5134147648858433923', 'ent:SoftwareModule:1233405937600519274', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5134147648858433923', 'src:go-tree', 'praxis/go/capabilities', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5141115286805826705', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:6029919627391929458', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5141115286805826705', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/praxis/sdk/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5148392940750678556', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5148392940750678556', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/basic/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5182428119890841234', 'ent:Document:3112195439682013779', 'related_to', 'entity', 'ent:Document:1104253780949538907', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5182428119890841234', 'src:full-compilation-review', 'Status', 'is the baseline this note re-measures three days later', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5207441368890841702', 'ent:SoftwareModule:4649213611129802780', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5207441368890841702', 'src:go-tree', 'test/go/startupgate', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5214003688923155039', 'ent:SoftwareModule:6706536563979604982', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5214003688923155039', 'src:go-work', 'use block', './parser/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5232848138471645414', 'ent:SoftwareModule:1512478893295979458', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5232848138471645414', 'src:go-tree', 'test/go/sentinelgate', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5256016689838784468', 'ent:Document:1913611373576952100', 'supports', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5256016689838784468', 'src:state-machines', 'Scope decisions (agreed)', 'State machines ship as the `boru:state` module', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5292310927177259107', 'ent:Document:3975315604926968422', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5292310927177259107', 'src:agents', 'Working in the code', 'Engine kernel — types, values, signatures, matching, the step loop | core/go/CLAUDE.md', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5299360540819444675', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5299360540819444675', 'src:cli-base-layer', '3.5 The mechanism', 'A small addition to `core.Registry`:', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:531678653838130448', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:531678653838130448', 'src:cli-base-layer', '3.6 What moves where', 'Done for `pure`, slice 1. The module `pure/go` holds the Boolean and', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:534673202546082326', 'ent:SoftwareModule:6296420112282882624', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/host/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:534673202546082326', 'src:gomod:host-go', 'module directive', 'module github.com/boru-lang/boru/host/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5359122693730754691', 'ent:SoftwareModule:6519065918608370232', 'part_of', 'entity', 'ent:SoftwareModule:4192460694199531608', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5359122693730754691', 'src:go-tree', 'wpg/wasm', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:547010579821423905', 'ent:SoftwareModule:6296420112282882624', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:547010579821423905', 'src:gomod:host-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5508872467407668229', 'ent:Document:3705708237177253615', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5508872467407668229', 'src:full-compilation', 'title', 'Full compilation — the total lowering design', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5532600402363181981', 'ent:Document:7770110494347118706', 'supports', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5532600402363181981', 'src:agents', 'Working in the code', 'Language layer — native words, modules, registry, help/describe, and the host''s side of the capabilities | lang/go/CLAUDE.md', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5555847556064706927', 'ent:SoftwareModule:4192460694199531608', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5555847556064706927', 'src:go-work', 'use block', './wpg', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5569270398049625658', 'ent:Product:8635404738244704660', 'related_to', 'entity', 'ent:Product:4976123614970806523', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5569270398049625658', 'src:readme', 'Repository layout', 'utils/ | A coreutils subset written in boru (cat, wc, head, grep, …) — real programs, built with boru build.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5589670101945647091', 'ent:SoftwareModule:4648368824093240216', 'has_attribute', 'literal', NULL, '"github.com/tree-sitter/tree-sitter-boru"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5589670101945647091', 'src:gomod:editors-tree-sitter-bindings-go', 'module directive', 'module github.com/tree-sitter/tree-sitter-boru', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5611408655749975843', 'ent:Document:1661432640943029033', 'supports', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5611408655749975843', 'src:ts-parity-audit', 'the differential', 'After the fixes the differential is **0 divergences across 1,765 rows**.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5617686727151082252', 'ent:Document:1104253780949538907', 'related_to', 'entity', 'ent:Document:6813571866310634100', NULL, NULL, NULL, NULL, 0.9, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5617686727151082252', 'src:full-compilation-assessment', 'Status', 'the current-state page is SESSION-HANDOVER.0.md', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5680809140985063652', 'ent:Document:203462101593576208', 'related_to', 'entity', 'ent:Document:4099203920617049978', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5680809140985063652', 'src:value-no-copy', 'Companion documents', 'handover of the session that wrote this review', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5752370331192826008', 'ent:SoftwareModule:559301050642427014', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5752370331192826008', 'src:go-work', 'use block', './check/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5796304702191188158', 'ent:Document:4618181878588391523', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5796304702191188158', 'src:core-ts-coverage', 'The corpus is not the instrument', 'keep growing `core/spec` as a cross-engine spec, and stop treating it', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5799645053343114985', 'ent:SoftwareModule:5919856352625365594', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/calc/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5799645053343114985', 'src:gomod:calc-go', 'module directive', 'module github.com/boru-lang/boru/calc/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5857689591684338628', 'ent:SoftwareModule:3206322704985101556', 'part_of', 'entity', 'ent:SoftwareModule:8594944161399602486', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5857689591684338628', 'src:go-tree', 'examples/go/tier2', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5872086631131530189', 'ent:SoftwareModule:2013670336276694550', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5872086631131530189', 'src:go-work', 'use block', './core/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5904988754744837709', 'ent:SoftwareModule:4361728672720029650', 'depends_on', 'entity', 'ent:SoftwareModule:2056558553029598576', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5904988754744837709', 'src:gomod:cmd-go', 'require block', 'github.com/boru-lang/boru/host/term/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5930821328044133181', 'ent:SoftwareModule:5367147322922170554', 'part_of', 'entity', 'ent:SoftwareModule:1733274458918947012', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5930821328044133181', 'src:go-tree', 'pure/query/go/modules', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5931205904113488781', 'ent:Document:6482726874773933255', 'supports', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5931205904113488781', 'src:basic-check-cut', 'Status', '**Status:** COMPLETE (2026-08-08)', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:5973321309571076674', 'ent:SoftwareModule:3392918186289062290', 'part_of', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5973321309571076674', 'src:go-tree', 'host/go/repl', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:597418070918628022', 'ent:SoftwareModule:8458944579440782000', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:597418070918628022', 'src:gomod:pure-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5979998631631598522', 'ent:SoftwareModule:8388100742731023016', 'depends_on', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5979998631631598522', 'src:gomod:praxis-sqlite-go', 'require block', 'github.com/boru-lang/boru/praxis/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:5990443274012573938', 'ent:Document:8514639994279285633', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:5990443274012573938', 'src:root-module', 'The finding', '**The finding: `Value` alone closes over 75.7% of `core/go`.**', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6024405707462587556', 'ent:Document:481508614007064969', 'supports', 'entity', 'ent:Concept:3854395902791518463', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6024405707462587556', 'src:readme', 'Documentation', 'Reference | You need the precise behaviour of a syntax form, type, or word.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6035179162068367531', 'ent:SoftwareModule:6029919627391929458', 'depends_on', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6035179162068367531', 'src:gomod:praxis-sdk-go', 'require block', 'github.com/boru-lang/boru/praxis/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6045283981677202634', 'ent:SoftwareModule:5973499514960272820', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6045283981677202634', 'src:go-work', 'use block', './pure/format/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:608195790065140673', 'ent:SoftwareModule:8388100742731023016', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:608195790065140673', 'src:gomod:praxis-sqlite-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:609137037836241151', 'ent:SoftwareModule:1803770975490284134', 'part_of', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:609137037836241151', 'src:go-tree', 'basic/go/content', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6112159793123999904', 'ent:Document:4529681846923033548', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6112159793123999904', 'src:module-views', 'title', 'Design for **module-provided views and widgets** in boru', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6126261320244658502', 'ent:Document:7909760892914179248', 'supports', 'entity', 'ent:SoftwareModule:2056558553029598576', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6126261320244658502', 'src:agents', 'Working in the code', 'The terminal — the line editor a host''s REPL reads with, over chzyer/readline: what the library does that the module works round, the history file the module owns, the platforms, and the tests that drive it through a pseudo-terminal | host/term/go/CLAUDE.md', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:614781807138717856', 'ent:Document:6123925152653429040', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:614781807138717856', 'src:compiler-lane-removal', '3. Why plain `boru run` and `boru check` did not change', 'every reach into the recorder', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6156811224186656832', 'ent:Document:6731753747468347914', 'supports', 'entity', 'ent:SoftwareModule:4361728672720029650', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6156811224186656832', 'src:readme', 'Install', 'The command''s own [README](cmd/go/README.md) says more, among it how to run a program you did not write under a policy.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6160369784077875305', 'ent:Document:5774741150031044365', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6160369784077875305', 'src:completeness-review', 'title', 'Type checker + bytecode compiler — completeness review', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6197320912878839009', 'ent:Document:3534903004749141856', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6197320912878839009', 'src:content-addressing', 'title', 'CONTENT-ADDRESSING.0 — identity by hash, and what it would actually take', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6225417858211771997', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6225417858211771997', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/host/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6256392225698257797', 'ent:SoftwareModule:4361728672720029650', 'depends_on', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6256392225698257797', 'src:gomod:cmd-go', 'require block', 'github.com/boru-lang/boru/host/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6294168041362264130', 'ent:SoftwareModule:2013670336276694550', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/core/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6294168041362264130', 'src:gomod:core-go', 'module directive', 'module github.com/boru-lang/boru/core/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6299681106539820881', 'ent:Document:6186742803977787158', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6299681106539820881', 'src:boru-scry', 'title', 'boru:scry — a boru system''s knowledge of itself, as plain data', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6319169916434647920', 'ent:SoftwareModule:2056558553029598576', 'depends_on', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6319169916434647920', 'src:gomod:host-term-go', 'require block', 'github.com/boru-lang/boru/host/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6469487942185164948', 'ent:Document:1850714206785125371', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6469487942185164948', 'src:higher-order-functions', 'title', 'Higher-Order Functions in boru', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6506454126246230063', 'ent:SoftwareModule:559301050642427014', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/check/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6506454126246230063', 'src:gomod:check-go', 'module directive', 'module github.com/boru-lang/boru/check/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6509818802412515514', 'ent:SoftwareModule:6029919627391929458', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/praxis/sdk/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6509818802412515514', 'src:gomod:praxis-sdk-go', 'module directive', 'module github.com/boru-lang/boru/praxis/sdk/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6521849856932246353', 'ent:SoftwareModule:2056558553029598576', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6521849856932246353', 'src:gomod:host-term-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6548195097777338567', 'ent:SoftwareModule:8388100742731023016', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/praxis/sqlite/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6548195097777338567', 'src:gomod:praxis-sqlite-go', 'module directive', 'module github.com/boru-lang/boru/praxis/sqlite/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6553772186432594516', 'ent:SoftwareModule:4818611538248276434', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6553772186432594516', 'src:gomod:praxis-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6647416525922744756', 'ent:SoftwareModule:8458944579440782000', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6647416525922744756', 'src:go-work', 'use block', './pure/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6648564015033997779', 'ent:Document:5625436605810639871', 'related_to', 'entity', 'ent:Document:5292060467150439417', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6648564015033997779', 'src:voxgig-boru-handover', 'introduction', 'the answer-divergence ledger is', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6658327612052881629', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6658327612052881629', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6658861599137097393', 'ent:SoftwareModule:7077459973438563088', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6658861599137097393', 'src:go-tree', 'praxis/go/output', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:668078731239663174', 'ent:Document:7594380001231677524', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:668078731239663174', 'src:function-value-scope', 'title', 'Where a function value''s **free words** resolve', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6751125789591560468', 'ent:SoftwareModule:6075939839110930914', 'part_of', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6751125789591560468', 'src:go-tree', 'pure/go/help', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6781107551054246492', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6781107551054246492', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6783118704822344398', 'ent:SoftwareModule:4386785925506277682', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6783118704822344398', 'src:gomod:test-specfix', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6794564613671727587', 'ent:Document:5625436605810639871', 'related_to', 'entity', 'ent:Document:6813571866310634100', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6794564613671727587', 'src:voxgig-boru-handover', 'State at stop', 'it was merged with the round-6 handover (#527) into one', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6808572216593677144', 'ent:SoftwareModule:2976867914237416856', 'part_of', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6808572216593677144', 'src:go-tree', 'pure/format/go/grammar', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6860032272018226827', 'ent:Document:5175176782070740682', 'supports', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6860032272018226827', 'src:boru-infoview', 'Architecture — what is new', '`lang/go/checktrace.go` — the `CheckTrace` position→stack oracle', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6886385296006448675', 'ent:SoftwareModule:6296420112282882624', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6886385296006448675', 'src:gomod:host-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6921518929736430139', 'ent:Document:7349944459851435202', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6921518929736430139', 'src:wire-identity', 'title', 'Wire identity across product renames', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6923392492056908947', 'ent:Document:8089430617621044304', 'supports', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6923392492056908947', 'src:readme', 'Use boru from Go', '[`pure`](pure/go/README.md) | the pure words, which compute and change nothing', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6924428136035883321', 'ent:SoftwareModule:4818611538248276434', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6924428136035883321', 'src:gomod:praxis-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6939544502052218836', 'ent:SoftwareModule:4386785925506277682', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6939544502052218836', 'src:gomod:test-specfix', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6971541933488349891', 'ent:Document:8514639994279285633', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6971541933488349891', 'src:root-module', 'title', 'ROOT-MODULE-FEASIBILITY.0 — measuring a shared module below core and parser', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:6971877089875160938', 'ent:SoftwareModule:559301050642427014', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6971877089875160938', 'src:gomod:check-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:6972493073408726741', 'ent:Document:4099203920617049978', 'related_to', 'entity', 'ent:Document:203462101593576208', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:6972493073408726741', 'src:interpreter-perf-handover', 'The open thread', 'On 2026-10-09 the maintainer set this policy', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:699504737122703801', 'ent:Document:4880036076125012648', 'supports', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:699504737122703801', 'src:hot-code-loading', '2.3', 'Re-import **is** reload, today, for', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7011485005147552963', 'ent:SoftwareModule:4192460694199531608', 'supports', 'entity', 'ent:Concept:3854395902791518463', NULL, NULL, NULL, NULL, 0.9, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7011485005147552963', 'src:readme', 'Install', 'A wasm-powered browser playground is bundled in docs/index.html', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7019101754043141304', 'ent:Document:2308799538575712501', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7019101754043141304', 'src:core-ts-divergences', 'Why none of these were visible', 'An uncovered branch in one port is where a divergence hides', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7028462233072231023', 'ent:SoftwareModule:5454512477633663024', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7028462233072231023', 'src:go-tree', 'praxis/go/loader', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7044130325114909254', 'ent:SoftwareModule:4192460694199531608', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/wpg"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7044130325114909254', 'src:gomod:wpg', 'module directive', 'module github.com/boru-lang/boru/wpg', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7057177108001681650', 'ent:SoftwareModule:5456904822186475802', 'part_of', 'entity', 'ent:SoftwareModule:6029919627391929458', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7057177108001681650', 'src:go-tree', 'praxis/sdk/go/model', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7086283379346229301', 'ent:SoftwareModule:8569464042484896084', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7086283379346229301', 'src:go-tree', 'test/go/release', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7166989022638354176', 'ent:Document:7349944459851435202', 'supports', 'entity', 'ent:SoftwareModule:4361728672720029650', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7166989022638354176', 'src:wire-identity', 'Scope', 'This note covers `cmd/go/internal/wire`: keyring and export-bundle markers,', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7183916876065952465', 'ent:SoftwareModule:1733274458918947012', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7183916876065952465', 'src:go-work', 'use block', './pure/query/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7275836808111896582', 'ent:SoftwareModule:8388100742731023016', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7275836808111896582', 'src:go-work', 'use block', './praxis/sqlite/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7294700582288177136', 'ent:Product:4032424380612892464', 'created_by', 'entity', 'ent:Organization:8832543031059216933', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7294700582288177136', 'src:readme', 'Install', 'git clone https://github.com/boru-lang/boru', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7343653013969232792', 'ent:SoftwareModule:1733274458918947012', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/pure/query/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7343653013969232792', 'src:gomod:pure-query-go', 'module directive', 'module github.com/boru-lang/boru/pure/query/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7378591110863919168', 'ent:SoftwareModule:6296420112282882624', 'depends_on', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7378591110863919168', 'src:gomod:host-go', 'require block', 'github.com/boru-lang/boru/check/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7379487495924182141', 'ent:Document:151563006077061819', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7379487495924182141', 'src:compile-declaration-model', 'title', 'The compile declaration model', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7402507395496351209', 'ent:SoftwareModule:6029919627391929458', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7402507395496351209', 'src:go-work', 'use block', './praxis/sdk/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7445885944474783515', 'ent:SoftwareModule:5973499514960272820', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/pure/format/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7445885944474783515', 'src:gomod:pure-format-go', 'module directive', 'module github.com/boru-lang/boru/pure/format/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7447279695537175736', 'ent:Product:2046405728378673079', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 0.98, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7447279695537175736', 'src:agents', 'Repository layout', 'kg/ | The project knowledge graph: an evidence-backed boru pipeline and its generated bundle.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7451103933770258067', 'ent:SoftwareModule:5973499514960272820', 'depends_on', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7451103933770258067', 'src:gomod:pure-format-go', 'require block', 'github.com/boru-lang/boru/check/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:747512178358509988', 'ent:SoftwareModule:5919856352625365594', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:747512178358509988', 'src:go-work', 'use block', './calc/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7539861319230567453', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7539861319230567453', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/host/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:758093515468550172', 'ent:Product:8635404738244704660', 'related_to', 'entity', 'ent:Product:9122085017676103232', NULL, NULL, NULL, NULL, 0.9, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:758093515468550172', 'src:readme', 'Repository layout', 'real programs, built with boru build', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7593629403768385449', 'ent:Document:4472215996454426427', 'related_to', 'entity', 'ent:Product:2046405728378673079', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7593629403768385449', 'src:go-module-graph', 'Status', 'the same ground truth `kg/gomod.boru` reads to build the knowledge graph''s module view', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7607185066872890002', 'ent:SoftwareModule:1784901280776431866', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7607185066872890002', 'src:go-work', 'use block', './tools/puritygate', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7615045170465030694', 'ent:SoftwareModule:1969239217058330938', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7615045170465030694', 'src:go-tree', 'praxis/go/policy', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7616275222305495199', 'ent:SoftwareModule:8650101979302333988', 'part_of', 'entity', 'ent:SoftwareModule:4361728672720029650', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7616275222305495199', 'src:go-tree', 'cmd/go/boru', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7661116843982840438', 'ent:Product:5770789618934008141', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 0.98, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7661116843982840438', 'src:readme', 'Repository layout', 'lang/spec/ | Engine spec TSV files (the language''s executable spec).', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:767395016779850813', 'ent:Document:7594380001231677524', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:767395016779850813', 'src:function-value-scope', '1. Summary', 'The mechanism for the correct behaviour already exists and is already', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7685658149477398250', 'ent:Document:2617474075383556899', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7685658149477398250', 'src:full-compilation-handoff', 'title', 'Full compilation — handoff for the bind-twin line', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:775385941968716499', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:775385941968716499', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/lang/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7755298411277404593', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:2056558553029598576', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7755298411277404593', 'src:cli-base-layer', '5.1 As built', 'Done for `term`. The terminal is a module, `host/term/go`, whose package', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7779539385788013101', 'ent:SoftwareModule:4818611538248276434', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7779539385788013101', 'src:go-work', 'use block', './praxis/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7792791633885812892', 'ent:Document:1104253780949538907', 'related_to', 'entity', 'ent:Document:3705708237177253615', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7792791633885812892', 'src:full-compilation-assessment', 'Status', 'It answers two questions the running log does not: how likely the project is to reach the end state the directive names, and how much work is left', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7825661200694944199', 'ent:SoftwareModule:4361728672720029650', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7825661200694944199', 'src:go-work', 'use block', './cmd/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7828550185343127', 'ent:Document:4163489813681141089', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7828550185343127', 'src:agents', 'header', 'New to the repo? Skim README.md first.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7845026932222355385', 'ent:SoftwareModule:1733274458918947012', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7845026932222355385', 'src:gomod:pure-query-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7845877199095314962', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7845877199095314962', 'src:cli-base-layer', '3.6 What moves where', 'Done for `pure-format`, part 1b. The formats are a module,', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7845934897515342807', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:1733274458918947012', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7845934897515342807', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/pure/query/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7871378183277618507', 'ent:Document:57595549560044982', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7871378183277618507', 'src:type-node-fusion', '3. The design', 'The design: a type IS its node, and the node carries its content', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7875690729105221344', 'ent:Concept:3854395902791518463', 'related_to', 'entity', 'ent:Concept:4841193570246608846', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7875690729105221344', 'src:readme', 'intro', 'words can equally take their arguments from a value stack, which is what makes point-free pipelines compose', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:7909747909757794342', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7909747909757794342', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7916954283464366890', 'ent:SoftwareModule:4559967244660037230', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7916954283464366890', 'src:gomod:basic-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:7998361610052675041', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:4361728672720029650', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:7998361610052675041', 'src:cli-base-layer', '5. A REPL for the consumer''s CLI', 'boru''s own REPL then becomes a client of these layers with the full', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8016954231839958948', 'ent:SoftwareModule:5973499514960272820', 'depends_on', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8016954231839958948', 'src:gomod:pure-format-go', 'require block', 'github.com/boru-lang/boru/parser/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8110671262226892581', 'ent:SoftwareModule:5973499514960272820', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8110671262226892581', 'src:gomod:pure-format-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8143463681370129906', 'ent:SoftwareModule:4192460694199531608', 'depends_on', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8143463681370129906', 'src:gomod:wpg', 'require block', 'github.com/boru-lang/boru/lang/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8157638529959007093', 'ent:SoftwareModule:1309582964259687440', 'part_of', 'entity', 'ent:SoftwareModule:8594944161399602486', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8157638529959007093', 'src:go-tree', 'examples/go/tier3', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8181319311729779590', 'ent:Product:4976123614970806523', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8181319311729779590', 'src:cli-base-layer', '3.6 What moves where', 'Done for `praxis`, slice 14. The modules written in boru moved to', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8250066834165532769', 'ent:Product:1553508488248212663', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 0.98, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8250066834165532769', 'src:agents', 'Repository layout', 'spec/ | The Lean specification of the kernel: core/go as total Lean functions, checked against core/spec and against core/go itself (make -C spec check). The core only — nothing above it.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8305882503258666818', 'ent:SoftwareModule:4361728672720029650', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/cmd/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8305882503258666818', 'src:gomod:cmd-go', 'module directive', 'module github.com/boru-lang/boru/cmd/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8334090252473743925', 'ent:Document:2308799538575712501', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8334090252473743925', 'src:core-ts-divergences', 'title', 'CORE-TS-DIVERGENCES.1 — 135 measured core-level divergences, and where they hid', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8337433747184441830', 'ent:SoftwareModule:5496311751268331054', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8337433747184441830', 'src:go-tree', 'praxis/go/debugserve', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8360168369078766404', 'ent:Document:8875579216819453768', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8360168369078766404', 'src:go-ts-parity', 'title', 'GO-TS-PARITY.0 — full functional parity on core, parser and basic', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8365421299388318236', 'ent:Document:6381106884443446512', 'supports', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8365421299388318236', 'src:readme', 'Use boru from Go', '[`lang`](lang/go/README.md) | the whole language and its modules', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8369755353485161010', 'ent:SoftwareModule:6029919627391929458', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8369755353485161010', 'src:gomod:praxis-sdk-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8371000494406628667', 'ent:SoftwareModule:8458944579440782000', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/pure/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8371000494406628667', 'src:gomod:pure-go', 'module directive', 'module github.com/boru-lang/boru/pure/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8403942431365783117', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8403942431365783117', 'src:cli-base-layer', '5. A REPL for the consumer''s CLI', 'The parser refuses an unclosed list,', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8427787091950146539', 'ent:SoftwareModule:4116347247488215916', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8427787091950146539', 'src:go-tree', 'test/go/covergate', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8431105433431943162', 'ent:SoftwareModule:3811109287133014370', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8431105433431943162', 'src:go-tree', 'praxis/go/tuikit', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8442321727405125307', 'ent:SoftwareModule:6296420112282882624', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8442321727405125307', 'src:go-work', 'use block', './host/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8446894384725846001', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:1733274458918947012', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8446894384725846001', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/pure/query/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8454920308631501964', 'ent:SoftwareModule:5538679669608111902', 'part_of', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8454920308631501964', 'src:go-tree', 'praxis/go/fileinfo', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8455265472122248120', 'ent:SoftwareModule:8129687512580623684', 'part_of', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8455265472122248120', 'src:go-tree', 'pure/format/go/normalize', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8459506922991312545', 'ent:SoftwareModule:1733274458918947012', 'depends_on', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8459506922991312545', 'src:gomod:pure-query-go', 'require block', 'github.com/boru-lang/boru/check/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8482239705661853633', 'ent:Document:6123925152653429040', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8482239705661853633', 'src:compiler-lane-removal', 'title', 'the interpreter is the one execution path', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8494748028303573687', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8494748028303573687', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/praxis/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8541128347627473547', 'ent:Document:4348651878951052075', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8541128347627473547', 'src:handler-migration-line', 'title', 'The handler-migration line — a second session''s brief', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8559088752918568803', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8559088752918568803', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/lang/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:859379005577864411', 'ent:SoftwareModule:5138375578915662736', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:859379005577864411', 'src:gomod:test-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8606476400104716036', 'ent:Document:5313783338663858074', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8606476400104716036', 'src:reload-invalidation', 'title', 'How **hot code reloading** and **transparent compilation** coexist without', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8621004287723918345', 'ent:SoftwareModule:1784901280776431866', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/tools/puritygate"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8621004287723918345', 'src:gomod:tools-puritygate', 'module directive', 'module github.com/boru-lang/boru/tools/puritygate', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8638473926594381359', 'ent:SoftwareModule:1633412495372444656', 'part_of', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8638473926594381359', 'src:go-tree', 'lang/go/modules', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8698162062618742100', 'ent:Document:5811601143762689460', 'supports', 'entity', 'ent:SoftwareModule:4818611538248276434', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8698162062618742100', 'src:readme', 'Use boru from Go', '[`praxis`](praxis/go/README.md) | effects: the permissions model a host confines a program with', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8716285932257168968', 'ent:SoftwareModule:6029919627391929458', 'depends_on', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8716285932257168968', 'src:gomod:praxis-sdk-go', 'require block', 'github.com/boru-lang/boru/basic/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8719904037019400788', 'ent:SoftwareModule:1733274458918947012', 'depends_on', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8719904037019400788', 'src:gomod:pure-query-go', 'require block', 'github.com/boru-lang/boru/core/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8731733153397530894', 'ent:SoftwareModule:4598127138166596702', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8731733153397530894', 'src:go-work', 'use block', './test/solardemo', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8753776083565122130', 'ent:SoftwareModule:4517151722362921484', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8753776083565122130', 'src:go-tree', 'test/go/fissiongate', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8766136463173565626', 'ent:Document:6530492092199848435', 'related_to', 'entity', 'ent:Document:5292060467150439417', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8766136463173565626', 'src:nur-round6-handover', 'introduction', 'This page is for whoever picks up the Non-Uniformity Register (NUR.md) work', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8797070841074240725', 'ent:Document:6186742803977787158', 'supports', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8797070841074240725', 'src:boru-scry', 'Architecture', 'File layout: `pure/go/modules/scry.go`, `docs_scry.go`,', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8813970312285829151', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:1733274458918947012', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8813970312285829151', 'src:cli-base-layer', '3.6 What moves where', 'Done for `pure-query`, part 2. The query languages are a module,', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8820902757097961904', 'ent:SoftwareModule:3641482396164462740', 'part_of', 'entity', 'ent:SoftwareModule:5138375578915662736', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8820902757097961904', 'src:go-tree', 'test/go/docexamples', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:888601132524226634', 'ent:Document:6813571866310634100', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:888601132524226634', 'src:session-handover', 'title', 'Session handover — the full-compilation project', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8896064472685722395', 'ent:Document:344775029881685624', 'supports', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8896064472685722395', 'src:cli-base-layer', '0. The short version', '`lang` stays as the umbrella that installs', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8900139320682106130', 'ent:SoftwareModule:8008904276462120244', 'part_of', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8900139320682106130', 'src:go-tree', 'pure/go/formatter', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8906817403847498426', 'ent:SoftwareModule:8594944161399602486', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8906817403847498426', 'src:gomod:examples-go', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8927535347315204632', 'ent:Concept:6094411313845087998', 'part_of', 'entity', 'ent:Concept:2039420555596601682', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8927535347315204632', 'src:cli-md', 'The vault', 'HTTP wire protocol for secret provision', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8946871445019255259', 'ent:Document:8751021793288559660', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8946871445019255259', 'src:canon-roundtrip', 'The contract', '`canon v` renders a value as boru source text which, re-parsed,', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8955705768046061429', 'ent:Document:203047846460430642', 'supports', 'entity', 'ent:SoftwareModule:6706536563979604982', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8955705768046061429', 'src:decl-grammar', 'The contract', 'parser/go/grammar.json is the single source of the boru grammar''s STRUCTURE, loaded by both parsers', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8980294465687735737', 'ent:Product:1553508488248212663', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8980294465687735737', 'src:agents', 'Task router', 'The kernel stated in Lean — a machine-checked, executable description of core/go', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:8982543179606202117', 'ent:SoftwareModule:8275629451197117420', 'part_of', 'entity', 'ent:Product:4032424380612892464', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8982543179606202117', 'src:go-work', 'use block', './lang/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8988146166560042523', 'ent:SoftwareModule:4192460694199531608', 'depends_on', 'entity', 'ent:SoftwareModule:8458944579440782000', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8988146166560042523', 'src:gomod:wpg', 'require block', 'github.com/boru-lang/boru/pure/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:8989313594377163134', 'ent:SoftwareModule:2224184413468547100', 'part_of', 'entity', 'ent:SoftwareModule:8275629451197117420', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:8989313594377163134', 'src:go-tree', 'lang/go/test', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:9005985559159230451', 'ent:SoftwareModule:6209305093772670448', 'part_of', 'entity', 'ent:SoftwareModule:5973499514960272820', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:9005985559159230451', 'src:go-tree', 'pure/format/go/modules', NULL, 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:904321594586996527', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:6296420112282882624', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:904321594586996527', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/host/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:9058516104194385041', 'ent:SoftwareModule:4818611538248276434', 'depends_on', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:9058516104194385041', 'src:gomod:praxis-go', 'require block', 'github.com/boru-lang/boru/check/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:9059850742711593788', 'ent:SoftwareModule:6706536563979604982', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/parser/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:9059850742711593788', 'src:gomod:parser-go', 'module directive', 'module github.com/boru-lang/boru/parser/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:9069937500292646499', 'ent:SoftwareModule:4361728672720029650', 'depends_on', 'entity', 'ent:SoftwareModule:6029919627391929458', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:9069937500292646499', 'src:gomod:cmd-go', 'require block', 'github.com/boru-lang/boru/praxis/sdk/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:9094837459500650416', 'ent:Document:6399157315994008191', 'supports', 'entity', 'ent:Product:9122085017676103232', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:9094837459500650416', 'src:style-guide', 'S1', 'boru fmt does not yet make this rule self-enforcing', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:9137085188223193264', 'ent:Document:6530492092199848435', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:9137085188223193264', 'src:nur-round6-handover', 'title', 'Handover: the NUR rounds, stopped mid round 6', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:9138469699059997665', 'ent:SoftwareModule:4559967244660037230', 'has_attribute', 'literal', NULL, '"github.com/boru-lang/boru/basic/go"', 'String', 'go-module-path', NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:9138469699059997665', 'src:gomod:basic-go', 'module directive', 'module github.com/boru-lang/boru/basic/go', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:914160113035712620', 'ent:Document:344775029881685624', 'part_of', 'entity', 'ent:Document:520435226487613788', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:914160113035712620', 'src:cli-base-layer', 'title', 'boru as a base layer for command-line tools', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:914658451831503592', 'ent:Document:6176355086953937469', 'supports', 'entity', 'ent:Concept:3854395902791518463', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:914658451831503592', 'src:readme', 'Documentation', 'Tutorial | You are new to boru and want to learn it step by step.', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:923972477095540053', 'ent:Document:208373100487963948', 'supports', 'entity', 'ent:SoftwareModule:2013670336276694550', NULL, NULL, NULL, NULL, 0.95, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:923972477095540053', 'src:paren-restep-rule', '1. The rule', 'exactly when it leads **two or more survivors**', 'direct_record', 'kg-ingest');
INSERT INTO assertions VALUES ('ast:965013337224509220', 'ent:SoftwareModule:8275629451197117420', 'depends_on', 'entity', 'ent:SoftwareModule:559301050642427014', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:965013337224509220', 'src:gomod:lang-go', 'require block', 'github.com/boru-lang/boru/check/go v0.0.0', 'rule', 'kg-gomod');
INSERT INTO assertions VALUES ('ast:979158880362491471', 'ent:SoftwareModule:8388100742731023016', 'depends_on', 'entity', 'ent:SoftwareModule:4559967244660037230', NULL, NULL, NULL, NULL, 1.0, 'asserted', NULL, NULL, '2026-08-07T00:00:00Z', NULL);
INSERT INTO assertion_evidence VALUES ('ast:979158880362491471', 'src:gomod:praxis-sqlite-go', 'require block', 'github.com/boru-lang/boru/basic/go v0.0.0', 'rule', 'kg-gomod');
COMMIT;
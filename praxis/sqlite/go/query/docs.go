package query

// docs returns boru:query's one-line export docs, keyed by export name.
func docs() map[string]string {
	return map[string]string{
		"select":    "Seed a query, projecting the named columns (empty = all).",
		"from":      "Set the source: a table named from context, or a table or query value (a query is read whole).",
		"where":     "Attach a WHERE condition clause to filter rows.",
		"order":     "Attach an ORDER BY sort clause.",
		"group":     "Attach GROUP BY grouping keys.",
		"having":    "Filter groups after grouping (HAVING).",
		"limit":     "Cap the result to at most N rows.",
		"offset":    "Skip the leading N rows.",
		"distinct":  "Deduplicate the result rows.",
		"join":      "Join another table into the query.",
		"innerjoin": "Inner-join another table into the query.",
		"leftjoin":  "Left-outer-join another table into the query.",
		"crossjoin": "Cross-join (cartesian product) another table.",
		"on":        "Attach a join predicate to the preceding join.",
		"using":     "Join on a shared column by name.",
		"union":     "Union two queries, dropping duplicates.",
		"unionall":  "Union two queries, keeping duplicates.",
		"intersect": "Intersection of two queries.",
		"except":    "Set difference: the query so far, less the rows of the query given.",
	}
}

// examples returns boru:query's examples, keyed by export name.
//
// Query words COMPOSE: each takes the query built so far and returns
// it, so a query is written as a left-to-right chain. That shape is
// the entire API and no per-word signature shows it, which is why
// every word here carries the same worked chain.
func examples() map[string][]string {
	return map[string][]string{
		"select": {
			`Query.select [name age] Query.from people Query.where [age gt 25]`,
			`  Query.order [age desc] Query.limit 10`,
			`;# select seeds the chain; an empty list [] projects every column.`,
			`;# ` + "`from people`" + ` names its table, resolved from context; ` + "`from (q)`" + ` reads a table or query value.`,
		},
		"from": {
			`Query.select [] Query.from people                ;# every column of the people table`,
			`Query.select [name] Query.from (Query.select [] Query.from people Query.where [age gt 25])   ;# a query, read whole`,
		},
		"where": {
			`Query.select [name] Query.from people Query.where [age gt 25]`,
			`Query.select [name] Query.from people Query.where [age gt (Query.select [[avg age]] Query.from people)]   ;# a parenthesised expression runs`,
			`Query.select [name] Query.from people Query.leftjoin visits Query.on [name eq who] Query.where [place eq none]   ;# none is NULL: IS NULL`,
		},
		"order":    {`Query.select [name] Query.from people Query.order [age desc]`},
		"limit":    {`Query.select [name] Query.from people Query.limit 10`},
		"offset":   {`Query.select [name] Query.from people Query.offset 20 Query.limit 10   ;# page 3`},
		"distinct": {`Query.select [city] Query.from people Query.distinct`},
		"group": {
			`Query.select [city] Query.from people Query.group [city] Query.having [cnt gt 1]`,
			`;# having filters GROUPS, where filters rows — they are not interchangeable.`,
		},
		"having":    {`Query.select [city] Query.from people Query.group [city] Query.having [cnt gt 1]`},
		"join":      {`Query.select [name] Query.from people Query.join visits Query.on [name eq who]`},
		"innerjoin": {`Query.select [name] Query.from people Query.innerjoin visits Query.using [name]`},
		"leftjoin":  {`Query.select [name] Query.from people Query.leftjoin visits Query.using [name]`},
		"crossjoin": {`Query.select [name] Query.from people Query.crossjoin visits`},
		"on":        {`Query.select [name] Query.from people Query.join visits Query.on [name eq who]`},
		"using":     {`Query.select [name] Query.from people Query.join visits Query.using [name]`},
		"union":     {`Query.union (Query.select [name] Query.from a) (Query.select [name] Query.from b)`},
		"unionall":  {`Query.unionall (Query.select [name] Query.from a) (Query.select [name] Query.from b)   ;# keeps duplicates`},
		"intersect": {`Query.intersect (Query.select [name] Query.from a) (Query.select [name] Query.from b)`},
		"except": {
			`Query.select [name] Query.from a Query.except (Query.select [name] Query.from b)   ;# a's names that b lacks`,
			`Query.except (Query.select [name] Query.from b) (Query.select [name] Query.from a)   ;# the same: the query written first is taken away`,
		},
	}
}

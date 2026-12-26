# go-lucene

[![Go Reference](https://pkg.go.dev/badge/github.com/grindlemire/go-lucene.svg)](https://pkg.go.dev/github.com/grindlemire/go-lucene)

Parse [Lucene](https://lucene.apache.org/core/9_4_2/queryparser/org/apache/lucene/queryparser/classic/package-summary.html#package.description) queries and turn them into SQL. No dependencies. PostgreSQL, SQLite, MySQL, and MariaDB work out of the box, and you can plug in your own dialect for anything else.

```go
query := `name:"John Doe" AND age:[25 TO 35]`
sql, params, err := lucene.ToParameterizedPostgres(query)
// sql:    (("name" = $1) AND ("age" >= $2 AND "age" <= $3))
// params: ["John Doe", 25, 35]
```

## Contents

- [Install](#install)
- [Usage](#usage)
- [Operator reference](#operator-reference)
- [Null handling](#null-handling)
- [JSON fields](#json-fields)
- [Case-insensitive fields](#case-insensitive-fields)
- [SQLite](#sqlite)
- [MySQL](#mysql)
- [Custom drivers](#custom-drivers)

## Install

```bash
go get github.com/grindlemire/go-lucene
```

## Usage

### Parameterized queries (recommended)

Use the parameterized form for anything that touches user input. It returns a SQL string with placeholders and a separate slice of values that your driver will bind safely.

```go
sql, params, err := lucene.ToParameterizedPostgres(`color:red AND type:"gala"`)
// sql:    ("color" = $1) AND ("type" = $2)
// params: ["red", "gala"]

rows, err := db.Query(sql, params...)
```

SQLite has an equivalent that uses `?` placeholders:

```go
sql, params, err := lucene.ToParameterizedSQLite(`color:red AND type:"gala"`)
// sql:    ("color" = ?) AND ("type" = ?)
// params: ["red", "gala"]
```

MySQL also uses `?` placeholders and backtick-quoted identifiers:

```go
sql, params, err := lucene.ToParameterizedMySQL(`color:red AND type:"gala"`)
// sql:    (`color` = ?) AND (`type` = ?)
// params: ["red", "gala"]
```

A number with more digits than a float64 holds, like `9223372036854775808` or `0.1000000000000000055511151231257827`, goes into the SQL instead of being bound. A float64 would round it, a string would compare as text against a JSON value in MySQL and SQLite, and Postgres rejects a string past the range of a `bigint` column, so the database reads it from the SQL as written: `id:9223372036854775808` gives `"id" = 9223372036854775808` and no parameter. It is always a plain decimal number, so it can't change the query. SQLite reads an integer past int64 as a REAL, so there it still compares as the nearest double.

### Inline values

If you don't need parameter binding (for example, when generating SQL for inspection), `ToPostgres`, `ToSQLite`, and `ToMySQL` embed values directly into the string:

```go
sql, err := lucene.ToPostgres(`name:"John Doe" AND age:[25 TO 35]`)
// (("name" = 'John Doe') AND ("age" >= 25 AND "age" <= 35))
```

### Default field

When a term has no field prefix, the parser can fall back to one you supply:

```go
sql, err := lucene.ToPostgres(`red OR green`, lucene.WithDefaultField("color"))
// ("color" = 'red') OR ("color" = 'green')
```

It applies to every term with no field, including wildcards, regexes, `null` and ranges: `red OR gr*` renders `("color" = 'red') OR ("color" SIMILAR TO 'gr%')`. Terms inside a field group like `size:(s OR m)` take the group's field instead.

## Operator reference

Output below is Postgres. See [SQLite](#sqlite) and [MySQL](#mysql) for where those drivers differ.

| Lucene | SQL | Notes |
|---|---|---|
| `field:value` | `"field" = 'value'` | Exact match |
| `field:"phrase with spaces"` | `"field" = 'phrase with spaces'` | Quoted phrase |
| `field:1.5` | `"field" = 1.5` | A plain decimal number like `5`, `-1.5` or `1e3` is a number. Anything else, like `0x1p3`, `1_000` or `inf`, is a string, and so is a number too big or too small for a float64, like `1e400` or `1e-400`. Quote it (`"007"`) to keep a number's text. A number that a float64 rounds, like `9223372036854775808`, is written into the SQL as written in both forms (see [Parameterized queries](#parameterized-queries-recommended)) |
| `a:1 AND b:2` | `("a" = 1) AND ("b" = 2)` | Boolean AND |
| `a:1 OR b:2` | `("a" = 1) OR ("b" = 2)` | Boolean OR |
| `NOT field:value` | `NOT("field" = 'value')` | Negation |
| `+field:value` | `"field" = 'value'` | Required term (same as no prefix) |
| `field:c++` | `"field" = 'c++'` | A `+` or `-` after the first character of a term is part of the term, as in Lucene, so `a+b` and `1+2` are single terms. Only a `+` or `-` at the start of a term is an operator. In a wildcard such as `c++*` the `+` matches a literal `+` |
| `-field:value` | `NOT("field" = 'value')` | Prohibited term |
| `field:[min TO max]` | `"field" >= min AND "field" <= max` | Inclusive range |
| `field:{min TO max}` | `"field" > min AND "field" < max` | Exclusive range |
| `field:[min TO max}` | `"field" >= min AND "field" < max` | Each bracket sets its own end, so `{min TO max]` is `> min AND <= max` |
| `field:[min TO *]` | `"field" >= min` | Open upper bound |
| `field:[* TO max]` | `"field" <= max` | Open lower bound |
| `field:*` | `"field" SIMILAR TO '%'` | Match anything non-null |
| `field:pat*` | `"field" SIMILAR TO 'pat%'` | Wildcard suffix |
| `field:pat?` | `"field" SIMILAR TO 'pat_'` | Single-character wildcard |
| `field:pat\*` | `"field" = 'pat*'` | An escaped `*` or `?` is a literal character, so a term with no other wildcard is an exact match |
| `field:pat\**` | `"field" SIMILAR TO 'pat\*%'` | In a wildcard, an escaped character matches only itself |
| `field:null` | `"field" IS NULL` | Null check (case-insensitive) |
| `NOT field:null` | `"field" IS NOT NULL` | Negated null check |
| `-field:null` | `"field" IS NOT NULL` | Same as `NOT field:null` |
| `field:(a OR null)` | `("field" = 'a' OR "field" IS NULL)` | OR-chain partitions on null |
| `field:(a OR b OR null)` | `("field" IN ('a', 'b') OR "field" IS NULL)` | Multi-value with null |
| `field:/regex/` | `"field" ~ 'regex'` | Regular expression |
| `(a:1 OR b:2) AND c:3` | `(("a" = 1) OR ("b" = 2)) AND ("c" = 3)` | Grouping |
| `field:(a AND -b)` | `("field" = 'a') AND (NOT("field" = 'b'))` | A field group applies its field to every term inside. A term with its own field keeps it |

An expression built in code or read from JSON renders the same way. `expr.Eq("field", expr.AND("a", expr.MUSTNOT(expr.Lit("b"))))` renders as `field:(a AND -b)` does, and `expr.Eq("field", expr.Eq("other", 1))` renders as `field:(other:1)` does, which is `"other" = 1`. The value of a comparison, an `IN` list item, a `LIKE` pattern and the field itself must each be a single term, and anything else is an error, as `field:>(a OR b)` is for the parser. A field operator with no field is an error too.

### Wildcards built in code

`expr.LIKE` and `expr.WILD` take a pattern in Lucene wildcard syntax, as in a query: `*` and `?` are wildcards, and a backslash makes the next character literal. ``expr.LIKE("name", `fo\*bar*`)`` matches text that starts with `fo*bar`, and a literal backslash is written `\\`. The same goes for a pattern read from JSON.

Earlier versions passed a backslash in a pattern built in code to MySQL and SQLite as a literal backslash. Code that puts text such as `C:\Users\` into a pattern now needs to escape it, and `expr.EscapeWildcard` turns any text into a pattern that matches only that text:

```go
// Names that start with the user's text, whatever characters it holds.
e := expr.LIKE("name", expr.EscapeWildcard(userText)+"*")
```

It escapes the backslash, `*` and `?`, and also `|`, `()`, `[]`, `{}` and `+`. In a pattern built in code those keep their SIMILAR TO meaning on Postgres and MySQL (MySQL falls back to `REGEXP` for them), and `[...]` is a character set on SQLite too. Inside a set, an escaped `^`, `-`, `]`, `[` or `\` is a member of the set on Postgres and on MySQL 8.0 and MariaDB 10.5+. MySQL 5.7 and older MariaDB also add the backslash to the set, and GLOB has no way to escape `^`, `-` or `]` inside one.

`String()` prints the pattern as a query term, with a backslash before each character the parser would split the term on or read differently. `expr.LIKE("name", "foo bar*").String()` is `name:foo\ bar*`. Lucene has no syntax for the SIMILAR TO operators, so `String()` escapes them too, and the printed query matches them as literal characters.

## Null handling

`field:null` renders as `IS NULL` across every dialect. The keyword is case-insensitive, and the renderer also covers the cases where null appears inside a grouped expression, behind a `NOT`, or alongside other values in an OR-chain.

```
field:null            ->  "field" IS NULL
field:NULL            ->  "field" IS NULL
NOT field:null        ->  "field" IS NOT NULL
-field:null           ->  "field" IS NOT NULL
field:(a OR null)     ->  ("field" = 'a' OR "field" IS NULL)
field:(a OR b OR null)  ->  ("field" IN ('a', 'b') OR "field" IS NULL)
```

A quoted `"null"` stays a string literal:

```
field:"null"          ->  "field" = 'null'
```

Comparison operators against null and range bounds containing null both error rather than produce incorrect SQL:

```
field:>null         ->  error: comparison operator GREATER cannot be used with null
field:[null TO 5]   ->  error: null is not allowed as a range bound
```

## JSON fields

Register the columns that hold JSON with `WithJSONFields`. A dotted field on one of them reads a key inside the JSON value:

```go
sql, err := lucene.ToPostgres(`metadata.address.city:Boston AND labels.category:fruit`,
    lucene.WithJSONFields("labels", "metadata"))
// ("metadata"->'address'->>'city' = 'Boston') AND ("labels"->>'category' = 'fruit')
```

| Lucene | Postgres | MySQL / MariaDB | SQLite |
|---|---|---|---|
| `labels.category:fruit` | `"labels"->>'category' = 'fruit'` | `JSON_UNQUOTE(...)` of the value, NULL for a JSON null | `json_extract("labels", '$.category') = 'fruit'` |
| `labels.category:null` | `"labels"->>'category' IS NULL` | same accessor `IS NULL` | same accessor `IS NULL` |
| `labels.count:>5` | the value cast to `numeric` when it is a JSON number | `JSON_EXTRACT(...)` when `JSON_TYPE` is a number | `json_extract(...)` when `json_type` is `integer` or `real` |

Every operator works on a JSON path: comparisons, ranges, IN lists, wildcards, regex and null.

- Without the option, or for a column that is not registered, a dotted field is still one column name: `other.category` renders as `"other.category"`.
- `String()` prints a column whose name has a dot in it as written, so `expr.Eq("labels.category", "x")` prints `labels.category:x`, and parsing that with `labels` registered reads a JSON path. `String()` doesn't know which columns are registered. To address a key in code, build an `expr.JSONPath{Column: "labels", Path: []string{"category"}}`, which prints the same way.
- A registered column without a dot (`labels:x`) is compared as a whole column, as before.
- Register the column name only. A name that is empty or contains a dot (`WithJSONFields("t.labels")`) makes `Parse` return an error, because the first dot of a field always ends the column name.
- Equality and IN with a number match a JSON number by value and any other value by its text: `labels.version:2` matches `2`, `2.0` and `"2"`.
- `>`, `<`, `>=`, `<=` and a numeric range (`labels.count:[1 TO 10]`) match only JSON numbers. Any other value, such as `"abc"`, `"5"` or `true`, does not match, and it does not make the query fail. Negation keeps those values: `-labels.count:>5` matches `"abc"`.
- A range or IN list that mixes numbers and text (`labels.count:[1 TO abc]`, `labels.count:(1 OR abc)`) compares as text, with the numbers written as text.
- A number keeps the text it was written as for a text comparison. `labels.version:1.0` matches the number `1` and the text `"1.0"`, but not the text `"1"`. The same goes for `02134` and `1e3`. The written text survives a round trip through JSON: such a number marshals as `{"number":{"value":1,"text":"1.0"}}`.
- A missing key and a JSON `null` are both `null`: `labels.category:null` matches both.
- Text comparisons read the value as text in every dialect: a JSON number as its digits and a boolean as `true` or `false`. So `labels.count:"5"` matches a stored `5`, and `labels.flag:true` matches a stored `true`. MySQL compares the text case-sensitively. A Go `bool` on a JSON path, as in `expr.Eq(path, true)`, compares as the text `true` or `false` in the same way.
- The text of a number that is not written in its shortest form depends on the database. A stored `1e3` reads as `1e3` on Postgres `json` and MariaDB, `1000` on Postgres `jsonb`, and `1000.0` on MySQL and SQLite. So `labels.count:"1e3"` matches it only on some of them. Compare numbers as numbers (`labels.count:1000`) to match it everywhere.
- A path is checked when the query is parsed. A path with an empty key (`labels..x`, `labels.:x`) or a key that contains `"`, `\` or a control character is an error. Other keys are quoted in the MySQL and SQLite path (`$."a[0]"`). A dot always separates keys, so a key that contains a dot cannot be addressed, and an escaped dot (`labels.a\.b`) is an error.
- A key with a space, colon, quote or bracket is written by quoting the whole field (`"labels.a b":x`) or escaping the character (`labels.a\ b:x`). `String()` prints such a field quoted, so it parses back to the same path.
- On SQLite every value in a registered column must be valid JSON or NULL. One row with invalid JSON, even `''`, makes every JSON-path query on that table fail with `malformed JSON`.
- Equality and IN with plain text, a term that is not a number, `true`, `false` or `null`, compare the plain accessor. An expression index on it applies: `CREATE INDEX ON items ((labels->>'category'))` in Postgres, `CREATE INDEX idx ON items (json_extract(labels, '$.category'))` in SQLite. MySQL compares through a `CASE`, because `JSON_UNQUOTE` alone turns a JSON `null` into the text `'null'`.
- A numeric comparison, and a text comparison with a term such as `"5"` or `true`, cannot use an index, because they read the value through a type check.
- To fold case on a JSON path, list it by its dotted name: `WithCaseInsensitiveFields("labels.category")`. A key with a space or colon is listed the same way, with no quotes or escapes: `WithCaseInsensitiveFields("labels.a b")` matches the field `"labels.a b"`.
- Array containment (`labels.tags:foo` meaning "the array contains foo") is not supported.

## Case-insensitive fields

List the fields that should ignore case with `WithCaseInsensitiveFields`. String equality, phrases, IN lists and wildcards on those fields wrap both sides in `LOWER()` and keep the dialect's usual operator:

```go
sql, err := lucene.ToPostgres(`name:Foo* AND title:"Foo Bar"`,
    lucene.WithCaseInsensitiveFields("name", "title"))
// (LOWER("name") SIMILAR TO LOWER('Foo%')) AND (LOWER("title") = LOWER('Foo Bar'))
```

| Lucene | Postgres | MySQL / MariaDB | SQLite |
|---|---|---|---|
| `name:Foo` | `LOWER("name") = LOWER('Foo')` | ``LOWER(`name`) = LOWER('Foo')`` | `LOWER("name") = LOWER('Foo')` |
| `name:Foo*` | `LOWER("name") SIMILAR TO LOWER('Foo%')` | ``LOWER(`name`) LIKE LOWER('Foo%') ESCAPE '#'`` | `LOWER("name") GLOB LOWER('Foo*')` |
| `name:(Foo OR Bar)` | `LOWER("name") IN (LOWER('Foo'), LOWER('Bar'))` | same with backticks | same as Postgres |
| `name:(Foo OR 5 OR null)` | `(LOWER("name") = LOWER('Foo') OR "name" = 5 OR "name" IS NULL)` | same with backticks | same as Postgres |

- The parameterized form wraps the placeholder (`LOWER($1)`, `LOWER(?)`). The values are passed as written; lowercasing happens in the database.
- Only string values fold. A number (`name:5`) renders as before, because `LOWER()` of a number is an error in Postgres. A quoted number (`name:"5"`) is a string and folds. In an IN list, the strings fold and the numbers are compared as before, joined with `OR`.
- A bare term folds when the default field is listed: `Foo` with `WithDefaultField("name")` renders `LOWER("name") = LOWER('Foo')`.
- Regexes (`name:/Fo+/`) keep their case. There is no case-insensitive regex syntax that works on MySQL 5.7, MariaDB and SQLite alike.
- Ranges, `>`/`<`/`>=`/`<=` comparisons, `name:*` and `name:null` render as before, and so does every field you did not list. Field names match exactly: listing `name` does not fold `Name`.
- On MySQL and MariaDB, a wildcard with `|`, `()`, `[]`, `{}` or `+` goes through `REGEXP` (see [MySQL](#mysql)) and folds the same way: ``LOWER(`name`) REGEXP LOWER('^(...)$')``.
- `Parse` ignores the option. The `ToX` functions read it. If you render a parsed expression with a driver yourself, set `CaseInsensitiveFields` on the driver: `d := driver.NewPostgresDriver(); d.CaseInsensitiveFields = []string{"name"}`.

Things to know about `LOWER()`:

- **SQLite's `lower()` folds ASCII letters only.** `É` and `é` still differ, so `name:éclair` does not match `Éclair`. Load the ICU extension if you need Unicode case folding.
- **MySQL's `LOWER()` does nothing to binary strings.** On a `BINARY`, `VARBINARY` or `BLOB` column the match stays case-sensitive. Convert the column to a character type, or `CONVERT()` it in a view.
- **A plain index on the column is no longer used.** Add an expression index on `lower(col)` to stay indexed: `CREATE INDEX ON items (lower(name))` in Postgres (add `text_pattern_ops` for prefix wildcards), `CREATE INDEX idx ON items ((LOWER(name)))` in MySQL 8.0.13+, `CREATE INDEX idx ON items (lower(name))` in SQLite. SQLite uses it for `=` and `IN`, not for `GLOB`.

## SQLite

SQLite lacks direct equivalents for a few Postgres operators, so the SQLite driver renders them differently:

| Lucene | Postgres | SQLite |
|---|---|---|
| `field:*` | `"field" SIMILAR TO '%'` | `"field" IS NOT NULL` |
| `field:pat*` | `"field" SIMILAR TO 'pat%'` | `"field" GLOB 'pat*'` |
| `field:pat?` | `"field" SIMILAR TO 'pat_'` | `"field" GLOB 'pat?'` |
| `field:pat\**` | `"field" SIMILAR TO 'pat\*%'` | `"field" GLOB 'pat[*]*'` |
| `field:/regex/` | `"field" ~ 'regex'` | `"field" REGEXP 'regex'` |
| parameters | `$1, $2, ...` | `?` |

### Things to watch for

**GLOB is case-sensitive** and uses Unix glob syntax. Lucene's `*` and `?` map cleanly onto GLOB's `*` and `?`. To ignore case on a field, see [Case-insensitive fields](#case-insensitive-fields).

**GLOB has no escape character.** An escaped `\*`, `\?` or `\[` in a wildcard is written as a bracket expression that holds only that character: `[*]`, `[?]` or `[[]`.

**GLOB has no alternation.** A pattern like `field:*(a|b)*` matches the literal characters `(a|b)`, not "a or b". Use `field:/.*(a|b).*/` if you need alternation in SQLite.

**A bare `field:*` becomes `IS NOT NULL`**, matching any row where the field has a value regardless of storage class.

### Registering REGEXP

SQLite ships without a `regexp()` function, so regex queries will error at query time unless you register one on your connection.

With `modernc.org/sqlite`:

```go
import (
    "database/sql/driver"
    "regexp"

    "modernc.org/sqlite"
)

func init() {
    sqlite.MustRegisterDeterministicScalarFunction(
        "regexp",
        2,
        func(ctx *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
            pattern, ok := args[0].(string)
            if !ok {
                return false, nil
            }
            value, ok := args[1].(string)
            if !ok {
                return false, nil
            }
            matched, err := regexp.MatchString(pattern, value)
            if err != nil {
                return false, nil
            }
            return matched, nil
        },
    )
}
```

With `mattn/go-sqlite3`, build with the `sqlite_regex` tag.

## MySQL

MySQL uses backticks for identifiers and doesn't have `SIMILAR TO`, so the MySQL driver routes wildcards through `LIKE ... ESCAPE '#'` and falls back to `REGEXP` when a pattern uses SIMILAR-TO-only constructs (alternation, character classes, grouping):

| Lucene | Postgres | MySQL |
|---|---|---|
| `field:value` | `"field" = 'value'` | `` `field` = 'value' `` |
| `field:*` | `"field" SIMILAR TO '%'` | `` `field` IS NOT NULL `` |
| `field:pat*` | `"field" SIMILAR TO 'pat%'` | `` `field` LIKE 'pat%' ESCAPE '#' `` |
| `field:pat?` | `"field" SIMILAR TO 'pat_'` | `` `field` LIKE 'pat_' ESCAPE '#' `` |
| `field:100%*` (literal `%`) | `"field" SIMILAR TO '100\%%'` | `` `field` LIKE '100#%%' ESCAPE '#' `` |
| `field:pat\**` (literal `*`) | `"field" SIMILAR TO 'pat\*%'` | `` `field` LIKE 'pat*%' ESCAPE '#' `` |
| `field:*(a\|b)*` (passed via `expr.LIKE`, see note) | `"field" SIMILAR TO '%(a\|b)%'` | `` `field` REGEXP '^(.*(a\|b).*)$' `` |
| `field:/regex/` | `"field" ~ 'regex'` | `` `field` REGEXP 'regex' `` |
| bool literal `true` | `true` | `TRUE` |
| parameters | `$1, $2, ...` | `?` |

### Things to watch for

**Identifiers always quote with backticks.** Column names containing a backtick are rejected at render time. The always-quote policy handles MySQL 8.0's expanded reserved-word list (`RANK`, `LEAD`, `WINDOW`, `ROWS`, etc.) automatically.

**`LIKE` vs `REGEXP` is decided by pattern content.** Simple Lucene wildcards (`*`, `?`) stay on the index-friendly `LIKE` path. Patterns containing an unescaped `|`, `()`, `[]`, `{}`, or `+` fall back to `REGEXP` with an anchored `^(...)$` translation so the match semantics line up with Postgres `SIMILAR TO`. A plain capturing group is used rather than `(?:...)` because the non-capturing form is a Perl extension that POSIX ERE (MySQL 5.7 / MariaDB 10.0-10.4) does not guarantee.

**The `ESCAPE '#'` clause is intentional.** Using `#` instead of the default backslash keeps the rendered SQL portable across `sql_mode` settings. Under `NO_BACKSLASH_ESCAPES`, a `\` escape clause would be reinterpreted and break the LIKE pattern.

**Non-parameterized output is best-effort under `NO_BACKSLASH_ESCAPES`.** `ToMySQL` doubles backslashes in string literals (correct under the default `sql_mode`, portable under `NO_BACKSLASH_ESCAPES` in a harmless-but-literal way). If your server runs with `NO_BACKSLASH_ESCAPES`, use `ToParameterizedMySQL` instead: parameters travel over the wire protocol and bypass string-literal parsing entirely. Non-parameterized `ToMySQL`/`ToMariaDB` also assume a `utf8mb4` connection charset; with a multibyte charset like GBK, Big5 or SJIS, use the parameterized API.

**Case sensitivity follows the column collation.** `LIKE` and `REGEXP` honor the operand collation: a `_ci` collation matches case-insensitively, `_bin` matches case-sensitively. The driver can't fix this without parsing column metadata; if you need explicit casing, attach `BINARY` or `COLLATE` in your query, or list the field in [`WithCaseInsensitiveFields`](#case-insensitive-fields).

**Regex engine varies by database and version.** MySQL 5.7 and MariaDB 10.0-10.4 use Henry Spencer POSIX regex. MySQL 8.0+ uses ICU. MariaDB 10.5+ uses PCRE2. Perl-style escapes (`\d`, `\w`, `\s`) work on ICU and PCRE2 but not on Henry Spencer. For portability across all four, use POSIX bracket classes (`[[:digit:]]`, `[[:space:]]`, `[[:alnum:]_]`).

**Booleans render as `TRUE`/`FALSE` in SQL and pass through as Go `bool` as a parameter.** Both forms evaluate to `1`/`0` in MySQL. Against a `TINYINT(1)` column storing values other than 0 or 1, `col = TRUE` won't match those rows because `TRUE` is exactly `1`. That's a MySQL data-modeling quirk, not a driver bug.

### MariaDB

MariaDB uses the same driver. `lucene.ToMariaDB` and `lucene.ToParameterizedMariaDB` are aliases over the MySQL renderers.

```go
sql, params, err := lucene.ToParameterizedMariaDB(`color:red AND type:"gala"`)
// sql:    (`color` = ?) AND (`type` = ?)
// params: ["red", "gala"]
```

Every construct the driver emits (backtick quoting, `LIKE ... ESCAPE`, `REGEXP`, `BETWEEN`, `?` placeholders, bool literals) is identical on both databases, and the regex fallback avoids Perl extensions so it runs on every regex engine either database has shipped. No new dialect is needed; the MySQL test suite covers MariaDB by swapping `MYSQL_IMAGE=mariadb:10.x`.

## Custom drivers

To target a database other than Postgres, SQLite, or MySQL, embed `driver.Base` and supply a `Dialect` that matches your database's semantics. The dialect covers the operators that actually vary between databases (wildcards, regex, standalone `*`, bool literals, string-literal escaping, identifier quoting); the simple operators (`AND`, `OR`, `=`, comparisons, `IN`, `NOT`) are handled by `driver.Base` through the shared `RenderFNs` map.

The `Dialect` interface has seven methods:

```go
type Dialect interface {
    RenderLike(left, right string, isRegex bool) (string, error)
    RenderStandaloneWild(left string) (string, error)
    PrepareLikePattern(pattern string) (transformed string, useRegex bool)
    EscapeStringLiteral(s string) string
    SerializeBool(b bool) string
    BoolParam(b bool) any
    QuoteColumn(name string) (string, error)
}
```

Here's a sketch of a SQL Server dialect. SQL Server uses `[...]` for identifiers, `LIKE` with `%`/`_` for wildcards, no built-in regex:

```go
import (
    "fmt"
    "strings"

    "github.com/grindlemire/go-lucene/pkg/driver"
    "github.com/grindlemire/go-lucene/pkg/lucene/expr"
)

type SQLServerDriver struct {
    driver.Base
}

func NewSQLServerDriver() SQLServerDriver {
    fns := map[expr.Operator]driver.RenderFN{}
    for op, sharedFN := range driver.Shared {
        fns[op] = sharedFN
    }
    return SQLServerDriver{
        Base: driver.Base{RenderFNs: fns, Dialect: sqlServerDialect{}},
    }
}

type sqlServerDialect struct{}

func (sqlServerDialect) RenderLike(left, right string, isRegex bool) (string, error) {
    if isRegex {
        return "", fmt.Errorf("SQL Server has no built-in regex operator")
    }
    return fmt.Sprintf("%s LIKE %s", left, right), nil
}

func (sqlServerDialect) RenderStandaloneWild(left string) (string, error) {
    return fmt.Sprintf("%s IS NOT NULL", left), nil
}

func (sqlServerDialect) PrepareLikePattern(pattern string) (string, bool) {
    // In the pattern, * and ? are wildcards and a backslash makes the next
    // character literal. SQL Server LIKE uses % and _ for wildcards and []
    // for character sets, so a literal %, _ or [ goes inside brackets.
    var b strings.Builder
    escaped := false
    for _, r := range pattern {
        switch {
        case r == '\\' && !escaped:
            escaped = true
            continue
        case r == '*' && !escaped:
            b.WriteString("%")
        case r == '?' && !escaped:
            b.WriteString("_")
        case r == '%' || r == '_' || r == '[':
            b.WriteString("[" + string(r) + "]")
        default:
            b.WriteRune(r)
        }
        escaped = false
    }
    if escaped {
        b.WriteString(`\`) // a backslash at the end is a literal backslash
    }
    return b.String(), false
}

func (sqlServerDialect) EscapeStringLiteral(s string) string {
    return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func (sqlServerDialect) SerializeBool(b bool) string {
    if b {
        return "1"
    }
    return "0"
}

func (sqlServerDialect) BoolParam(b bool) any {
    if b {
        return 1
    }
    return 0
}

func (sqlServerDialect) QuoteColumn(name string) (string, error) {
    if strings.ContainsRune(name, ']') {
        return "", fmt.Errorf("column name contains a right bracket: %q", name)
    }
    return "[" + name + "]", nil
}
```

The three built-in drivers are the best reference implementations: [`pkg/driver/postgresql.go`](pkg/driver/postgresql.go), [`pkg/driver/sqlite.go`](pkg/driver/sqlite.go), and [`pkg/driver/mysql.go`](pkg/driver/mysql.go).

### Dialect defaults

A driver that leaves `driver.Base.Dialect` unset inherits Postgres-flavored rendering: `SIMILAR TO` for wildcards, `~` for regex, and `true`/`false` for bool literals. Set a `Dialect` on the embedded `Base` whenever your target database diverges from that.

To render [JSON fields](#json-fields), a dialect also implements `driver.JSONPathDialect`. A dialect without it returns an error for a JSON path and renders everything else as before. `RenderJSONPath` must return all four SQL fragments (`Text`, `Value`, `IsNumber` and `Number`); an empty one is an error.

A driver that renders ranges itself should ask the `*expr.RangeBoundary` for each end with `MinInclusive()` and `MaxInclusive()`. The `Inclusive` field is true only when both ends are inclusive, so on its own it reads `[1 TO 5}` as exclusive at both ends. `expr.RangBounds("field", 1, 5, true, false)` builds `field:[1 TO 5}` in code.

### Migrating from pre-Dialect drivers

`expr.Like`, `expr.Range`, and `expr.Regexp` are no longer dispatched through `RenderFNs`. If a custom driver used to override any of those three through the map, move the logic into a `driver.Dialect` implementation (`RenderLike`, `RenderStandaloneWild`, `PrepareLikePattern`) and set it on `Base.Dialect`. Map entries for those operators are silently ignored.

The `Dialect` interface evolved across releases: `EscapeLikePattern` was replaced by `PrepareLikePattern` (which additionally returns a `useRegex` flag so dialects can route alternation/grouping patterns to a regex path), and `EscapeStringLiteral` was added so dialects can control string-literal quoting (MySQL needs this to double backslashes under default `sql_mode`).

`PrepareLikePattern` now receives the raw, unescaped pattern, and in the non-parameterized path its result is escaped with `EscapeStringLiteral` afterwards. A dialect that escaped its own output for SQL string literals should stop, or the escaping is applied twice.

The pattern is in Lucene wildcard syntax: an unescaped `*` or `?` is a wildcard, and a backslash makes the next character literal. A query such as `name:fo\*bar*` reaches `PrepareLikePattern` as `fo\*bar*`, where only the last `*` is a wildcard. A dialect that turned every `*` into its own wildcard should skip the escaped ones and drop the backslash.

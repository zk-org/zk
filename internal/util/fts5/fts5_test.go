package fts5

import (
	"testing"

	"github.com/zk-org/zk/internal/util/test/assert"
)

func TestConvertQuery(t *testing.T) {
	test := func(query, expected string) {
		assert.Equal(t, ConvertQuery(query), expected)
	}

	// Quotes
	test(`foo`, `"foo"`)
	test(`foo bar`, `"foo" "bar"`)
	test(`foo   bar`, `"foo"   "bar"`)
	test(`"foo"`, `"foo"`)
	test(`"foo bar"`, `"foo bar"`)
	test(`"foo bar" qux`, `"foo bar" "qux"`)
	test(`foo "bar qux`, `"foo" "bar qux"`)

	// Conjunction
	test(`foo AND bar`, `"foo" AND "bar"`)
	test(`foo AN bar`, `"foo" "AN" "bar"`)
	test(`foo ANT bar`, `"foo" "ANT" "bar"`)
	test(`foo "AND" bar`, `"foo" "AND" "bar"`)
	test(`"foo AND bar"`, `"foo AND bar"`)

	// Disjunction
	test(`foo OR bar`, `"foo" OR "bar"`)
	test(`foo | bar`, `"foo"  OR  "bar"`)
	test(`foo|bar`, `"foo" OR "bar"`)
	test(`"foo | bar"`, `"foo | bar"`)

	// Negation
	test(`foo NOT bar`, `"foo" NOT "bar"`)
	test(`foo -bar`, `"foo"  NOT "bar"`)
	test(`"foo -bar"`, `"foo -bar"`)
	test(`foo-bar`, `"foo-bar"`)

	// Grouping
	test(`(foo AND bar) OR qux`, `("foo" AND "bar") OR "qux"`)

	// Special characters
	test(`foo/bar`, `"foo/bar"`)
	test(`foo;bar`, `"foo;bar"`)
	test(`foo,bar`, `"foo,bar"`)
	test(`foo&bar`, `"foo&bar"`)
	test(`foo's bar`, `"foo's" "bar"`)

	// Prefix queries
	test(`foo ba*`, `"foo" "ba"*`)
	test(`foo ba* qux`, `"foo" "ba"* "qux"`)
	test(`"foo ba"*`, `"foo ba"*`)
	test(`"foo ba*"`, `"foo ba*"`)
	test(`(foo ba*)`, `("foo" "ba"*)`)
	test(`foo*bar`, `"foo*bar"`)
	test(`"foo*bar"`, `"foo*bar"`)

	// Column filters
	test(`title:foo bar`, `title:"foo" "bar"`)
	test(`foo body:bar`, `"foo" body:"bar"`)
	test(`foo "col:bar"`, `"foo" "col:bar"`)
	test(`":foo"`, `":foo"`)
	test(`-title:foo bar`, ` NOT title:"foo" "bar"`)
	test(`body:(foo bar)`, `body:("foo" "bar")`)

	// A colon only starts a column filter for the indexed fields.
	// Other colons are part of the term, e.g. times and URLs, instead of
	// producing a filter on a column that does not exist.
	test(`12:30`, `"12:30"`)
	test(`http://example.com`, `"http://example.com"`)
	test(`title:12:30`, `title:"12:30"`)

	// First token
	test(`^foo`, `^"foo"`)
	test(`^foo bar`, `^"foo" "bar"`)
	test(`foo ^bar`, `"foo" ^"bar"`)
	test(`^"foo bar"`, `^"foo bar"`)
	test(`"foo ^bar"`, `"foo ^bar"`)
	test(`title:^foo`, `title:^"foo"`)

	// FTS5's + is ignored
	test(`foo + bar`, `"foo"  "bar"`)
	test(`"foo + bar"`, `"foo + bar"`)
	test(`"+foo"`, `"+foo"`)

	// NEAR is not supported
	test(`NEAR(foo, bar, 4)`, `"NEAR"("foo," "bar," "4")`)
}

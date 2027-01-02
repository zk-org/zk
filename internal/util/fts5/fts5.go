package fts5

import "strings"

// ConvertQuery transforms a Google-like query into a SQLite FTS5 one.
func ConvertQuery(query string) string {
	var out strings.Builder

	// List of tokens which won't be automatically quoted in the output query.
	passthroughTokens := map[string]bool{
		"AND": true,
		"OR":  true,
		"NOT": true,
	}

	// Whitespaces and parentheses are term separators outside explicit quotes.
	termSeparators := map[rune]bool{
		' ':  true,
		'\t': true,
		'\n': true,
		'(':  true,
		')':  true,
	}

	// Indicates whether the current term was explicitly quoted in the query.
	inQuote := false
	// Current term being read.
	term := ""

	// Finishes the current term and write it to the output after quoting it.
	closeTerm := func() {
		if term == "" {
			return
		}

		if !inQuote && passthroughTokens[term] {
			out.WriteString(term)
		} else {
			// If the term has a wildcard suffix, it is a prefix token. We make
			// sure that the * is not quoted or it will be ignored by the FTS5
			// tokenizer.
			isPrefixToken := !inQuote && strings.HasSuffix(term, "*")
			if isPrefixToken {
				term = strings.TrimSuffix(term, "*")
			}
			out.WriteString(`"` + term + `"`)
			if isPrefixToken {
				out.WriteString("*")
			}
		}

		term = ""
	}

	for _, c := range query {
		switch {
		// Explicit quotes.
		case c == '"':
			if inQuote { // We are already in a quoted term? Then it's a closing quote.
				closeTerm()
			}
			inQuote = !inQuote

		// Passthrough for ^ and * when they are at the start of a term, to allow:
		//   ^foo -> ^"foo"
		//   "foo"* -> "foo"*
		case term == "" && (c == '^' || c == '*'):
			out.WriteString(string(c))

		// Passthrough for FTS5's column filters on the indexed fields, e.g.
		//   title:foo -> title:"foo"
		// A colon after anything else is part of the term, so that queries
		// such as "12:30" or a URL do not become a filter on a column
		// which does not exist.
		case !inQuote && c == ':' && isColumnFilter(term):
			out.WriteString(term + string(c))
			term = ""

		// - is an alias to NOT, but only at the start of a term, to allow
		// compound words such as "well-known"
		case c == '-' && term == "":
			out.WriteString(" NOT ")

		// | is an alias to OR.
		case !inQuote && c == '|':
			closeTerm()
			out.WriteString(" OR ")

		// FTS5's + is ignored because it doesn't bring much to the syntax,
		// compared to explicit quotes.
		case !inQuote && c == '+' && term == "":
			// FIXME: ineffective break?
			break

		// Term separators outside explicit quotes terminates the current term.
		case !inQuote && termSeparators[c]:
			closeTerm()
			out.WriteString(string(c))

		default:
			term += string(c)
		}
	}

	closeTerm()
	return out.String()
}

// isColumnFilter returns whether the term names one of the columns of the
// notes_fts table, and can therefore be used as an FTS5 column filter.
func isColumnFilter(term string) bool {
	switch strings.ToLower(term) {
	case "path", "title", "body":
		return true
	default:
		return false
	}
}

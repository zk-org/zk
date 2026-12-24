package markdown

import (
	"testing"

	"github.com/zk-org/zk/internal/core"
	"github.com/zk-org/zk/internal/util"
	"github.com/zk-org/zk/internal/util/ptr"
	"github.com/zk-org/zk/internal/util/test/assert"
)

func TestParseTitle(t *testing.T) {
	test := func(source string, expectedTitle string) {
		content := parse(t, source)
		assert.Equal(t, content.Title, ptr.NotEmptyString(expectedTitle))
	}

	test("", "")
	test("#  ", "")
	test("#A title", "")
	test("   # A title", "A title")
	test("# A title", "A title")
	test("#   A  title   ", "A  title")
	test("## A title", "A title")
	test("Paragraph \n\n## A title\nBody", "A title")
	test("# Heading 1\n## Heading 1.a\n# Heading 2", "Heading 1")
	test("## Small Heading\n# Bigger Heading", "Bigger Heading")
	test("# A **title** with [formatting](http://stripped)", "A title with formatting")
	test("# [[ffmpeg]]", "ffmpeg")
	test("# Serializable [[Exceptions]]", "Serializable Exceptions")
	test("# [[href|label]]", "label")
	test("# [[Exceptions]] are serializable", "Exceptions are serializable")
	test("# [[a]] and [[b]]", "a and b")
	test("# [[[folgezettel]]]", "folgezettel")
	test("# [[a]]]", "a]")
	test("# A title]", "A title]")

	// From a YAML frontmatter
	test(`---
Title:     A title
Tags:
    - tag1
    - tag2
---

# Heading
`, "A title")
	test(`---
title: lowercase key
---
Paragraph
`, "lowercase key")
}

func TestParseBody(t *testing.T) {
	test := func(source string, expectedBody string) {
		content := parse(t, source)
		assert.Equal(t, content.Body, ptr.NotEmptyString(expectedBody))
	}

	test("", "")
	test("# A title\n    \n", "")
	test("Paragraph \n\n# A title", "")
	test("Paragraph \n\n# A title\nBody", "Body")

	test(
		`## Small Heading
# Bigger Heading
     
## Smaller Heading
Body
several lines
# Body heading

Paragraph:

* item1
* item2
    
`,
		`## Smaller Heading
Body
several lines
# Body heading

Paragraph:

* item1
* item2`,
	)
	test(`---
title: A title
---

Paragraph
`, "Paragraph")
}

func TestParseLead(t *testing.T) {
	test := func(source string, expectedLead string) {
		content := parse(t, source)
		assert.Equal(t, content.Lead, ptr.NotEmptyString(expectedLead))
	}

	test("", "")
	test("# A title\n    \n", "")

	test(
		`Paragraph
# A title`,
		"",
	)

	test(
		`Paragraph 
# A title
Lead`,
		"Lead",
	)

	test(
		`# A title
Lead
multiline

other`,
		"Lead\nmultiline",
	)

	test(
		`# A title

Lead
multiline

## Heading`,
		"Lead\nmultiline",
	)

	test(
		`# A title

## Heading
Lead
multiline

other`,
		`## Heading
Lead
multiline`,
	)

	test(
		`# A title

* item1
* item2

Paragraph`,
		`* item1
* item2`,
	)
}

func TestParseHashtags(t *testing.T) {
	test := func(source string, tags []string) {
		content := parseWithOptions(t, source, ParserOpts{
			HashtagEnabled:      true,
			MultiWordTagEnabled: false,
		})
		assert.Equal(t, content.Tags, tags)
	}

	test("", []string{})
	test("#", []string{})
	test("##", []string{})
	test("# No tags around here", []string{})
	test("#single-hashtag", []string{"single-hashtag"})
	test("a #tag in the middle", []string{"tag"})
	test("#multiple #hashtags", []string{"multiple", "hashtags"})
	test("#multiple#hashtags", []string{})
	// Unicode hashtags
	test("#libellé-français, #日本語ハッシュタグ", []string{"libellé-français", "日本語ハッシュタグ"})
	// Combining marks are part of the tag
	test("#বাংলা #हिन्दी #தமிழ் #cafe\u0301", []string{"বাংলা", "हिन्दी", "தமிழ்", "cafe\u0301"})
	test("नमस्ते#invalid", []string{})
	// Joiners are kept inside a tag only
	test("#می\u200cشود #র\u200d্যাব #tag\u200c #\u200d", []string{"می\u200cشود", "র\u200d্যাব", "tag"})
	test("a\u200c#tag", []string{"tag"})
	// Emojis with a variation selector or a keycap are not part of the tag
	test("⚠️#warning 1️⃣#one #️⃣", []string{"warning", "one"})
	// Punctuation breaking tags
	test(
		"#a #b, #c; #d. #e! #f? #g* #h\", #i(, #j), #k[, #l], #m{, #n}",
		[]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n"},
	)
	// Authorized special characters
	test("#a/@'~-_$%&+=: end", []string{"a/@'~-_$%&+=:"})
	// Escape punctuation and space
	test(`#an\ \\espaced\ tag\!`, []string{`an \espaced tag!`})
	// Hashtags containing only numbers and dots are invalid
	test("#123, #1.2.3", []string{})
	// Must not be preceded by a hash or any other valid hashtag character
	test("##invalid also#invalid", []string{})
	// Bear's multi multi-word tags are disabled
	test("#multi word# end", []string{"multi"})

	// Single character
	// See https://github.com/zk-org/zk/issues/118
	test("#a", []string{"a"})
}

func TestParseWordtags(t *testing.T) {
	test := func(source string, tags []string) {
		content := parseWithOptions(t, source, ParserOpts{
			HashtagEnabled:      true,
			MultiWordTagEnabled: true,
		})
		assert.Equal(t, content.Tags, tags)
	}

	test("", []string{})
	test("#", []string{})
	test("##", []string{})
	test("# No tags around here", []string{})
	test("#single-hashtag", []string{"single-hashtag"})
	test("a #tag in the middle", []string{"tag"})
	test("#multiple #hashtags", []string{"multiple", "hashtags"})
	test("#multiple#hashtags", []string{"multiple"})
	// Unicode hashtags
	test("#libellé-français, #日本語ハッシュタグ", []string{"libellé-français", "日本語ハッシュタグ"})
	// Punctuation breaking tags
	test(
		"#a #b, #c; #d. #e! #f? #g* #h\", #i(, #j), #k[, #l], #m{, #n}",
		[]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n"},
	)
	// Authorized special characters
	test("#a/@'~-_$%&+=: end", []string{"a/@'~-_$%&+=:"})
	// Escape punctuation and space
	test(`#an\ \\espaced\ tag\!`, []string{`an \espaced tag!`})
	// Leading and trailing spaces are trimmed
	test(`#\ \	tag\	\   end`, []string{`tag`})
	// Hashtags containing only numbers and dots are invalid
	test("#123, #1.2.3", []string{})
	// Must not be preceded by a hash or any other valid hashtag character
	test("##invalid also#invalid", []string{})
	// Bear's multi multi-word tags
	test("#multi word#", []string{"multi word"})
	test("#surrounded# end", []string{"surrounded"})
	test("#multi word#end", []string{"multi word"})
	test("#multi word #other", []string{"multi", "other"})
	test("#multi word# #other", []string{"multi word", "other"})
	test("#multi word##other", []string{"multi word"})
	test("a #multi word# in the middle", []string{"multi word"})
	test("a #multi word#, and a #tag", []string{"multi word", "tag"})
	test("#multi, word#", []string{"multi"})
}

func TestParseColontags(t *testing.T) {
	test := func(source string, tags []string) {
		content := parseWithOptions(t, source, ParserOpts{
			ColontagEnabled: true,
		})
		assert.Equal(t, content.Tags, tags)
	}

	test("", []string{})
	test(":", []string{})
	test("::", []string{})
	test("not:valid:", []string{})
	test(":no tags:", []string{})
	test(": no-tags:", []string{})
	test(":no-tags :", []string{})
	test(":single-colontag:", []string{"single-colontag"})
	test("a :tag: in the middle", []string{"tag"})
	test(":multiple:colontags:", []string{"multiple", "colontags"})
	test(":multiple::colontags:", []string{"multiple"})
	test(":multiple: :colontags:", []string{"multiple", "colontags"})
	test(":multiple:,:colontags:", []string{"multiple", "colontags"})
	test(":more:than:two:colontags:", []string{"more", "than", "two", "colontags"})
	test(":multiple :colontags", []string{})
	test(":multiple :colontags:", []string{"colontags"})
	// Unicode colontags
	test(":libellé-français:日本語ハッシュタグ:", []string{"libellé-français", "日本語ハッシュタグ"})
	test(":বাংলা:हिन्दी:", []string{"বাংলা", "हिन्दी"})
	test(":می\u200cشود:tag\u200c:", []string{"می\u200cشود", "tag"})
	// Punctuation is not allowed
	test(":a : :b,: :c;: :d.: :e!: :f?: :g*: :h\": :i(: :j): :k[: :l]: :m{: :n}:", []string{})
	// Authorized special characters
	test(":#a/@'~-_$%&+=: end", []string{"#a/@'~-_$%&+="})
	// Escape punctuation and space
	test(`:an\ \\espaced\ tag\!:`, []string{`an \espaced tag!`})
	// Leading and trailing spaces are trimmed
	test(`:\ \	tag\	\ :`, []string{`tag`})
	// A colontag containing only numbers is valid
	test(":123:1.2.3:", []string{"123"})
	// Must not be preceded by a : or any other valid colontag character
	test("::invalid also:invalid:", []string{})
}

func TestParseMixedTags(t *testing.T) {
	test := func(source string, tags []string) {
		content := parseWithOptions(t, source, ParserOpts{
			HashtagEnabled:      true,
			MultiWordTagEnabled: true,
			ColontagEnabled:     true,
		})
		assert.Equal(t, content.Tags, tags)
	}

	test(":colontag: #tag #word tag#", []string{"colontag", "tag", "word tag"})
	test(":#colontag: #:tag: #:word:tag:#", []string{"#colontag", ":tag:", ":word:tag:"})
}

func TestParseTagsFromFrontmatter(t *testing.T) {
	test := func(source string, tags []string) {
		content := parse(t, source)
		assert.Equal(t, content.Tags, tags)
	}

	test(`---
Tags:
    - "#tag1"
    - tag 2
---

Body
`, []string{"tag1", "tag 2"})

	test(`---
Keywords: [keyword1, "#keyword 2"]
---

Body
`, []string{"keyword1", "keyword 2"})

	test(`---
tags: [tag1, "   tag 2  "]
keywords:
    - keyword1  
    - keyword 2
---

Body
`, []string{"tag1", "tag 2", "keyword1", "keyword 2"})

	// When a string, parse space-separated tags.
	test(`---
Tags: "tag1   #tag-2"
Keywords: kw1 kw2 kw3
---

Body
`, []string{"tag1", "tag-2", "kw1", "kw2", "kw3"})
}

func TestParseTagsIgnoresDuplicates(t *testing.T) {
	test := func(source string, tags []string) {
		content := parse(t, source)
		assert.Equal(t, content.Tags, tags)
	}

	test(`---
Tags: [tag1, "#tag1", tag2]
---

#tag1 #tag2 #tag3 #tag3 :tag2:
`, []string{"tag1", "tag2", "tag3"})
}

func TestParseLinks(t *testing.T) {
	test := func(source string, links []core.Link) {
		content := parse(t, source)
		assert.Equal(t, content.Links, links)
	}

	test("", []core.Link{})
	test("No links around here", []core.Link{})

	test(`
# Heading with a [link](heading)

Paragraph containing [multiple **links**](stripped-formatting), here's one [relative](../other).
A link can have [one relation](one "rel-1") or [several relations](several "rel-1 rel-2").

An https://inline-link.com and http://another-inline-link.com.

A [[Wiki link]] is surrounded by [[2-brackets | two brackets]].

[[lien accentué]]

It can contain [[esca]\]ped \[chara\\cters]].

A [[[Folgezettel link]]] is surrounded by three brackets.

Neuron also supports a [[trailing hash]]# for Folgezettel links.

A #[[leading hash]] is used for #uplinks.

Neuron links with titles: [[trailing|Trailing link]]# #[[leading |  Leading link]]

[External links](http://example.com) are marked [as such](ftp://domain).
`, []core.Link{
		{
			Title:        "link",
			Href:         "heading",
			Type:         core.LinkTypeMarkdown,
			Rels:         []core.LinkRelation{},
			IsExternal:   false,
			Snippet:      "Heading with a [link](heading)",
			SnippetStart: 3,
			SnippetEnd:   33,
		},
		{
			Title:      "multiple links",
			Href:       "stripped-formatting",
			Type:       core.LinkTypeMarkdown,
			Rels:       []core.LinkRelation{},
			IsExternal: false,
			Snippet: `Paragraph containing [multiple **links**](stripped-formatting), here's one [relative](../other).
A link can have [one relation](one "rel-1") or [several relations](several "rel-1 rel-2").`,
			SnippetStart: 35,
			SnippetEnd:   222,
		},
		{
			Title:      "relative",
			Href:       "../other",
			Type:       core.LinkTypeMarkdown,
			Rels:       []core.LinkRelation{},
			IsExternal: false,
			Snippet: `Paragraph containing [multiple **links**](stripped-formatting), here's one [relative](../other).
A link can have [one relation](one "rel-1") or [several relations](several "rel-1 rel-2").`,
			SnippetStart: 35,
			SnippetEnd:   222,
		},
		{
			Title:      "one relation",
			Href:       "one",
			Type:       core.LinkTypeMarkdown,
			Rels:       core.LinkRels("rel-1"),
			IsExternal: false,
			Snippet: `Paragraph containing [multiple **links**](stripped-formatting), here's one [relative](../other).
A link can have [one relation](one "rel-1") or [several relations](several "rel-1 rel-2").`,
			SnippetStart: 35,
			SnippetEnd:   222,
		},
		{
			Title:      "several relations",
			Href:       "several",
			Type:       core.LinkTypeMarkdown,
			Rels:       core.LinkRels("rel-1", "rel-2"),
			IsExternal: false,
			Snippet: `Paragraph containing [multiple **links**](stripped-formatting), here's one [relative](../other).
A link can have [one relation](one "rel-1") or [several relations](several "rel-1 rel-2").`,
			SnippetStart: 35,
			SnippetEnd:   222,
		},
		{
			Title:        "https://inline-link.com",
			Href:         "https://inline-link.com",
			Type:         core.LinkTypeImplicit,
			IsExternal:   true,
			Rels:         []core.LinkRelation{},
			Snippet:      "An https://inline-link.com and http://another-inline-link.com.",
			SnippetStart: 224,
			SnippetEnd:   286,
		},
		{
			Title:        "http://another-inline-link.com",
			Href:         "http://another-inline-link.com",
			Type:         core.LinkTypeImplicit,
			IsExternal:   true,
			Rels:         []core.LinkRelation{},
			Snippet:      "An https://inline-link.com and http://another-inline-link.com.",
			SnippetStart: 224,
			SnippetEnd:   286,
		},
		{
			Title:        "Wiki link",
			Href:         "Wiki link",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         []core.LinkRelation{},
			Snippet:      "A [[Wiki link]] is surrounded by [[2-brackets | two brackets]].",
			SnippetStart: 288,
			SnippetEnd:   351,
		},
		{
			Title:        "two brackets",
			Href:         "2-brackets",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         []core.LinkRelation{},
			Snippet:      "A [[Wiki link]] is surrounded by [[2-brackets | two brackets]].",
			SnippetStart: 288,
			SnippetEnd:   351,
		},
		{
			Title:        "lien accentué",
			Href:         "lien accentué",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         []core.LinkRelation{},
			Snippet:      "[[lien accentué]]",
			SnippetStart: 353,
			SnippetEnd:   371,
		},
		{
			Title:        `esca]]ped [chara\cters`,
			Href:         `esca]]ped [chara\cters`,
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         []core.LinkRelation{},
			Snippet:      `It can contain [[esca]\]ped \[chara\\cters]].`,
			SnippetStart: 373,
			SnippetEnd:   418,
		},
		{
			Title:        "Folgezettel link",
			Href:         "Folgezettel link",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         core.LinkRels("down"),
			Snippet:      "A [[[Folgezettel link]]] is surrounded by three brackets.",
			SnippetStart: 420,
			SnippetEnd:   477,
		},
		{
			Title:        "trailing hash",
			Href:         "trailing hash",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         core.LinkRels("down"),
			Snippet:      "Neuron also supports a [[trailing hash]]# for Folgezettel links.",
			SnippetStart: 479,
			SnippetEnd:   543,
		},
		{
			Title:        "leading hash",
			Href:         "leading hash",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         core.LinkRels("up"),
			Snippet:      "A #[[leading hash]] is used for #uplinks.",
			SnippetStart: 545,
			SnippetEnd:   586,
		},
		{
			Title:        "Trailing link",
			Href:         "trailing",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         core.LinkRels("down"),
			Snippet:      "Neuron links with titles: [[trailing|Trailing link]]# #[[leading |  Leading link]]",
			SnippetStart: 588,
			SnippetEnd:   670,
		},
		{
			Title:        "Leading link",
			Href:         "leading",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         core.LinkRels("up"),
			Snippet:      "Neuron links with titles: [[trailing|Trailing link]]# #[[leading |  Leading link]]",
			SnippetStart: 588,
			SnippetEnd:   670,
		},
		{
			Title:        "External links",
			Href:         "http://example.com",
			Type:         core.LinkTypeMarkdown,
			Rels:         []core.LinkRelation{},
			IsExternal:   true,
			Snippet:      `[External links](http://example.com) are marked [as such](ftp://domain).`,
			SnippetStart: 672,
			SnippetEnd:   744,
		},
		{
			Title:        "as such",
			Href:         "ftp://domain",
			Type:         core.LinkTypeMarkdown,
			Rels:         []core.LinkRelation{},
			IsExternal:   true,
			Snippet:      `[External links](http://example.com) are marked [as such](ftp://domain).`,
			SnippetStart: 672,
			SnippetEnd:   744,
		},
	})

	// Markdown links are decoded, but not WikiLinks.
	// i.e. https://github.com/zk-org/zk/issues/86
	test("[foo%20bar](202110031652%20foo%20bar)", []core.Link{
		{
			Title:        "foo%20bar",
			Href:         "202110031652 foo bar",
			Type:         core.LinkTypeMarkdown,
			IsExternal:   false,
			Rels:         []core.LinkRelation{},
			Snippet:      "[foo%20bar](202110031652%20foo%20bar)",
			SnippetStart: 0,
			SnippetEnd:   37,
		},
	})
	test("[[202110031652%20foo%20bar]]", []core.Link{
		{
			Title:        "202110031652%20foo%20bar",
			Href:         "202110031652%20foo%20bar",
			Type:         core.LinkTypeWikiLink,
			IsExternal:   false,
			Rels:         []core.LinkRelation{},
			Snippet:      "[[202110031652%20foo%20bar]]",
			SnippetStart: 0,
			SnippetEnd:   28,
		},
	})
}

// Test for https://github.com/zk-org/zk/issues/574
// Test that links inside footnotes are properly detected.
func TestParseLinkInFootnote(t *testing.T) {
	tests := []struct {
		name          string
		source        string
		expectedType  core.LinkType
		expectedHrefs []string
	}{
		{
			name:          "wiki link only in footnote",
			source:        "Text[^1].\n\n[^1]: [[note1]]",
			expectedType:  core.LinkTypeWikiLink,
			expectedHrefs: []string{"note1"},
		},
		{
			name:          "wiki link with surrounding text",
			source:        "Text[^1].\n\n[^1]: See [[note1]] for details.",
			expectedType:  core.LinkTypeWikiLink,
			expectedHrefs: []string{"note1"},
		},
		{
			name:          "multiple wiki links in footnote",
			source:        "Text[^1].\n\n[^1]: See [[note1]] and [[note2]].",
			expectedType:  core.LinkTypeWikiLink,
			expectedHrefs: []string{"note1", "note2"},
		},
		{
			name:          "markdown link in footnote",
			source:        "Text[^1].\n\n[^1]: See [docs](readme.md).",
			expectedType:  core.LinkTypeMarkdown,
			expectedHrefs: []string{"readme.md"},
		},
		{
			name:          "wiki link with title in footnote",
			source:        "Text[^1].\n\n[^1]: [[note1|Note Title]]",
			expectedType:  core.LinkTypeWikiLink,
			expectedHrefs: []string{"note1"},
		},
		{
			name:          "multiple footnotes with links",
			source:        "A[^1] and B[^2].\n\n[^1]: [[note1]]\n[^2]: [[note2]]",
			expectedType:  core.LinkTypeWikiLink,
			expectedHrefs: []string{"note1", "note2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := parse(t, tt.source)
			if len(content.Links) != len(tt.expectedHrefs) {
				t.Errorf("expected %d links, got %d: %v", len(tt.expectedHrefs), len(content.Links), content.Links)
				return
			}
			for i, link := range content.Links {
				assert.Equal(t, link.Href, tt.expectedHrefs[i])
				assert.Equal(t, link.Type, tt.expectedType)
			}
		})
	}
}

func TestParseMetadataFromFrontmatter(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		expected map[string]any
	}{
		{
			name:     "empty source",
			source:   "",
			expected: map[string]any{},
		},
		{
			name:     "no metadata - title only",
			source:   "# A title",
			expected: map[string]any{},
		},
		{
			name:     "empty frontmatter",
			source:   "---\n---\n# A title",
			expected: map[string]any{},
		},
		{
			name: "frontmatter with title, tags and nested values",
			source: `---
title: A title
tags:
  - tag1
  - "tag 2"
nested:
  key: value
---

Paragraph
`,
			expected: map[string]any{
				"title": "A title",
				"tags":  []any{"tag1", "tag 2"},
				"nested": map[string]any{
					"key": "value",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := parse(t, tt.source)
			assert.Equal(t, tt.expected, content.Metadata)
		})
	}
}

func TestParseLinksInFrontmatter(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		expected []core.Link
	}{
		{
			name: "wikilink in quoted string",
			source: `---
key: "[[wikilink]]"
---
`,
			expected: []core.Link{
				{
					Title:        "wikilink",
					Href:         "wikilink",
					Type:         core.LinkTypeWikiLink,
					IsExternal:   false,
					Rels:         []core.LinkRelation{},
					Snippet:      "[[wikilink]]",
					SnippetStart: 0,
					SnippetEnd:   12,
				},
			},
		},
		{
			name: "wikilink in list",
			source: `
---
key:
	- [[wikilink]]
---
`,
			expected: []core.Link{
				{
					Title:        "wikilink",
					Href:         "wikilink",
					Type:         core.LinkTypeWikiLink,
					IsExternal:   false,
					Rels:         []core.LinkRelation{},
					Snippet:      "key:\n\t- [[wikilink]]",
					SnippetStart: 5,
					SnippetEnd:   25,
				},
			},
		},
		{
			name: "wikilink inside list brackets",
			source: `
---
key: [ [[wiki link in a list]] ]
---
`,
			expected: []core.Link{
				{
					Title:        "wiki link in a list",
					Href:         "wiki link in a list",
					Type:         core.LinkTypeWikiLink,
					IsExternal:   false,
					Rels:         []core.LinkRelation{},
					Snippet:      "key: [ [[wiki link in a list]] ]",
					SnippetStart: 5,
					SnippetEnd:   37,
				},
			},
		},
		{
			name: "markdown-style link",
			source: `---
key: "[markdown title](path.md)"
---
`,
			expected: []core.Link{
				{
					Title:        "markdown title",
					Href:         "path.md",
					Type:         core.LinkTypeMarkdown,
					IsExternal:   false,
					Rels:         []core.LinkRelation{},
					Snippet:      "[markdown title](path.md)",
					SnippetStart: 0,
					SnippetEnd:   25,
				},
			},
		},
		{
			name: "external link",
			source: `---
key: "https://www.foo.com"
---
`,
			expected: []core.Link{
				{
					Title:        "https://www.foo.com",
					Href:         "https://www.foo.com",
					Type:         core.LinkTypeImplicit,
					IsExternal:   true,
					Rels:         []core.LinkRelation{},
					Snippet:      "https://www.foo.com",
					SnippetStart: 0,
					SnippetEnd:   19,
				},
			},
		},
		{
			name: "wikilink with pipe title",
			source: `---
key: "[[link with | title]]"
---
`,
			expected: []core.Link{
				{
					Title:        "title",
					Href:         "link with",
					Type:         core.LinkTypeWikiLink,
					IsExternal:   false,
					Rels:         []core.LinkRelation{},
					Snippet:      "[[link with | title]]",
					SnippetStart: 0,
					SnippetEnd:   21,
				},
			},
		},
		{
			name: "wikilink unquoted",
			source: `---
key: [[link without quotes]]
---
`,
			expected: []core.Link{
				{
					Title:        "link without quotes",
					Href:         "link without quotes",
					Type:         core.LinkTypeWikiLink,
					IsExternal:   false,
					Rels:         []core.LinkRelation{},
					Snippet:      "[[link without quotes]]",
					SnippetStart: 0,
					SnippetEnd:   23,
				},
			},
		},
		{
			name: "wikilink inside quoted string",
			source: `---
key: "A [[link inside]] a string"
---
`,
			expected: []core.Link{
				{
					Title:        "link inside",
					Href:         "link inside",
					Type:         core.LinkTypeWikiLink,
					IsExternal:   false,
					Rels:         []core.LinkRelation{},
					Snippet:      "A [[link inside]] a string",
					SnippetStart: 0,
					SnippetEnd:   26,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := parse(t, tt.source)
			assert.Equal(t, tt.expected, content.Links)
		})
	}
}

func parse(t *testing.T, source string) core.NoteContent {
	return parseWithOptions(t, source, ParserOpts{
		HashtagEnabled:      true,
		MultiWordTagEnabled: true,
		ColontagEnabled:     true,
	})
}

func parseWithOptions(t *testing.T, source string, options ParserOpts) core.NoteContent {
	content, err := NewParser(options, &util.NullLogger).ParseNoteContent(source)
	assert.Nil(t, err)
	return *content
}

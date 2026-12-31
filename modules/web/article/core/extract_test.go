package core

import (
	"net/url"
	"strings"
	"testing"
)

func TestExtractStructuredArticle(t *testing.T) {
	article := NewExtractor().Extract(`
		<html lang="en" dir="ltr">
		  <head>
		    <base href="https://example.com/posts/" />
		    <title>Ignored Window Title | Example News</title>
		    <meta property="og:title" content="OG Title" />
		    <meta property="og:description" content="OG description" />
		    <meta property="og:image" content="/images/lead.jpg" />
		    <meta property="og:site_name" content="Example News" />
		    <link rel="canonical" href="/posts/structured-title" />
		    <script type="application/ld+json">
		      {
		        "@context": "https://schema.org",
		        "@graph": [
		          {
		            "@type": "NewsArticle",
		            "headline": "Structured Title",
		            "description": "Structured summary from JSON-LD",
		            "author": { "@type": "Person", "name": "Jane Doe" },
		            "publisher": { "@type": "Organization", "name": "Example News" },
		            "datePublished": "2026-03-30T10:00:00Z",
		            "dateModified": "2026-03-30T12:00:00Z",
		            "image": "/images/lead.jpg",
		            "keywords": ["ai", "news"],
		            "articleSection": "Technology",
		            "url": "/posts/structured-title"
		          }
		        ]
		      }
		    </script>
		  </head>
		  <body>
		    <article class="story article-content">
		      <header class="article-header">
		        <h1>Structured Title</h1>
		        <p class="byline">By Jane Doe</p>
		        <time datetime="2026-03-30T10:00:00Z">March 30, 2026</time>
		      </header>
		      <p>Ferret article extraction focuses on the readable story body instead of navigation clutter. This opening paragraph should survive cleanup and remain in the final text output for indexing pipelines.</p>
		      <p>The second paragraph adds more signal and keeps the candidate container strong enough to beat unrelated sections such as share tools, recommended content, and comment rails.</p>
		      <div class="share-tools">Share this story</div>
		      <section class="related-posts">
		        <a href="/posts/other">Other story</a>
		      </section>
		      <section class="comments">Comment thread here</section>
		    </article>
		  </body>
		</html>
	`)

	if article.Title == nil || *article.Title != "Structured Title" {
		t.Fatalf("unexpected title %+v", article.Title)
	}

	if article.Byline == nil || *article.Byline != "Jane Doe" {
		t.Fatalf("unexpected byline %+v", article.Byline)
	}

	if article.Excerpt == nil || *article.Excerpt != "Structured summary from JSON-LD" {
		t.Fatalf("unexpected excerpt %+v", article.Excerpt)
	}

	if article.SiteName == nil || *article.SiteName != "Example News" {
		t.Fatalf("unexpected siteName %+v", article.SiteName)
	}

	if article.PublishedAt == nil || *article.PublishedAt != "2026-03-30T10:00:00Z" {
		t.Fatalf("unexpected publishedAt %+v", article.PublishedAt)
	}

	if article.UpdatedAt == nil || *article.UpdatedAt != "2026-03-30T12:00:00Z" {
		t.Fatalf("unexpected updatedAt %+v", article.UpdatedAt)
	}

	if article.CanonicalURL == nil || *article.CanonicalURL != "https://example.com/posts/structured-title" {
		t.Fatalf("unexpected canonical url %+v", article.CanonicalURL)
	}

	if article.LeadImage == nil || *article.LeadImage != "https://example.com/images/lead.jpg" {
		t.Fatalf("unexpected lead image %+v", article.LeadImage)
	}

	if article.Text == nil || !strings.Contains(*article.Text, "readable story body") {
		t.Fatalf("unexpected text %+v", article.Text)
	}

	if strings.Contains(*article.Text, "Share this story") || strings.Contains(*article.Text, "Comment thread") {
		t.Fatalf("expected cleanup to remove boilerplate, got %q", *article.Text)
	}

	if article.HTML == nil || strings.Contains(*article.HTML, "related-posts") || strings.Contains(*article.HTML, "share-tools") {
		t.Fatalf("unexpected cleaned html %+v", article.HTML)
	}

	if article.Markdown == nil || strings.Contains(*article.Markdown, "Structured Title") {
		t.Fatalf("unexpected markdown %+v", article.Markdown)
	}

	if article.WordCount == nil || *article.WordCount < 35 {
		t.Fatalf("unexpected wordCount %+v", article.WordCount)
	}

	if article.ReadingTimeMinutes == nil || *article.ReadingTimeMinutes != 1 {
		t.Fatalf("unexpected readingTimeMinutes %+v", article.ReadingTimeMinutes)
	}

	if len(article.Tags) != 2 || article.Tags[0] != "ai" || article.Tags[1] != "news" {
		t.Fatalf("unexpected tags %v", article.Tags)
	}

	if len(article.Categories) != 1 || article.Categories[0] != "Technology" {
		t.Fatalf("unexpected categories %v", article.Categories)
	}
}

func TestExtractDocsLikePage(t *testing.T) {
	article := NewExtractor().Extract(`
		<html lang="en">
		  <head>
		    <title>API Guide | Example Docs</title>
		  </head>
		  <body>
		    <main id="docs-content" class="main docs-content">
		      <nav class="sidebar-nav"><a href="/docs/start">Start</a><a href="/docs/auth">Auth</a></nav>
		      <section>
		        <h1>API Guide</h1>
		        <p>This guide explains how to call the Example API, authenticate requests, and interpret the response body for automation and indexing workflows.</p>
		        <pre><code>GET /v1/items
Authorization: Bearer token</code></pre>
		        <table>
		          <tr><td>Field</td><td>Type</td></tr>
		          <tr><td>id</td><td>string</td></tr>
		          <tr><td>name</td><td>string</td></tr>
		        </table>
		        <p>Use the endpoint responsibly and cache responses when possible to avoid unnecessary load.</p>
		      </section>
		    </main>
		  </body>
		</html>
	`)

	if article.Title == nil || *article.Title != "API Guide" {
		t.Fatalf("unexpected title %+v", article.Title)
	}

	if article.SiteName == nil || *article.SiteName != "Example Docs" {
		t.Fatalf("unexpected siteName %+v", article.SiteName)
	}

	if article.Text == nil || !strings.Contains(*article.Text, "GET /v1/items") {
		t.Fatalf("unexpected text %+v", article.Text)
	}

	if strings.Contains(*article.Text, "sidebar-nav") || strings.Contains(*article.Text, "Start Auth") {
		t.Fatalf("expected sidebar cleanup, got %q", *article.Text)
	}

	if article.Markdown == nil || !strings.Contains(*article.Markdown, "| Field") || !strings.Contains(*article.Markdown, "GET /v1/items") {
		t.Fatalf("unexpected markdown %+v", article.Markdown)
	}
}

func TestExtractMetadataOnlyPage(t *testing.T) {
	article := NewExtractor().Extract(`
		<html>
		  <head>
		    <meta property="og:title" content="Portal Home" />
		    <meta property="og:description" content="Landing page description" />
		    <meta property="article:modified_time" content="Spring 2026" />
		    <link rel="canonical" href="/portal" />
		  </head>
		  <body>
		    <nav>
		      <a href="/news">News</a>
		      <a href="/sports">Sports</a>
		      <a href="/weather">Weather</a>
		    </nav>
		  </body>
		</html>
	`)

	if article.Title == nil || *article.Title != "Portal Home" {
		t.Fatalf("unexpected title %+v", article.Title)
	}

	if article.Excerpt == nil || *article.Excerpt != "Landing page description" {
		t.Fatalf("unexpected excerpt %+v", article.Excerpt)
	}

	if article.UpdatedAt == nil || *article.UpdatedAt != "Spring 2026" {
		t.Fatalf("unexpected updatedAt %+v", article.UpdatedAt)
	}

	if article.CanonicalURL == nil || *article.CanonicalURL != "/portal" {
		t.Fatalf("unexpected canonical url %+v", article.CanonicalURL)
	}

	if article.Text != nil || article.HTML != nil || article.Markdown != nil {
		t.Fatalf("expected nil body fields, got %+v", article)
	}
}

func TestExtractMalformedHTML(t *testing.T) {
	article := NewExtractor().Extract(`
		<html>
		  <head><title>Broken Example | Example Site</title></head>
		  <body>
		    <article class="content">
		      <h1>Broken Example</h1>
		      <p>Broken markup still contains enough readable prose to form an article extraction result for best-effort parsing, even when tags are not properly balanced and the tree needs recovery.
		      <p>The parser should recover and keep the article body accessible for downstream processing, indexing, and markdown conversion without treating the page as empty boilerplate.
		    </article>
		  </body>
		</html>
	`)

	if article.Title == nil || *article.Title != "Broken Example" {
		t.Fatalf("unexpected title %+v", article.Title)
	}

	if article.Text == nil || !strings.Contains(*article.Text, "best-effort parsing") {
		t.Fatalf("unexpected text %+v", article.Text)
	}
}

func TestExtractSanitizesReturnedHTMLAndMarkdown(t *testing.T) {
	article := NewExtractor().Extract(`
		<html>
		  <head>
		    <base href="https://example.com/posts/" />
		  </head>
		  <body>
		    <article class="story">
		      <p>This article includes enough prose to remain meaningful after sanitization while still exercising the returned HTML safety rules for consumers that render the extracted body directly.</p>
		      <p>The second paragraph adds safe and unsafe links, images, and attributes so the extractor can prove that markdown is rendered from the sanitized HTML fragment instead of the raw cleaned DOM.</p>
		      <p>
		        <a href="javascript:alert(1)" onclick="steal()">Unsafe</a>
		        <a href="/safe" style="color:red">Safe link</a>
		        <a href="mailto:news@example.com">Email</a>
		        <a href="tel:+15551234567">Call</a>
		      </p>
		      <p>
		        <img src="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==" onerror="steal()" alt="Bad" />
		        <img src="/hero.jpg" onerror="steal()" alt="Hero" />
		      </p>
		      <table><tr><th scope="col" onclick="boom()">Field</th><td rowspan="2" style="color:red">Value</td></tr></table>
		      <pre><code>const answer = 42;</code></pre>
		    </article>
		  </body>
		</html>
	`)

	if article.HTML == nil {
		t.Fatal("expected sanitized html")
	}

	if strings.Contains(*article.HTML, "onclick=") || strings.Contains(*article.HTML, "onerror=") || strings.Contains(*article.HTML, "style=") || strings.Contains(*article.HTML, "javascript:") || strings.Contains(*article.HTML, "data:text/html") {
		t.Fatalf("expected sanitized html, got %q", *article.HTML)
	}

	if !strings.Contains(*article.HTML, `href="https://example.com/safe"`) || !strings.Contains(*article.HTML, `href="mailto:news@example.com"`) || !strings.Contains(*article.HTML, `href="tel:+15551234567"`) || !strings.Contains(*article.HTML, `src="https://example.com/hero.jpg"`) {
		t.Fatalf("expected safe urls to remain in html, got %q", *article.HTML)
	}

	if article.Markdown == nil {
		t.Fatal("expected markdown")
	}

	if strings.Contains(*article.Markdown, "javascript:") || strings.Contains(*article.Markdown, "data:text/html") {
		t.Fatalf("expected sanitized markdown, got %q", *article.Markdown)
	}

	if !strings.Contains(*article.Markdown, "https://example.com/safe") || !strings.Contains(*article.Markdown, "mailto:news@example.com") || !strings.Contains(*article.Markdown, "tel:+15551234567") || !strings.Contains(*article.Markdown, "https://example.com/hero.jpg") {
		t.Fatalf("expected safe urls to remain in markdown, got %q", *article.Markdown)
	}
}

func TestExtractSourceUsesSourceURLFallback(t *testing.T) {
	sourceURL, err := url.Parse("https://example.com/docs/rendered-guide")
	if err != nil {
		t.Fatalf("unexpected url parse error: %v", err)
	}

	article := NewExtractor().ExtractSource(Source{
		HTML: `
			<html>
			  <head>
			    <link rel="canonical" href="/docs/rendered-guide" />
			    <meta property="og:image" content="/media/guide.jpg" />
			  </head>
			  <body>
			    <article class="guide">
			      <p>This rendered guide is extracted from a DOM snapshot and should still resolve relative metadata URLs by falling back to the source page URL.</p>
			      <p>That fallback matters for pages opened through the HTML module where there is no explicit base tag in the document.</p>
			    </article>
			  </body>
			</html>
		`,
		SourceURL: sourceURL,
	})

	if article.CanonicalURL == nil || *article.CanonicalURL != "https://example.com/docs/rendered-guide" {
		t.Fatalf("unexpected canonicalUrl %+v", article.CanonicalURL)
	}

	if article.LeadImage == nil || *article.LeadImage != "https://example.com/media/guide.jpg" {
		t.Fatalf("unexpected leadImage %+v", article.LeadImage)
	}
}

func TestExtractSourceResolvesRelativeBaseAgainstSourceURL(t *testing.T) {
	sourceURL, err := url.Parse("https://example.com/posts/2026/story")
	if err != nil {
		t.Fatalf("unexpected url parse error: %v", err)
	}

	article := NewExtractor().ExtractSource(Source{
		SourceURL: sourceURL,
		HTML: `
			<html>
			  <head>
			    <base href="/assets/" />
			    <link rel="canonical" href="item.html" />
			  </head>
			  <body>
			    <article class="story">
			      <p>This rendered article should resolve relative metadata and body URLs against the declared base element instead of the source page path.</p>
			      <p>This second paragraph keeps the candidate comfortably above the meaningful-text threshold while still exercising a relative <a href="story-link">Story link</a> inside the extracted body fragment.</p>
			      <img src="hero.jpg" alt="Hero" />
			    </article>
			  </body>
			</html>
		`,
	})

	if article.CanonicalURL == nil || *article.CanonicalURL != "https://example.com/assets/item.html" {
		t.Fatalf("unexpected canonicalUrl %+v", article.CanonicalURL)
	}

	if article.LeadImage == nil || *article.LeadImage != "https://example.com/assets/hero.jpg" {
		t.Fatalf("unexpected leadImage %+v", article.LeadImage)
	}

	if article.HTML == nil || !strings.Contains(*article.HTML, `href="https://example.com/assets/story-link"`) || !strings.Contains(*article.HTML, `src="https://example.com/assets/hero.jpg"`) {
		t.Fatalf("expected base-resolved html urls, got %+v", article.HTML)
	}

	if article.Markdown == nil || !strings.Contains(*article.Markdown, "https://example.com/assets/story-link") || !strings.Contains(*article.Markdown, "https://example.com/assets/hero.jpg") {
		t.Fatalf("expected base-resolved markdown urls, got %+v", article.Markdown)
	}
}

func TestExtractSourceMatchesCanonicalRelTokens(t *testing.T) {
	sourceURL, err := url.Parse("https://example.com/posts/2026/story")
	if err != nil {
		t.Fatalf("unexpected url parse error: %v", err)
	}

	article := NewExtractor().ExtractSource(Source{
		SourceURL: sourceURL,
		HTML: `
			<html>
			  <head>
			    <link rel="alternate canonical" href="/posts/canonical-story" />
			  </head>
			  <body>
			    <article class="story">
			      <p>This article includes enough readable prose for extraction while its canonical link uses multiple rel tokens that should still be detected.</p>
			      <p>The fallback should treat rel as a token list instead of an exact string match.</p>
			    </article>
			  </body>
			</html>
		`,
	})

	if article.CanonicalURL == nil || *article.CanonicalURL != "https://example.com/posts/canonical-story" {
		t.Fatalf("unexpected canonicalUrl %+v", article.CanonicalURL)
	}
}

func TestExtractPrefersArticleScopedStrictTimes(t *testing.T) {
	article := NewExtractor().Extract(`
		<html>
		  <body>
		    <header>
		      <time>9:00 AM</time>
		    </header>
		    <article class="story">
		      <h1>Story Title</h1>
		      <time datetime="2026-03-30T10:00:00Z">March 30, 2026</time>
		      <time class="modified" datetime="2026-03-30T12:00:00Z">Updated</time>
		      <p>This article contains enough readable prose to remain above the meaningful-text threshold while ensuring the timestamp fallback prefers the article body over unrelated page chrome.</p>
		      <p>The updated timestamp is marked with a modified signal so it should populate updatedAt without affecting publishedAt.</p>
		    </article>
		  </body>
		</html>
	`)

	if article.PublishedAt == nil || *article.PublishedAt != "2026-03-30T10:00:00Z" {
		t.Fatalf("unexpected publishedAt %+v", article.PublishedAt)
	}

	if article.UpdatedAt == nil || *article.UpdatedAt != "2026-03-30T12:00:00Z" {
		t.Fatalf("unexpected updatedAt %+v", article.UpdatedAt)
	}
}

func TestExtractPrefersSelectedCandidateTimesForGenericContainers(t *testing.T) {
	article := NewExtractor().Extract(`
		<html>
		  <body>
		    <header>
		      <time datetime="2026-03-01T09:00:00Z">March 1</time>
		    </header>
		    <div class="content story">
		      <time datetime="2026-03-30T10:00:00Z">March 30</time>
		      <p>This generic story container still has enough readable prose to qualify as the extracted article body even though it does not use article or main semantics.</p>
		      <p>The timestamp fallback should therefore prefer the selected content root instead of inheriting the earlier header time from page chrome.</p>
		    </div>
		  </body>
		</html>
	`)

	if article.PublishedAt == nil || *article.PublishedAt != "2026-03-30T10:00:00Z" {
		t.Fatalf("unexpected publishedAt %+v", article.PublishedAt)
	}
}

func TestExtractFallsBackToWholeDocumentTimeWhenNoArticleRootMatches(t *testing.T) {
	article := NewExtractor().Extract(`
		<html>
		  <body>
		    <section class="hero">
		      <time datetime="2026-03-30T10:00:00Z">March 30</time>
		    </section>
		    <nav>
		      <a href="/news">News</a>
		      <a href="/sports">Sports</a>
		    </nav>
		  </body>
		</html>
	`)

	if article.PublishedAt == nil || *article.PublishedAt != "2026-03-30T10:00:00Z" {
		t.Fatalf("unexpected publishedAt %+v", article.PublishedAt)
	}
}

func TestExtractPreservesApproximateMetaDates(t *testing.T) {
	article := NewExtractor().Extract(`
		<html>
		  <head>
		    <meta property="og:title" content="Approximate Dates" />
		    <meta property="article:published_time" content="Spring 2026" />
		  </head>
		  <body>
		    <nav><a href="/archive">Archive</a></nav>
		  </body>
		</html>
	`)

	if article.PublishedAt == nil || *article.PublishedAt != "Spring 2026" {
		t.Fatalf("unexpected publishedAt %+v", article.PublishedAt)
	}
}

func TestExtractSourceUsesTitleHintAsFallback(t *testing.T) {
	article := NewExtractor().ExtractSource(Source{
		HTML: `
			<html>
			  <body>
			    <main class="docs-content">
			      <h1>Rendered Guide</h1>
			      <p>This guide was loaded through a rendered DOM snapshot and still needs sensible title and site-name fallback behavior.</p>
			      <p>The document lacks a title element, so the source title hint should be able to fill the publication name without overriding the in-body heading.</p>
			    </main>
			  </body>
			</html>
		`,
		TitleHint: stringPtr("Rendered Guide | Example Docs"),
	})

	if article.Title == nil || *article.Title != "Rendered Guide" {
		t.Fatalf("unexpected title %+v", article.Title)
	}

	if article.SiteName == nil || *article.SiteName != "Example Docs" {
		t.Fatalf("unexpected siteName %+v", article.SiteName)
	}
}

func TestExtractBlockBoundaries(t *testing.T) {
	const first = "First paragraph has enough words to count as an article body for the extractor heuristics to accept it as content."
	const second = "Second paragraph also has many words so that the readability scoring keeps it in the extracted output for sure."
	const fragment = `<p>` + first + `</p><p>` + second + `</p><h2>Section</h2><ul><li>one</li><li>two</li></ul>` +
		`<p>Third paragraph with a <a href="https://example.test/x">link</a> and <strong>bold</strong> text inside of it here.</p>`
	const wantText = first + " " + second + " Section one two Third paragraph with a link and bold text inside of it here."
	const wantMarkdown = first + "\n\n" + second + "\n\n## Section\n\n- one\n- two\n\n" +
		"Third paragraph with a [link](https://example.test/x) and **bold** text inside of it here."

	for _, tc := range []struct {
		name string
		body string
	}{
		{"compact", fragment},
		{"indented", strings.ReplaceAll(fragment, "><", ">\n  <")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			article := NewExtractor().Extract("<html><head><title>T</title></head><body><article><h1>T</h1>\n" +
				tc.body + "</article></body></html>")

			if got := valueOrEmpty(article.Text); got != wantText {
				t.Errorf("text = %q, want %q", got, wantText)
			}

			if got := valueOrEmpty(article.Markdown); got != wantMarkdown {
				t.Errorf("markdown = %q, want %q", got, wantMarkdown)
			}

			if got := valueOrEmpty(article.HTML); got != normalizeWhitespace(tc.body) {
				t.Errorf("html = %q, want %q", got, normalizeWhitespace(tc.body))
			}

			if valueOrEmpty(article.Title) != "T" || valueOrEmpty(article.Excerpt) != first {
				t.Errorf("unexpected title %q or excerpt %q", valueOrEmpty(article.Title), valueOrEmpty(article.Excerpt))
			}

			if article.WordCount == nil || *article.WordCount != len(strings.Fields(wantText)) {
				t.Error("word count should reflect the separated text")
			}
		})
	}
}

func TestCleanCandidateText(t *testing.T) {
	extractor := NewExtractor()

	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"nested blocks", `before<section><div>first</div>second<blockquote>third</blockquote></section>after`, "before first second third after"},
		{"nested lists", `<ol><li>one<ul><li>two</li><li>three</li></ul>four</li><li>five</li></ol>`, "one two three four five"},
		{"whitespace", " \t<p> first  line </p>\n <p>  </p><p>second<br>line</p> ", "first line second line"},
		{"inline", `<p>pre<a href="/x">fix</a><strong>ed</strong>, <em>co</em>operate<span>!</span></p>`, "prefixed, cooperate!"},
		{"table", `<table><tr><th>A</th><th>B</th></tr><tr><td>1</td><td>2</td></tr></table>`, "A B 1 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := mustArticleDocument(t, "<article>"+tc.body+"</article>")
			body := extractor.cleanCandidate(doc.Find("article"), nil, nil)

			if got := valueOrEmpty(body.Text); got != tc.want {
				t.Errorf("text = %q, want %q", got, tc.want)
			}
		})
	}
}

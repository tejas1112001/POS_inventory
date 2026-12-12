package campaigns

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSanitizeRemovesScriptsAndKeepsLayout(t *testing.T) {
	in := `<html><head><title>x</title><style>.a{color:red}</style><script>alert(1)</script></head>
<body onload="evil()"><table width="100%" bgcolor="#fff"><tr><td style="padding:8px" onclick="x()">Hi {{name}}</td></tr></table>
<a href="javascript:alert(1)">bad</a> <a href="https://shop.example/offer" target="_self">good</a> <a href="mailto:a@b.test">mail</a>
<img src="https://cdn.example/a.png" onerror="x()"><img src="data:image/png;base64,AAAA"><img src="/files/t/0f8fad5b-d9cb-469f-a165-70867728950e">
<iframe src="https://evil.test"></iframe><form action="https://evil.test"><input name="p"></form>
<custom-box>kept text</custom-box><svg><script>x</script></svg>
<div style="background:url(javascript:alert(1))">css</div><div style="width:expression(alert(1))">ie</div>
<div style="background:url('https://cdn.example/bg.png')">bg</div>
<!-- a comment --><p>&lt;script&gt; stays text</p></body></html>`
	out, empty := Sanitize(in)
	require.False(t, empty)
	for _, bad := range []string{"<script", "alert(1)", "onload", "onclick", "onerror", "javascript:", "<iframe", "<form", "<input",
		"data:image", "expression(", "<svg", "<title", "comment", "_self", "<custom-box"} {
		require.NotContains(t, out, bad)
	}
	for _, good := range []string{"<style>.a{color:red}</style>", `<table width="100%" bgcolor="#fff">`, `<td style="padding:8px">Hi {{name}}</td>`,
		`<a href="https://shop.example/offer" target="_blank">good</a>`, `<a href="mailto:a@b.test">`, `<img src="https://cdn.example/a.png">`,
		`<img src="/files/t/0f8fad5b-d9cb-469f-a165-70867728950e">`, "kept text", `<a>bad</a>`, `url(&#39;https://cdn.example/bg.png&#39;)`,
		"&lt;script&gt; stays text"} {
		require.Contains(t, out, good)
	}
	require.True(t, strings.HasPrefix(out, "<style>"), "styles come first")

	_, empty = Sanitize(`<script>only()</script><p>  </p>`)
	require.True(t, empty, "nothing visible")
	_, empty = Sanitize(`<img src="https://cdn.example/a.png">`)
	require.False(t, empty, "a picture alone is content")
	out, _ = Sanitize(`<style>@import url(https://evil.test/x.css)</style><style>p{x:1}</style><p>a</p>`)
	require.Equal(t, "<style>p{x:1}</style><p>a</p>", out)
	out, _ = Sanitize(`<p style="color:\72 ed">a</p><a href=" https://x.test/a b">l</a>`)
	require.Equal(t, `<p>a</p><a>l</a>`, out)
}

func TestRenderFillsMergeFieldsAndAddsFooter(t *testing.T) {
	html, _ := Sanitize(`<style>p{color:red}</style><p>Dear {{ name }}, from {{shop}}</p><img src="/files/t/0f8fad5b-d9cb-469f-a165-70867728950e"><a href="https://x.test/o">Offer</a>`)
	m := Render(Message{Subject: "Hi {{name}}\r\nBcc: x@evil.test", HTML: html, Name: `<b>Ravi</b> & "Co"`,
		Shop: Shop{Name: "Shop & Co", Address: "1 MG Road\nPune", Phone: "+91 98765 43210"}, BaseURL: "https://shop.example",
		Unsubscribe: "https://shop.example/unsubscribe?t=abc"})
	require.Equal(t, `Hi <b>Ravi</b> & "Co" Bcc: x@evil.test`, m.Subject, "one line; the mailer encodes it")
	require.Contains(t, m.HTML, "Dear &lt;b&gt;Ravi&lt;/b&gt; &amp; &#34;Co&#34;, from Shop &amp; Co")
	require.Contains(t, m.HTML, `src="https://shop.example/files/t/0f8fad5b-d9cb-469f-a165-70867728950e"`)
	require.Contains(t, m.HTML, `<head><meta charset="utf-8">`)
	require.Contains(t, m.HTML, `<style>p{color:red}</style></head>`)
	require.Contains(t, m.HTML, `<a href="https://shop.example/unsubscribe?t=abc"`)
	require.Contains(t, m.HTML, "1 MG Road Pune · +91 98765 43210")
	require.Contains(t, m.Text, `Dear <b>Ravi</b> & "Co", from Shop & Co`)
	require.Contains(t, m.Text, "Offer (https://x.test/o)")
	require.Contains(t, m.Text, "Unsubscribe: https://shop.example/unsubscribe?t=abc")
	require.NotContains(t, m.Text, "color:red")
}

func TestDesignsAreClean(t *testing.T) {
	keys := map[string]bool{}
	for _, d := range Designs {
		out, empty := Sanitize(d.HTML)
		require.False(t, empty, d.Key)
		require.NotEmpty(t, d.Subject, d.Key)
		require.False(t, keys[d.Key], "unique keys")
		keys[d.Key] = true
		// The ready-made designs survive cleaning unchanged in substance.
		require.Contains(t, out, "{{shop}}", d.Key)
		require.LessOrEqual(t, len(out), MaxHTML)
	}
}

func TestTokensAndMasking(t *testing.T) {
	a, ha := NewToken()
	b, _ := NewToken()
	require.NotEqual(t, a, b)
	require.Len(t, ha, 32)
	require.Equal(t, ha, HashToken(a))
	require.Equal(t, "ra***@gmail.com", maskEmail("ravi@gmail.com"))
	require.Equal(t, "a***@x.test", maskEmail("ab@x.test"))
	require.Equal(t, "", maskEmail("nope"))
}

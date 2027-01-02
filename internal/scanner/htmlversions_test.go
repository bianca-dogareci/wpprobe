// Copyright (c) 2025 Valentin Lobstein (Chocapikk) <balgogan@protonmail.com>
//
// Permission is hereby granted, free of charge, to any person obtaining a copy of
// this software and associated documentation files (the "Software"), to deal in
// the Software without restriction, including without limitation the rights to
// use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
// the Software, and to permit persons to whom the Software is furnished to do so,
// subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
// FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
// COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
// IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
// CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

package scanner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	wphttp "github.com/Chocapikk/wpprobe/internal/http"
	"github.com/Chocapikk/wpprobe/internal/wordfence"
)

// TestAssetVersion covers reading the ver= value of a plugin URL from the
// bytes that follow its slug. A value that is not a plain version number is
// dropped, which leaves the version to readme.txt as before. So is the value
// of a file in a folder of bundled libraries, and a single number below 100,
// like the 1 that WordPress prints for a version of true.
func TestAssetVersion(t *testing.T) {
	tests := []struct {
		name  string
		after string
		want  string
	}{
		{
			name:  "query string",
			after: `/assets/css/frontend.min.css?ver=4.4.3`,
			want:  "4.4.3",
		},
		{
			name:  "after another parameter",
			after: `/build/index.js?id=main&ver=4.4.3`,
			want:  "4.4.3",
		},
		{
			name:  "before another parameter",
			after: `/assets/js/app.js?ver=4.4.3&id=main`,
			want:  "4.4.3",
		},
		{
			name:  "single number below 100",
			after: `/assets/js/app.js?ver=3`,
			want:  "",
		},
		{
			name:  "single number of 99",
			after: `/assets/js/app.js?ver=99`,
			want:  "",
		},
		{
			name:  "single number of 100",
			after: `/assets/js/app.js?ver=100`,
			want:  "100",
		},
		{
			name:  "rest of the tag in text",
			after: `/assets/js/app.js?ver=4.4.3"></script>`,
			want:  "4.4.3",
		},
		{
			name:  "&amp; in script text",
			after: `/assets/js/app.js?id=main&amp;ver=4.4.3`,
			want:  "4.4.3",
		},
		{
			name:  "&#038; in script text",
			after: `/assets/js/app.js?id=main&#038;ver=4.4.3`,
			want:  "4.4.3",
		},
		{
			name:  "escaped JSON path",
			after: `\/assets\/js\/app.js?ver=4.4.3","debug":false`,
			want:  "4.4.3",
		},
		{
			name:  "\\u0026 in JSON",
			after: `\/assets\/js\/app.js?id=main\u0026ver=4.4.3","debug":false`,
			want:  "4.4.3",
		},
		{
			name:  "JSON nested in a JSON string",
			after: `\\\/assets\\\/js\\\/app.js?ver=4.4.3\"}`,
			want:  "4.4.3",
		},
		{
			name:  "closed by a CSS parenthesis",
			after: `/fonts/icons.woff2?ver=4.4.3) format('woff2')`,
			want:  "4.4.3",
		},
		{
			name:  "closed by a fragment",
			after: `/fonts/icons.eot?ver=4.4.3#iefix) format('embedded-opentype')`,
			want:  "4.4.3",
		},
		{
			name:  "no query string",
			after: `/assets/css/frontend.min.css`,
			want:  "",
		},
		{
			name:  "no ver parameter",
			after: `/assets/css/frontend.min.css?v=4.4.3`,
			want:  "",
		},
		{
			name:  "parameter whose name ends in ver",
			after: `/assets/css/frontend.min.css?server=4.4.3`,
			want:  "",
		},
		{
			name:  "empty value",
			after: `/assets/css/frontend.min.css?ver=&id=main`,
			want:  "",
		},
		{
			name:  "pre-release suffix",
			after: `/assets/js/app.js?ver=4.5.0-beta1`,
			want:  "",
		},
		{
			name:  "hash",
			after: `/assets/js/app.js?ver=3f9a2c1e`,
			want:  "",
		},
		{
			name:  "stray dots",
			after: `/assets/js/app.js?ver=4..4`,
			want:  "",
		},
		{
			name:  "timestamp",
			after: `/assets/css/custom.css?ver=1765372800`,
			want:  "",
		},
		{
			name:  "date-style version",
			after: `/assets/css/custom.css?ver=20251210`,
			want:  "20251210",
		},
		{
			name:  "first number of 100 or more",
			after: `/assets/css/custom.css?ver=200.3.9`,
			want:  "200.3.9",
		},
		{
			name:  "ver of the next URL",
			after: `/assets/css/a.css","core":"\/wp-includes\/js\/b.js?ver=7.2"`,
			want:  "",
		},
		{
			name:  "ver after a space",
			after: `/img/logo.png 1x, /wp-content/uploads/logo-2x.png?ver=2 2x`,
			want:  "",
		},
		{
			name:  "ver of the URL the path is carried in",
			after: `/assets/js/app.js&ver=4.4.3`,
			want:  "",
		},
		{
			name:  "library folder",
			after: `/assets/lib/chosen/chosen.min.css?ver=1.8.7`,
			want:  "",
		},
		{
			name:  "vendor folder in escaped JSON",
			after: `\/vendor\/menu.js?ver=1.2.1","debug":false`,
			want:  "",
		},
		{
			name:  "third-party folder",
			after: `/assets/third-party/quill/quill.min.js?ver=1.3.6`,
			want:  "",
		},
		{
			name:  "library folder name in capitals",
			after: `/assets/Lib/chosen/chosen.min.css?ver=1.8.7`,
			want:  "",
		},
		{
			name:  "folder whose name starts with lib",
			after: `/library/js/app.js?ver=2.0`,
			want:  "2.0",
		},
		{
			name:  "file named like a library folder",
			after: `/js/vendor.js?ver=2.0`,
			want:  "2.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(assetVersion([]byte(tt.after))); got != tt.want {
				t.Errorf("assetVersion(%q) = %q, want %q", tt.after, got, tt.want)
			}
		})
	}
}

// TestExtractPluginVersions covers counting the ver= values in each plugin's URLs.
func TestExtractPluginVersions(t *testing.T) {
	tests := []struct {
		name         string
		html         string
		wantVersions map[string]map[string]int
	}{
		{
			name:         "own version on every asset",
			html:         `<link href="/wp-content/plugins/foo/css/a.css?ver=4.4.3"><script src="/wp-content/plugins/foo/js/a.js?ver=4.4.3"></script>`,
			wantVersions: map[string]map[string]int{"foo": {"4.4.3": 2}},
		},
		{
			name:         "bundled library in a library folder",
			html:         `<link href="/wp-content/plugins/foo/css/a.css?ver=4.4.3"><script src="/wp-content/plugins/foo/js/a.js?ver=4.4.3"></script><script src="/wp-content/plugins/foo/assets/lib/swiper/v8/swiper.min.js?ver=8.4.5"></script>`,
			wantVersions: map[string]map[string]int{"foo": {"4.4.3": 2}},
		},
		{
			name:         "versions counted per plugin",
			html:         `<link href="/wp-content/plugins/foo/css/a.css?ver=4.4.3"><link href="/wp-content/plugins/bar/css/b.css?ver=1.2">`,
			wantVersions: map[string]map[string]int{"foo": {"4.4.3": 1}, "bar": {"1.2": 1}},
		},
		{
			name:         "&#038; decoded in an attribute",
			html:         `<script src="/wp-content/plugins/foo/js/a.js?id=main&#038;ver=4.4.3"></script>`,
			wantVersions: map[string]map[string]int{"foo": {"4.4.3": 1}},
		},
		{
			name:         "escaped JSON in a script",
			html:         `<script>var c={"url":"https:\/\/e.com\/wp-content\/plugins\/foo\/js\/a.js?ver=4.4.3"};</script>`,
			wantVersions: map[string]map[string]int{"foo": {"4.4.3": 1}},
		},
		{
			name: "asset without a version",
			html: `<script src="/wp-content/plugins/foo/js/a.js"></script>`,
		},
		{
			name: "value that is not a version",
			html: `<script src="/wp-content/plugins/foo/js/a.js?ver=3f9a2c1e"></script>`,
		},
		{
			name: "themes are not counted",
			html: `<link href="/wp-content/themes/bar/style.css?ver=1.0">`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plugins := make(map[string]struct{})
			themes := make(map[string]struct{})
			versions := make(map[string]map[string]int)
			if err := extractSlugsFromReader(strings.NewReader(tt.html), plugins, themes, versions, new(string)); err != nil {
				t.Fatalf("extractSlugsFromReader returned error: %v", err)
			}

			want := tt.wantVersions
			if want == nil {
				want = map[string]map[string]int{}
			}
			if !reflect.DeepEqual(versions, want) {
				t.Errorf("versions = %v, want %v", versions, want)
			}
		})
	}
}

// TestExtractWordPressVersion covers reading WordPress's own version from a page.
func TestExtractWordPressVersion(t *testing.T) {
	tests := []struct {
		name        string
		html        string
		wantVersion string
	}{
		{
			name:        "generator meta tag",
			html:        `<meta name="generator" content="WordPress 7.2" />`,
			wantVersion: "7.2",
		},
		{
			name:        "generator attributes in any order",
			html:        `<meta content="WordPress 7.2" name="generator">`,
			wantVersion: "7.2",
		},
		{
			name:        "core stylesheet",
			html:        `<link rel="stylesheet" id="wp-block-library-css" href="https://e.com/wp-includes/css/dist/block-library/style.min.css?ver=7.2" media="all">`,
			wantVersion: "7.2",
		},
		{
			name:        "core block stylesheet",
			html:        `<link rel="stylesheet" href="/wp-includes/blocks/navigation/style.min.css?ver=7.2">`,
			wantVersion: "7.2",
		},
		{
			name:        "emoji script in escaped JSON",
			html:        `<script>window._wpemojiSettings = {"source":{"concatemoji":"https:\/\/e.com\/wp-includes\/js\/wp-emoji-release.min.js?ver=7.2"}};</script>`,
			wantVersion: "7.2",
		},
		{
			name:        "feed generator",
			html:        `<rss><channel><generator>https://wordpress.org/?v=7.2</generator></channel></rss>`,
			wantVersion: "7.2",
		},
		{
			name:        "feed generator before WordPress 4.4",
			html:        `<rss><channel><generator>http://wordpress.org/?v=4.3.1</generator></channel></rss>`,
			wantVersion: "4.3.1",
		},
		{
			name:        "same version from several sources",
			html:        `<meta name="generator" content="WordPress 7.2"><link href="/wp-includes/css/dist/block-library/style.min.css?ver=7.2">`,
			wantVersion: "7.2",
		},
		{
			name:        "version without a dot",
			html:        `<link href="/wp-includes/css/classic-themes.min.css?ver=1"><link href="/wp-includes/css/dist/block-library/style.min.css?ver=6.1.1">`,
			wantVersion: "6.1.1",
		},
		{
			name: "generator of another product",
			html: `<meta name="generator" content="Elementor 4.4.3; features: e_font_icon_svg">`,
		},
		{
			name: "WordPress link outside the feed generator",
			html: `<p><a href="https://wordpress.org/?v=7.2">https://wordpress.org/?v=7.2</a></p>`,
		},
		{
			name: "library bundled with WordPress",
			html: `<script src="/wp-includes/js/jquery/jquery.min.js?ver=3.7.1"></script>`,
		},
		{
			name: "plugin asset",
			html: `<link href="/wp-content/plugins/foo/css/a.css?ver=4.4.3">`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plugins := make(map[string]struct{})
			themes := make(map[string]struct{})
			var version string
			if err := extractSlugsFromReader(strings.NewReader(tt.html), plugins, themes, make(map[string]map[string]int), &version); err != nil {
				t.Fatalf("extractSlugsFromReader returned error: %v", err)
			}

			if version != tt.wantVersion {
				t.Errorf("WordPress version = %q, want %q", version, tt.wantVersion)
			}
		})
	}
}

// TestPickPluginVersions covers choosing one version per plugin from its counts.
func TestPickPluginVersions(t *testing.T) {
	tests := []struct {
		name             string
		counts           map[string]map[string]int
		wordpressVersion string
		want             map[string]string
	}{
		{
			name:             "single version",
			counts:           map[string]map[string]int{"foo": {"4.4.3": 2}},
			wordpressVersion: "7.2",
			want:             map[string]string{"foo": "4.4.3"},
		},
		{
			name:             "most common value wins",
			counts:           map[string]map[string]int{"foo": {"4.4.3": 2, "8.4.5": 1}},
			wordpressVersion: "7.2",
			want:             map[string]string{"foo": "4.4.3"},
		},
		{
			name:             "versions picked per plugin",
			counts:           map[string]map[string]int{"foo": {"4.4.3": 1}, "bar": {"1.2": 1}},
			wordpressVersion: "7.2",
			want:             map[string]string{"foo": "4.4.3", "bar": "1.2"},
		},
		{
			name:             "WordPress version dropped",
			counts:           map[string]map[string]int{"foo": {"7.2": 3, "4.4.3": 1}},
			wordpressVersion: "7.2",
			want:             map[string]string{"foo": "4.4.3"},
		},
		{
			name:             "only the WordPress version",
			counts:           map[string]map[string]int{"foo": {"7.2": 2}},
			wordpressVersion: "7.2",
		},
		{
			name:             "tie",
			counts:           map[string]map[string]int{"foo": {"4.4.3": 1, "8.4.5": 1}},
			wordpressVersion: "7.2",
		},
		{
			name:   "WordPress version not found on the page",
			counts: map[string]map[string]int{"foo": {"7.2": 2}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pickPluginVersions(tt.counts, tt.wordpressVersion)
			want := tt.want
			if want == nil {
				want = map[string]string{}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("pickPluginVersions = %v, want %v", got, want)
			}
		})
	}
}

// TestDiscoverFromHTMLPluginVersions covers the plugin versions discoverFromHTML
// returns for a site.
func TestDiscoverFromHTMLPluginVersions(t *testing.T) {
	const pluginAssets = `<link rel="stylesheet" href="/wp-content/plugins/foo/css/style.css?ver=1.5">
<script src="/wp-content/plugins/foo/js/app.js?ver=1.5"></script>
<script src="/wp-content/plugins/foo/js/legacy.js?ver=7.2"></script>
<script src="/wp-content/plugins/bar/js/app.js?ver=7.2"></script>`

	tests := []struct {
		name     string
		homepage string
		feed     string
		want     map[string]string
	}{
		{
			name:     "WordPress version on the homepage",
			homepage: `<link rel="stylesheet" href="/wp-includes/css/dist/block-library/style.min.css?ver=7.2">` + pluginAssets + `<meta name="generator" content="WordPress 7.2">`,
			want:     map[string]string{"foo": "1.5"},
		},
		{
			name:     "WordPress version in the feed",
			homepage: pluginAssets,
			feed:     `<rss><channel><generator>https://wordpress.org/?v=7.2</generator></channel></rss>`,
			want:     map[string]string{"foo": "1.5"},
		},
		{
			name:     "no WordPress version",
			homepage: pluginAssets,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/":
					_, _ = w.Write([]byte(tt.homepage))
				case r.URL.Path == "/feed/" && tt.feed != "":
					_, _ = w.Write([]byte(tt.feed))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer ts.Close()

			result, err := discoverFromHTML(context.TODO(), ts.URL, wphttp.Config{MaxRedirects: -1})
			if err != nil {
				t.Fatalf("discoverFromHTML returned error: %v", err)
			}

			want := tt.want
			if want == nil {
				want = map[string]string{}
			}
			if !reflect.DeepEqual(result.PluginVersions, want) {
				t.Errorf("PluginVersions = %v, want %v", result.PluginVersions, want)
			}
		})
	}
}

// TestHTMLVersionFits covers which versions read from a page can be a plugin's
// own, given its vulnerability entries.
func TestHTMLVersionFits(t *testing.T) {
	tests := []struct {
		name    string
		version string
		vulns   []*wordfence.Vulnerability
		want    bool
	}{
		{
			name:    "plain version",
			version: "1.5",
			want:    true,
		},
		{
			name:    "date version on a plugin numbered by date",
			version: "20251121",
			vulns:   []*wordfence.Vulnerability{{FromVersion: "0.0.0", ToVersion: "20260916"}},
			want:    true,
		},
		{
			name:    "year-first version on a plugin numbered that way",
			version: "2024.3",
			vulns:   []*wordfence.Vulnerability{{FromVersion: "0.0.0", ToVersion: "2024.5"}},
			want:    true,
		},
		{
			name:    "date version on a plugin numbered by year",
			version: "20251121",
			vulns:   []*wordfence.Vulnerability{{FromVersion: "0.0.0", ToVersion: "2024.5"}},
		},
		{
			name:    "year-first version on a plugin numbered by date",
			version: "2024.3",
			vulns:   []*wordfence.Vulnerability{{FromVersion: "0.0.0", ToVersion: "20260916"}},
		},
		{
			name:    "short date version on a plugin numbered by short date",
			version: "250419",
			vulns:   []*wordfence.Vulnerability{{FromVersion: "0.0.0", ToVersion: "260916"}},
			want:    true,
		},
		{
			name:    "short date version on a plugin numbered by full date",
			version: "250419",
			vulns:   []*wordfence.Vulnerability{{FromVersion: "0.0.0", ToVersion: "20260916"}},
		},
		{
			name:    "date version on a plugin numbered normally",
			version: "20230809",
			vulns:   []*wordfence.Vulnerability{{FromVersion: "0.0.0", ToVersion: "4.4.3"}},
		},
		{
			name:    "date version on a plugin with no vulnerability entries",
			version: "20230809",
		},
		{
			name:    "date version on a plugin with only the every-version placeholder",
			version: "20230809",
			vulns:   []*wordfence.Vulnerability{{FromVersion: "0.0.0", ToVersion: "999999.0.0"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := htmlVersionFits(tt.version, tt.vulns); got != tt.want {
				t.Errorf("htmlVersionFits(%q) = %v, want %v", tt.version, got, tt.want)
			}
		})
	}
}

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
	"bytes"

	"github.com/Chocapikk/wpprobe/internal/wordfence"
)

// maxAssetMajorVersion is the limit for the first number of a ver= value.
// Values at or above it are Unix timestamps, not versions.
const maxAssetMajorVersion = 1000000000

var (
	verParam        = []byte("ver=")
	paramSeparators = [][]byte{[]byte("?"), []byte("&"), []byte("&amp;"), []byte("&#038;"), []byte(`\u0026`)}
	libraryDirs     = []string{"lib", "libs", "vendor", "vendors", "third-party", "node_modules"}
)

// assetVersion returns the ver= value of a plugin URL, from after its slug, or nil.
func assetVersion(after []byte) []byte {
	end := 0
	for end < len(after) && isURLByte(after[end]) {
		end++
	}
	after = after[:end]
	q := bytes.IndexByte(after, '?')
	if q < 0 || inLibraryDir(after[:q]) {
		return nil
	}
	query := after[q:]
	for i := 1; ; {
		j := bytes.Index(query[i:], verParam)
		if j < 0 {
			return nil
		}
		i += j
		if startsParam(query[:i]) {
			return versionNumber(query[i+len(verParam):])
		}
		i += len(verParam)
	}
}

// isURLByte reports whether c can continue a URL.
func isURLByte(c byte) bool {
	switch c {
	case '"', '\'', '`', ' ', '\t', '\n', '\r', '<', '>', '(', ')':
		return false
	}
	return true
}

// inLibraryDir reports whether path goes through a directory of bundled libraries.
func inLibraryDir(path []byte) bool {
	for i := 0; i < len(path); {
		n := separatorLen(path[i:])
		if n == 0 {
			i++
			continue
		}
		i += n
		for _, dir := range libraryDirs {
			if hasFoldPrefix(path[i:], dir) && separatorLen(path[i+len(dir):]) > 0 {
				return true
			}
		}
	}
	return false
}

// startsParam reports whether before ends with a query parameter separator.
func startsParam(before []byte) bool {
	for _, sep := range paramSeparators {
		if bytes.HasSuffix(before, sep) {
			return true
		}
	}
	return false
}

// versionNumber returns the plain version number b starts with, or nil. A
// single number below dateLikeMajorVersion gives nil, as releases that low
// have a dot.
func versionNumber(b []byte) []byte {
	major, inMajor := 0, true
	end, digits := 0, 0
	for end < len(b) {
		c := b[end]
		if c >= '0' && c <= '9' {
			digits++
			if inMajor {
				if major = major*10 + int(c-'0'); major >= maxAssetMajorVersion {
					return nil
				}
			}
		} else if c == '.' && digits > 0 {
			digits, inMajor = 0, false
		} else {
			break
		}
		end++
	}
	if digits == 0 || inMajor && major < dateLikeMajorVersion {
		return nil
	}
	if end < len(b) && b[end] != '&' && b[end] != '#' && b[end] != '\\' {
		return nil
	}
	return b[:end]
}

// countVersion adds one to the count of version for slug, unless version is nil.
func countVersion(pluginVersions map[string]map[string]int, slug string, version []byte) {
	if version == nil {
		return
	}
	counts := pluginVersions[slug]
	if counts == nil {
		counts = make(map[string]int)
		pluginVersions[slug] = counts
	}
	counts[string(version)]++
}

// pickPluginVersions returns the most common version of each plugin, leaving out
// WordPress's own version. A tie or a missing WordPress version gives no version.
func pickPluginVersions(pluginVersions map[string]map[string]int, wordpressVersion string) map[string]string {
	if wordpressVersion == "" {
		return map[string]string{}
	}
	picked := make(map[string]string, len(pluginVersions))
	for slug, counts := range pluginVersions {
		best, bestCount, tied := "", 0, false
		for version, n := range counts {
			if version == wordpressVersion {
				continue
			}
			switch {
			case n > bestCount:
				best, bestCount, tied = version, n, false
			case n == bestCount:
				tied = true
			}
		}
		if best != "" && !tied {
			picked[slug] = best
		}
	}
	return picked
}

var (
	wpIncludesMarker  = []byte("wp-includes")
	coreCSSDir        = []byte("css")
	coreBlocksDir     = []byte("blocks")
	coreJSDir         = []byte("js")
	emojiScript       = []byte("wp-emoji-release.min.js")
	generatorName     = []byte("generator")
	generatorContent  = []byte("WordPress ")
	feedGeneratorURLs = [][]byte{[]byte("https://wordpress.org/?v="), []byte("http://wordpress.org/?v=")}
)

// feedGeneratorVersion returns the version in the text of a feed's generator
// element, or nil.
func feedGeneratorVersion(text []byte) []byte {
	for _, prefix := range feedGeneratorURLs {
		if bytes.HasPrefix(text, prefix) {
			return versionNumber(text[len(prefix):])
		}
	}
	return nil
}

// extractWordPressVersionFrom stores the ver= value of core files that carry
// WordPress's own version, not the version of a library it ships.
func extractWordPressVersionFrom(val []byte, wordpressVersion *string) {
	for *wordpressVersion == "" {
		idx := bytes.Index(val, wpIncludesMarker)
		if idx < 0 {
			return
		}
		val = val[idx+len(wpIncludesMarker):]

		rest := val
		n := separatorLen(rest)
		if n == 0 {
			continue
		}
		rest = rest[n:]

		switch {
		case bytes.HasPrefix(rest, coreCSSDir):
			rest = rest[len(coreCSSDir):]
		case bytes.HasPrefix(rest, coreBlocksDir):
			rest = rest[len(coreBlocksDir):]
		case bytes.HasPrefix(rest, coreJSDir):
			rest = rest[len(coreJSDir):]
			if n = separatorLen(rest); n == 0 || !bytes.HasPrefix(rest[n:], emojiScript) {
				continue
			}
		default:
			continue
		}

		if separatorLen(rest) == 0 {
			continue
		}
		setWordPressVersion(wordpressVersion, assetVersion(rest))
	}
}

// setWordPressVersion stores version in wordpressVersion, unless it has no dot
// or a version is already stored.
func setWordPressVersion(wordpressVersion *string, version []byte) {
	if *wordpressVersion == "" && bytes.IndexByte(version, '.') >= 0 {
		*wordpressVersion = string(version)
	}
}

// dateLikeMajorVersion is the first number from which a version looks like a
// date (20251121, 250419, 2024.3) rather than a release.
const dateLikeMajorVersion = 100

// everyVersionMajor is the first number of 999999.0.0, which Wordfence uses for
// "every version".
const everyVersionMajor = 999999

// htmlVersionFits reports whether version, read from a page, can be the plugin's
// own: a date-like version only fits a plugin whose vulnerability entries are
// numbered that way too, with as many digits in the first number.
func htmlVersionFits(version string, vulns []*wordfence.Vulnerability) bool {
	digits := dateLikeDigits(version)
	if digits == 0 {
		return true
	}
	for _, v := range vulns {
		if dateLikeDigits(v.FromVersion) == digits || dateLikeDigits(v.ToVersion) == digits {
			return true
		}
	}
	return false
}

// dateLikeDigits returns the number of digits in the first number of version
// when that number is large enough for a date, or 0. Wordfence's "every
// version" placeholder gives 0.
func dateLikeDigits(version string) int {
	major, digits := 0, 0
	for digits < len(version) && version[digits] >= '0' && version[digits] <= '9' {
		if major < maxAssetMajorVersion {
			major = major*10 + int(version[digits]-'0')
		}
		digits++
	}
	if major < dateLikeMajorVersion || major == everyVersionMajor {
		return 0
	}
	return digits
}

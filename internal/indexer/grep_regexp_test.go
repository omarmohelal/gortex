//go:build !gortex_indexer_sharded || gortex_indexer_shard2

package indexer

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zzet/gortex/internal/graph"
	"github.com/zzet/gortex/internal/search/trigram"
)

func TestExtractRegexLiterals(t *testing.T) {
	cases := []struct {
		name    string
		pattern string
		want    []string
	}{
		{"plain literal", "helper", []string{"helper"}},
		{"literal then class", `helper\(`, []string{"helper("}},
		{"concat with class in middle", `func [A-Z]\w+`, []string{"func "}},
		{"short literal dropped", "ab", nil},
		{"alternation drops both", "foo|bar", nil},
		{"star is not mandatory", "x*helper", []string{"helper"}},
		{"plus keeps literal", "(abc)+", []string{"abc"}},
		{"invalid regex yields none", "[unclosed", nil},
		{"anchored literal", "^validateToken$", []string{"validateToken"}},
		{"case-folded literal dropped", "(?i)hello", nil},
		{"case-sensitive part kept", "func (?i)hello", []string{"func "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := extractRegexLiterals(tc.pattern)
			sort.Strings(got)
			want := append([]string(nil), tc.want...)
			sort.Strings(want)
			assert.Equal(t, want, got)
		})
	}
}

func TestGrepRegexp(t *testing.T) {
	dir := setupTestDir(t)
	g := graph.New()
	idx := newTestIndexer(g)
	_, err := idx.Index(dir)
	require.NoError(t, err)

	t.Run("matches a regex use site", func(t *testing.T) {
		hits, rerr := idx.GrepRegexp(t.Context(), `helper\(\)`, "", 0)
		require.NoError(t, rerr)
		require.NotEmpty(t, hits, "helper() should be found by regex")
		found := false
		for _, h := range hits {
			if h.Path == "main.go" {
				found = true
			}
		}
		assert.True(t, found, "regex match should be located in main.go")
	})

	t.Run("character-class regex", func(t *testing.T) {
		hits, rerr := idx.GrepRegexp(t.Context(), `func [a-z]+\(\)`, "", 0)
		require.NoError(t, rerr)
		assert.NotEmpty(t, hits, "func helper() should match the lowercase-name regex")
	})

	t.Run("path prefix scopes the search", func(t *testing.T) {
		hits, rerr := idx.GrepRegexp(t.Context(), `package \w+`, "pkg/", 0)
		require.NoError(t, rerr)
		for _, h := range hits {
			assert.Truef(t, len(h.Path) >= 4 && h.Path[:4] == "pkg/",
				"path-prefixed result %q must be under pkg/", h.Path)
		}
	})

	t.Run("invalid regex returns an error", func(t *testing.T) {
		_, rerr := idx.GrepRegexp(t.Context(), "[unclosed", "", 0)
		require.Error(t, rerr)
	})

	t.Run("empty pattern yields nothing", func(t *testing.T) {
		hits, rerr := idx.GrepRegexp(t.Context(), "", "", 0)
		require.NoError(t, rerr)
		assert.Empty(t, hits)
	})

	t.Run("limit caps results", func(t *testing.T) {
		hits, rerr := idx.GrepRegexp(t.Context(), `.`, "", 3)
		require.NoError(t, rerr)
		assert.LessOrEqual(t, len(hits), 3)
	})
}

func TestExtractRegexLiteralsKeepsCaseInsensitiveMatches(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("say hello there\n"), 0o600))
	searcher := trigram.Build(dir, []string{"a.txt"})

	for _, pattern := range []string{"hello", "(?i)hello", "(?i)HELLO"} {
		hits := searcher.GrepRegexp(regexp.MustCompile(pattern), extractRegexLiterals(pattern), "", 0)
		assert.Len(t, hits, 1, pattern)
	}
}

package skill_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/scottlz0310/mcp-docker/v2/internal/skill"
)

var geminiSkillPathRe = regexp.MustCompile(`\.gemini[/\\][a-zA-Z0-9_\-\/\\]*skills[/\\]?`)

// extractGeminiSkillPaths はバイナリデータ内の .gemini/.../skills 探索パス候補を
// すべて抽出し、スラッシュ区切りへ正規化した重複なし一覧を返す。
func extractGeminiSkillPaths(data []byte) []string {
	matches := geminiSkillPathRe.FindAllString(string(data), -1)
	seen := make(map[string]struct{}, len(matches))
	paths := make([]string, 0, len(matches))
	for _, raw := range matches {
		normalized := strings.Trim(strings.TrimPrefix(filepath.ToSlash(raw), "/"), "/")
		key := strings.ToLower(normalized)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		paths = append(paths, normalized)
	}
	return paths
}

func containsSkillPath(candidates []string, expected string) bool {
	return slices.ContainsFunc(candidates, func(candidate string) bool {
		return strings.EqualFold(candidate, expected)
	})
}

func TestExtractGeminiSkillPaths(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		want     []string
		expected string
		wantHit  bool
	}{
		{
			name:     "multiple paths with .gemini/skills appearing before .gemini/config/skills",
			input:    "prefix .gemini/skills middle .gemini/config/skills/ suffix .gemini/skills",
			want:     []string{".gemini/skills", ".gemini/config/skills"},
			expected: ".gemini/config/skills",
			wantHit:  true,
		},
		{
			name:     "backslash separator normalized",
			input:    `path=.gemini\config\skills\`,
			want:     []string{".gemini/config/skills"},
			expected: ".gemini/config/skills",
			wantHit:  true,
		},
		{
			name:     "expected path missing",
			input:    "only .gemini/skills here",
			want:     []string{".gemini/skills"},
			expected: ".gemini/config/skills",
			wantHit:  false,
		},
		{
			name:     "no match",
			input:    "unrelated binary content",
			want:     []string{},
			expected: ".gemini/config/skills",
			wantHit:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := extractGeminiSkillPaths([]byte(tc.input))
			if !slices.Equal(got, tc.want) {
				t.Errorf("extractGeminiSkillPaths() = %v, want %v", got, tc.want)
			}
			if hit := containsSkillPath(got, tc.expected); hit != tc.wantHit {
				t.Errorf("containsSkillPath(%v, %q) = %v, want %v", got, tc.expected, hit, tc.wantHit)
			}
		})
	}
}

// TestAntigravityBinarySkillPathMatch は、実 agy バイナリ内の埋め込み探索パス定数を
// 静的解析（バイナリ走査）し、Mcp-Docker の clientLayouts の定義が含まれているかを検証する。
// agy プロセスを起動しないため、CI 上の無認証 runner でも高速かつ安全に仕様乖離を検知できる。
func TestAntigravityBinarySkillPathMatch(t *testing.T) {
	agyPath, err := exec.LookPath("agy")
	if err != nil {
		t.Skip("agy CLI not found in PATH")
	}

	data, err := os.ReadFile(agyPath)
	if err != nil {
		t.Fatalf("failed to read agy binary at %s: %v", agyPath, err)
	}

	candidates := extractGeminiSkillPaths(data)
	if len(candidates) == 0 {
		t.Fatalf("no skill discovery path found in agy binary at %s", agyPath)
	}

	// Mcp-Docker 側の Antigravity クライアント定義を取得
	dummyHome := filepath.Join("dummy", "home")
	clients := skill.Clients(dummyHome)
	var agyClient *skill.Client
	for _, c := range clients {
		if c.Name == "antigravity" {
			agyClient = &c
			break
		}
	}
	if agyClient == nil {
		t.Fatal("antigravity client definition not found in Mcp-Docker")
	}

	// Mcp-Docker の定義パス（dummy/home/.gemini/config/skills）から相対部分を抽出
	rel, err := filepath.Rel(dummyHome, agyClient.Dir)
	if err != nil {
		t.Fatalf("filepath.Rel failed: %v", err)
	}
	expected := filepath.ToSlash(rel)

	if !containsSkillPath(candidates, expected) {
		t.Fatalf("Antigravity CLI binary discovery path mismatch: agy candidates %v do not contain Mcp-Docker path %q", candidates, expected)
	}
}

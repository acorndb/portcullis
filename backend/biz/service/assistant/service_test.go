package assistant

import (
	"testing"

	assistantmodel "github.com/acorndb/portcullis/backend/internal/models/assistant"
)

func TestClassifyCapability(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		hint        string
		hasInputSQL bool
		want        assistantmodel.Capability
	}{
		{name: "input sql forces optimize", content: "看下", hint: "sql_generate", hasInputSQL: true, want: assistantmodel.CapabilitySQLOptimize},
		{name: "explicit hint wins", content: "你好", hint: "sql_generate", want: assistantmodel.CapabilitySQLGenerate},
		{name: "out of scope hint", content: "写诗", hint: "out_of_scope", want: assistantmodel.CapabilityOutOfScope},
		{name: "optimize keywords", content: "这条 SQL 很慢，帮我优化", want: assistantmodel.CapabilitySQLOptimize},
		{name: "generate keywords", content: "帮我生成一条 update 语句", want: assistantmodel.CapabilitySQLGenerate},
		{name: "default help", content: "你们平台怎么提单", want: assistantmodel.CapabilityPlatformHelp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classifyCapability(tt.content, tt.hint, tt.hasInputSQL); got != tt.want {
				t.Fatalf("classifyCapability() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadOnlySQL(t *testing.T) {
	tests := []struct {
		sql  string
		want bool
	}{
		{sql: "SELECT * FROM t", want: true},
		{sql: "  -- comment\nWITH x AS (SELECT 1) SELECT * FROM x", want: true},
		{sql: "/* lead */ SHOW TABLES", want: true},
		{sql: "UPDATE t SET a = 1", want: false},
		{sql: "ALTER TABLE t ADD COLUMN c int", want: false},
	}
	for _, tt := range tests {
		if got := isReadOnlySQL(tt.sql); got != tt.want {
			t.Fatalf("isReadOnlySQL(%q) = %v, want %v", tt.sql, got, tt.want)
		}
	}
}

func TestFirstKeyword(t *testing.T) {
	tests := map[string]string{
		"SELECT 1":                           "select",
		"  -- note\n UPDATE t SET a = 1":     "update",
		"/* c */ DELETE FROM t WHERE id = 1": "delete",
		"":                                   "",
	}
	for input, want := range tests {
		if got := firstKeyword(input); got != want {
			t.Fatalf("firstKeyword(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseSynthesize(t *testing.T) {
	t.Run("json object", func(t *testing.T) {
		out := parseSynthesize(`{"assistant_reply":"ok","sql":"SELECT 1","needs_clarify":false}`)
		if out.AssistantReply != "ok" || out.SQL != "SELECT 1" || out.NeedsClarify {
			t.Fatalf("unexpected output: %+v", out)
		}
	})
	t.Run("fenced json", func(t *testing.T) {
		out := parseSynthesize("```json\n{\"assistant_reply\":\"ok\",\"sql\":\"SELECT 1\"}\n```")
		if out.AssistantReply != "ok" || out.SQL != "SELECT 1" {
			t.Fatalf("unexpected output: %+v", out)
		}
	})
	t.Run("plain markdown", func(t *testing.T) {
		out := parseSynthesize("## 帮助\n这是说明")
		if out.AssistantReply != "## 帮助\n这是说明" {
			t.Fatalf("unexpected output: %+v", out)
		}
	})
}

func TestTitleHelpers(t *testing.T) {
	if !isDefaultTitle("新对话") || !isDefaultTitle("New chat") || isDefaultTitle("排查慢查询") {
		t.Fatal("isDefaultTitle mismatch")
	}
	if got := truncateRunes("abcdef", 3); got != "abc" {
		t.Fatalf("truncateRunes = %q", got)
	}
	if got := defaultTitle("en-US"); got != defaultTitleEN {
		t.Fatalf("defaultTitle(en) = %q", got)
	}
	if got := defaultTitle("zh-CN"); got != defaultTitleZH {
		t.Fatalf("defaultTitle(zh) = %q", got)
	}
}

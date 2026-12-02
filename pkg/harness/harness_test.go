package harness

import (
	"reflect"
	"testing"
)

func TestCleanName(t *testing.T) {
	tests := map[string]string{
		"**Claude Code**":        "Claude Code",
		" **Aider** ":            "Aider",
		"No markers":             "No markers",
		"**With trailing** text": "With trailing",
		"":                       "",
	}
	for in, want := range tests {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsAlignmentRow(t *testing.T) {
	yes := []string{
		"| :--- | :--- | :--- |",
		"|---|---|",
		"| :--- |",
	}
	no := []string{
		"| Tool Name | Company |",
		"| **Aider** | x |",
	}
	for _, s := range yes {
		if !isAlignmentRow(s) {
			t.Errorf("isAlignmentRow(%q) = false, want true", s)
		}
	}
	for _, s := range no {
		if isAlignmentRow(s) {
			t.Errorf("isAlignmentRow(%q) = true, want false", s)
		}
	}
}

func TestSplitRowRespectsBackticks(t *testing.T) {
	got := splitRow("| **X** | y | `a | b` | last |")
	want := []string{" **X** ", " y ", " `a | b` ", " last "}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("splitRow pipes inside backticks should not split:\n got %q\nwant %q", got, want)
	}
}

func TestParseDirectoryFilters(t *testing.T) {
	md := `# Header

Some prose.

| Tool Name | Company | Category | OS | Executable / CLI Command | Use | URL |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Claude Code** | Anthropic | Agentic CLI | Any | ` + "`claude`" + ` | thing | x |
| **Gemini CLI** | Google | Agentic CLI | Any | ` + "`gemini`" + ` | thing | x |
| **OpenHands** | AAI | Headless Harness | Any | ` + "`openhands` *(or Docker)*" + ` | thing | x |
| **Claude Desktop** | Anthropic | AI Harness | Any | ` + "`Claude` *(App Executable)*" + ` | thing | x |
| **ADK** | Google | Agentic Framework | Any | *N/A (Library)* | library | x |
| **Cursor** | Anysphere | Agentic IDE | Any | ` + "`cursor`" + ` | IDE | x |
| **Cursor Agent** | Anysphere | Agentic CLI | Any | ` + "`cursor-agent`" + ` | CLI | x |
| **Devika** | Stition | Headless Harness | Any | ` + "`python devika.py`" + ` | script | x |
| **Dify** | LangGenius | Orchestrator | Any | ` + "`docker-compose`" + ` | orch | x |
| **Old CLI** | Gone Inc. | Retired CLI | Any | ` + "`oldcli`" + ` | discontinued | x |
`

	got := parseDirectory(md)
	wantNames := []string{"Claude Code", "Gemini CLI", "OpenHands", "Claude Desktop", "Cursor", "Cursor Agent"}
	if len(got) != len(wantNames) {
		t.Fatalf("got %d tools, want %d: %+v", len(got), len(wantNames), got)
	}
	for i, t0 := range got {
		if t0.Name != wantNames[i] {
			t.Errorf("got[%d].Name = %q, want %q", i, t0.Name, wantNames[i])
		}
	}
	// Agentic IDEs are now included (Cursor passes the filter). Only
	// Frameworks / Orchestrators / library rows and retired CLIs are dropped.
	for _, t0 := range got {
		if t0.Category == "Agentic Framework" || t0.Category == "Orchestrator" || t0.Category == retiredCategory {
			t.Errorf("framework/orchestrator/retired row should not appear: %+v", t0)
		}
	}
	// The retired row surfaces only through parseRetired, with its command
	// intact so callers can match stale config entries by name.
	retired := parseRetired(md)
	if len(retired) != 1 || retired[0].Name != "Old CLI" || retired[0].Command != "oldcli" {
		t.Errorf("parseRetired = %+v, want exactly [{Old CLI Retired CLI oldcli}]", retired)
	}
	// Command extraction survived annotations.
	for _, t0 := range got {
		if t0.Name == "OpenHands" && t0.Command != "openhands" {
			t.Errorf("OpenHands command = %q, want %q", t0.Command, "openhands")
		}
		if t0.Name == "Claude Desktop" && t0.Command != "Claude" {
			t.Errorf("Claude Desktop command = %q, want %q", t0.Command, "Claude")
		}
	}
}

func TestKnownToolsEmbeddedMarkdown(t *testing.T) {
	tools := KnownTools()
	if len(tools) == 0 {
		t.Fatal("embedded tools-directory.md produced zero tools — embed or parser broken")
	}

	// Which specific tools are listed is a curatorial decision — tools-
	// directory.md is user-editable. Don't assert individual names here;
	// the smoke checks below cover the structural invariants.

	// Must NOT include Framework / Orchestrator / Cloud categories.
	// Agentic IDEs (Cursor, Windsurf) ARE now eligible — they launch inside
	// a terminal in a folder, which fits the menu contract.
	forbiddenCategories := map[string]bool{
		"Agentic Framework":        true,
		"Orchestrator":             true,
		"Orchestrator / Platform":  true,
		"Framework / Orchestrator": true,
		"Harness Builder":          true,
		"Harness / Orchestrator":   true,
		retiredCategory:            true,
	}
	for _, t0 := range tools {
		if forbiddenCategories[t0.Category] {
			t.Errorf("forbidden category leaked through filter: %+v", t0)
		}
	}

	// Commands must match the strict identifier shape.
	for _, t0 := range tools {
		if !cmdTokenRE.MatchString(t0.Command) {
			t.Errorf("tool %q has non-identifier command %q", t0.Name, t0.Command)
		}
	}
}

func TestRetiredToolsEmbeddedMarkdown(t *testing.T) {
	// Retired rows must never overlap with the auto-detected set: a name in
	// both lists would be appended by Sync and pruned by Sync at once.
	known := make(map[string]bool)
	for _, t0 := range KnownTools() {
		known[t0.Name] = true
	}
	for _, t0 := range RetiredTools() {
		if t0.Category != retiredCategory {
			t.Errorf("RetiredTools returned non-retired row: %+v", t0)
		}
		if t0.Name == "" || !cmdTokenRE.MatchString(t0.Command) {
			t.Errorf("retired row needs a name and identifier command: %+v", t0)
		}
		if known[t0.Name] {
			t.Errorf("%q is both known and retired — pick one category", t0.Name)
		}
	}
}

// TestHarnessAllowlist: a remote window runs only a catalog command (#243).
func TestHarnessAllowlist(t *testing.T) {
	for _, tc := range []struct {
		command string
		args    []string
		ok      bool
	}{
		{"claude", nil, true},
		{"/home/me/.local/bin/claude", nil, true},
		{"/usr/local/bin/codex", nil, true},
		{"cursor-agent", nil, true},
		{"/bin/sh", nil, false},
		{"sh", nil, false},
		{"claude", []string{"--dangerously-skip-permissions"}, false},
		{"claude", []string{""}, false},
		{"relative/claude", nil, false},
		{"/home/me/../../bin/claude", nil, false},
		{"/home/me/claude/", nil, false},
		{`C:\bin\claude.exe`, nil, false},
		{"claude\nrm -rf ~", nil, false},
		{"claude\r", nil, false},
		{"claude; id", nil, false},
		{"$(id)", nil, false},
		{"gemini", nil, false}, // retired
		{"", nil, false},
	} {
		got, ok := RemoteCommand(tc.command, tc.args)
		if ok != tc.ok || (ok && got != tc.command) {
			t.Errorf("RemoteCommand(%q, %q) = %q, %v; want ok=%v", tc.command, tc.args, got, ok, tc.ok)
		}
	}
}

func TestConfigDirVarColumn(t *testing.T) {
	md := `| Tool Name | Company | Category | OS | Executable / CLI Command | Use | URL | Well-known locations | Config folder variable |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **A** | x | Agentic CLI | Any | ` + "`a`" + ` | u | x | _N/A_ | ` + "`A_HOME`" + ` |
| **B** | x | Agentic CLI | Any | ` + "`b`" + ` | u | x | _N/A_ | _N/A_ |
| **C** | x | Agentic CLI | Any | ` + "`c`" + ` | u | x | _N/A_ | ` + "`lower_case`" + ` |
| **D** | x | Agentic CLI | Any | ` + "`d`" + ` | u | x | _N/A_ | ` + "`ONE` `TWO`" + ` |
| **E** | x | Agentic CLI | Any | ` + "`e`" + ` | u | x | _N/A_ | ` + "`X=1; rm -rf /`" + ` |
| **F** | x | Agentic CLI | Any | ` + "`f`" + ` | u | x |
`
	want := map[string]string{"A": "A_HOME", "B": "", "C": "", "D": "", "E": "", "F": ""}
	got := parseDirectory(md)
	if len(got) != len(want) {
		t.Fatalf("got %d tools, want %d", len(got), len(want))
	}
	for _, tool := range got {
		if tool.ConfigDirVar != want[tool.Name] {
			t.Errorf("%s: ConfigDirVar = %q, want %q", tool.Name, tool.ConfigDirVar, want[tool.Name])
		}
	}
}

func TestEmbeddedConfigDirVars(t *testing.T) {
	// The four variables confirmed in the vendors' documentation (#520).
	want := map[string]string{"claude": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME", "copilot": "COPILOT_HOME", "vibe": "VIBE_HOME"}
	got := map[string]string{}
	for _, tool := range ProfileTools() {
		got[tool.Command] = tool.ConfigDirVar
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ProfileTools = %v, want %v", got, want)
	}
}

func TestToolForCommand(t *testing.T) {
	cases := map[string]string{
		"claude":                      "claude",
		"/Users/me/.local/bin/claude": "claude",
		`C:\Users\me\AppData\Roaming\npm\codex.cmd`: "codex",
		`C:\Tools\Claude.EXE`:                       "claude",
		"cursor-agent":                              "agent",
		"/usr/bin/":                                 "",
		"not-a-harness":                             "",
		"":                                          "",
	}
	for in, want := range cases {
		tool, ok := ToolForCommand(in)
		if got := tool.Command; ok != (want != "") || got != want {
			t.Errorf("ToolForCommand(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestProfileTool(t *testing.T) {
	if tool, ok := ProfileTool("claude"); !ok || tool.ConfigDirVar != "CLAUDE_CONFIG_DIR" {
		t.Errorf("ProfileTool(claude) = %+v, %v", tool, ok)
	}
	for _, key := range []string{"aider", "Claude", "CLAUDE_CONFIG_DIR", "", "gemini"} {
		if _, ok := ProfileTool(key); ok {
			t.Errorf("ProfileTool(%q) accepted a key without a profile", key)
		}
	}
}

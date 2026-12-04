package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/castrowithcee/qatlas-host/internal/helptopics"
)

func TestAgentGuidePrintsTheSkillOfThisVersion(t *testing.T) {
	code, out, stderr := run(t, "agent-guide")
	if code != 0 || stderr != "" {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if !strings.HasPrefix(out, "---\nname: qhost\ndescription: ") {
		t.Fatalf("no skill frontmatter: %.80q", out)
	}
	if !strings.Contains(out, "qhost "+version) || strings.Contains(out, "{{") {
		t.Fatal("the guide does not carry the version or has an unreplaced token")
	}
}

var (
	codeSpan   = regexp.MustCompile("`([^`\n]+)`")
	codeFence  = regexp.MustCompile("(?s)```\n(.*?)```")
	flagInText = regexp.MustCompile(`^--[a-z][a-z-]*`)
)

// guideCommands returns every command line, and every lone flag, the guide names in a code span or block.
func guideCommands(text string) (lines, flags []string) {
	var spans []string
	for _, m := range codeFence.FindAllStringSubmatch(text, -1) {
		spans = append(spans, strings.Split(m[1], "\n")...)
	}
	text = codeFence.ReplaceAllString(text, "")
	for _, m := range codeSpan.FindAllStringSubmatch(text, -1) {
		spans = append(spans, m[1])
	}
	for _, s := range spans {
		s = strings.TrimPrefix(strings.TrimSpace(s), "sudo ")
		switch {
		case strings.HasPrefix(s, "qhost "):
			lines = append(lines, s)
		case flagInText.MatchString(s):
			flags = append(flags, strings.Fields(s)[0])
		}
	}
	return lines, flags
}

// lineProblems walks the words of one command line down the tree and returns what does not exist.
func lineProblems(root *cobra.Command, line string) (problems []string) {
	cur := root
	rest := false // the words left are arguments, flags and placeholders
	for _, w := range strings.Fields(line)[1:] {
		switch {
		case w == "--help" || w == "-h":
			rest = true // the help flag is added when the command runs
		case w == "help" && cur == root:
			// Help and its topics are commands the kit adds when the tree runs.
			rest = true
			if topic := strings.Fields(line); len(topic) > 2 && !strings.ContainsAny(topic[2][:1], "<[") {
				if t, _, _ := root.Find(topic[2:3]); t == nil || t == root {
					problems = append(problems, topic[2]+" is no help topic")
				}
			}
		case strings.HasPrefix(w, "--"):
			rest = true
			name := strings.SplitN(strings.TrimPrefix(w, "--"), "=", 2)[0]
			if cur.Flag(name) == nil {
				problems = append(problems, "flag --"+name+" does not exist on "+cur.CommandPath())
			}
		case rest, !cur.HasSubCommands(), strings.ContainsAny(w[:1], "<[|"):
			rest = true
		default:
			next, _, _ := cur.Find([]string{w})
			if next == nil || next == cur {
				return append(problems, w+" is no command below "+cur.CommandPath())
			}
			cur = next
		}
	}
	return problems
}

func TestAgentGuideNamesOnlyCommandsAndFlagsThatExist(t *testing.T) {
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	lines, flags := guideCommands(guideText(t))
	if len(lines) < 10 || len(flags) == 0 {
		t.Fatalf("the parser found %d command lines and %d flags", len(lines), len(flags))
	}
	for _, l := range lines {
		for _, p := range lineProblems(root, l) {
			t.Errorf("%q: %s", l, p)
		}
	}
	all := map[string]bool{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		c.Flags().VisitAll(func(f *pflag.Flag) { all[f.Name] = true })
		c.InheritedFlags().VisitAll(func(f *pflag.Flag) { all[f.Name] = true })
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(root)
	all["help"] = true
	for _, f := range flags {
		if !all[strings.TrimPrefix(f, "--")] {
			t.Errorf("flag %s is in no command", f)
		}
	}
}

func TestAgentGuideCheckCatchesAMissingCommandAndFlag(t *testing.T) {
	root, _, _, err := newRoot()
	if err != nil {
		t.Fatal(err)
	}
	lines, _ := guideCommands("`qhost stack frobnicate <x>` and `qhost stack list --nope`\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %v", lines)
	}
	for _, l := range lines {
		if len(lineProblems(root, l)) == 0 {
			t.Errorf("%q passed the check", l)
		}
	}
}

func guideText(t *testing.T) string {
	t.Helper()
	_, out, _ := run(t, "agent-guide")
	return out
}

func TestAgentGuideWriteCreatesTheFileAndNeverReplacesItUnasked(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := run(t, "agent-guide", "--write", dir); code != 0 || stderr != "" {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	path := filepath.Join(dir, "qhost", "SKILL.md")
	got, err := os.ReadFile(path)
	if err != nil || string(got) != guideText(t) {
		t.Fatalf("file: %v, equal %v", err, string(got) == guideText(t))
	}
	if err := os.WriteFile(path, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, "agent-guide", "--write", dir)
	if code == 0 || !strings.Contains(stderr, "already exists") || !strings.Contains(stderr, "--overwrite") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if got, _ := os.ReadFile(path); string(got) != "mine" {
		t.Fatalf("the file was replaced: %q", got)
	}
	if code, _, stderr := run(t, "agent-guide", "--write", dir, "--overwrite"); code != 0 {
		t.Fatalf("overwrite: code %d, stderr %q", code, stderr)
	}
	if got, _ := os.ReadFile(path); string(got) != guideText(t) {
		t.Fatal("--overwrite did not replace the file")
	}
}

func TestAgentGuideWriteFollowsNoLink(t *testing.T) {
	base := t.TempDir()
	elsewhere := t.TempDir()
	target := filepath.Join(elsewhere, "victim")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A link as the file, with and without --overwrite.
	if err := os.Mkdir(filepath.Join(base, "qhost"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(base, "qhost", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	for _, extra := range [][]string{nil, {"--overwrite"}} {
		if code, _, _ := run(t, append([]string{"agent-guide", "--write", base}, extra...)...); code == 0 {
			t.Fatalf("a link as the file was accepted with %v", extra)
		}
	}
	// A link as the folder qhost.
	base2 := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(base2, "qhost")); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, "agent-guide", "--write", base2); code == 0 {
		t.Fatal("a link as the folder qhost was accepted")
	}
	// A link as the target folder.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, "agent-guide", "--write", link); code == 0 {
		t.Fatal("a link as the target folder was accepted")
	}
	if got, _ := os.ReadFile(target); string(got) != "keep" {
		t.Fatalf("a file behind a link was written: %q", got)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 1 {
		t.Fatalf("something was created behind a link: %v", entries)
	}
}

func TestAgentGuideWriteNeedsAnExistingFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	if code, _, _ := run(t, "agent-guide", "--write", missing); code == 0 {
		t.Fatal("a missing folder was accepted")
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("the missing folder was created")
	}
}

const guideMaxLines = 100

func TestAgentGuideStaysShortAndMapsOnlyExistingTopics(t *testing.T) {
	text := guideText(t)
	if tooLong(text) {
		t.Errorf("the guide has more than %d lines: move module details into a help topic", guideMaxLines)
	}
	_, mapText, ok := strings.Cut(text, "## Map of the modules\n")
	if !ok {
		t.Fatal("the guide has no section \"Map of the modules\"")
	}
	mapText, _, _ = strings.Cut(mapText, "\n## ")
	known := map[string]bool{}
	for _, topic := range helptopics.All() {
		known[topic.Name] = true
	}
	topics := regexp.MustCompile("`qhost help ([a-z][a-z0-9-]*)`").FindAllStringSubmatch(mapText, -1)
	if len(topics) == 0 {
		t.Fatal("the map names no help topic")
	}
	for _, m := range topics {
		if !known[m[1]] {
			t.Errorf("the map names the help topic %q, which does not exist", m[1])
		}
	}
}

func TestAgentGuideLimitCatchesALongText(t *testing.T) {
	if tooLong(strings.Repeat("line\n", guideMaxLines)) || !tooLong(strings.Repeat("line\n", guideMaxLines+1)) {
		t.Fatal("the limit does not sit at the maximum")
	}
}

func tooLong(text string) bool { return strings.Count(text, "\n") > guideMaxLines }

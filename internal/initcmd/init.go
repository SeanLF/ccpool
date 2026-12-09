package initcmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/SeanLF/ccpool/internal/configcmd"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/statusline"
	"github.com/SeanLF/ccpool/internal/store"
)

var warnEvents = []string{"UserPromptSubmit", "PostToolUse"}

var launcherOverride string

func launcher() string {
	if launcherOverride != "" {
		return launcherOverride
	}
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return "ccpool"
}

func statuslineCmd() string { return launcher() + " statusline" }
func warnCmd() string       { return launcher() + " warn" }

const skillName = "checking-usage"

var skillContent []byte

func SetSkill(content []byte) { skillContent = content }

func skillDir() string {
	if v, ok := os.LookupEnv("CCPOOL_SKILLS_DIR"); ok && v != "" {
		return expandPath(v)
	}
	return expandPath("~/.claude/skills")
}

func skillFile() string { return filepath.Join(skillDir(), skillName, "SKILL.md") }

func settingsPath() string {
	v, ok := os.LookupEnv("CCPOOL_SETTINGS")
	if !ok || v == "" {
		v = "~/.claude/settings.json"
	}
	return expandPath(v)
}

func expandPath(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := paths.UserHome(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	if !filepath.IsAbs(p) {
		if wd, err := os.Getwd(); err == nil {
			p = filepath.Join(wd, p)
		}
	}
	return filepath.Clean(p)
}

var (
	warnBoundary       = regexp.MustCompile(`\bwarn\b`)
	statuslineBoundary = regexp.MustCompile(`\bstatusline\b`)
)

func ccpoolCmd(cmd any, boundary *regexp.Regexp) bool {
	s, ok := cmd.(string)
	return ok && strings.Contains(s, "ccpool") && boundary.MatchString(s)
}

func warnWired(settings *omap, event string) bool {
	groups, ok := dig(settings, "hooks", event).([]any)
	if !ok {
		return false
	}
	for _, g := range groups {
		gm, ok := g.(*omap)
		if !ok {
			continue
		}
		hooks, ok := gm.get("hooks")
		if !ok {
			continue
		}
		arr, ok := hooks.([]any)
		if !ok {
			continue
		}
		for _, h := range arr {
			hm, ok := h.(*omap)
			if !ok {
				continue
			}
			if c, ok := hm.get("command"); ok && ccpoolCmd(c, warnBoundary) {
				return true
			}
		}
	}
	return false
}

type slState int

const (
	slAbsent slState = iota
	slOurs
	slForeign
)

func statuslineState(settings *omap) slState {
	slv, ok := settings.get("statusLine")
	if !ok {
		return slAbsent
	}
	sl, ok := slv.(*omap)
	if !ok {
		return slAbsent
	}
	cmd, ok := sl.get("command")
	if !ok {
		return slAbsent
	}
	if _, isStr := cmd.(string); !isStr {
		return slAbsent
	}
	if ccpoolCmd(cmd, statuslineBoundary) {
		return slOurs
	}
	return slForeign
}

func ccstatuslineHost(settings *omap) bool {
	cmd, _ := dig(settings, "statusLine", "command").(string)
	return strings.Contains(cmd, "ccstatusline")
}

type plan struct {
	statusline         slState
	statuslineExisting string
	composeHost        bool
	addStatusline      bool
	conflict           bool
	hooksPresent       map[string]bool
	addHooks           []string
	skillAbsent        bool
	config             configcmd.Plan
}

func makePlan(settings *omap, replaceStatusline bool, skillAbsent bool) plan {
	sl := statuslineState(settings)
	present := make(map[string]bool, len(warnEvents))
	var addHooks []string
	for _, e := range warnEvents {
		p := warnWired(settings, e)
		present[e] = p
		if !p {
			addHooks = append(addHooks, e)
		}
	}
	compose := sl == slForeign && ccstatuslineHost(settings)
	pl := plan{
		statusline:    sl,
		composeHost:   compose,
		addStatusline: sl == slAbsent || (sl == slForeign && replaceStatusline && !compose),
		conflict:      sl == slForeign && !replaceStatusline,
		hooksPresent:  present,
		addHooks:      addHooks,
		skillAbsent:   skillAbsent,
	}
	if sl == slForeign {
		pl.statuslineExisting, _ = dig(settings, "statusLine", "command").(string)
	}
	return pl
}

func (pl plan) settingsChanges() bool { return pl.addStatusline || len(pl.addHooks) > 0 }

func (pl plan) changes() bool { return pl.settingsChanges() || pl.skillAbsent || pl.config.Changed }

func printUnfinished(pl plan, failed []string) {
	fmt.Println("Not finished: " + strings.Join(failed, " and ") + " failed (see the error above).")
	retry := "`ccpool init --apply`"
	if pl.conflict && !pl.composeHost {
		retry = "`ccpool init --apply` (add --replace-statusline to take over the statusLine)"
	}
	fix := "Fix it"
	if len(failed) > 1 {
		fix = "Fix them"
	}
	fmt.Println(fix + " and run " + retry + " again.")
}

func settingsNote(pl plan) string {
	switch {
	case pl.composeHost && !pl.settingsChanges():
		return "settings.json is already fine -- just add the widget above and ccpool renders in your line."
	case pl.conflict && !pl.composeHost:
		return "The statusLine points at a non-ccpool command, so ccpool can't capture rate_limits.\n" +
			"Run `ccpool init --apply --replace-statusline` to take it over (your current one is\n" +
			"backed up first)."
	}
	return ""
}

func applyPlan(settings *omap, pl plan) {
	if pl.addStatusline {
		sl := &omap{}
		sl.set("type", "command")
		sl.set("command", statuslineCmd())
		sl.set("refreshInterval", json.Number("10"))
		settings.set("statusLine", sl)
	}
	if len(pl.addHooks) == 0 {
		return
	}
	hooks := settings.getOrCreateObject("hooks")
	for _, event := range pl.addHooks {
		group := &omap{}
		hook := &omap{}
		hook.set("type", "command")
		hook.set("command", warnCmd())
		group.set("hooks", []any{hook})

		arr, _ := hooks.get(event)
		list, _ := arr.([]any)
		hooks.set(event, append(list, group))
	}
}

func realTarget(settings string) string {
	if _, err := os.Stat(settings); err != nil {
		return settings
	}
	if resolved, err := filepath.EvalSymlinks(settings); err == nil {
		return resolved
	}
	return settings
}

func danglingSymlink(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return false
	}
	_, err = os.Stat(path)
	return err != nil
}

func loadSettings(path string) (settings *omap, unreadable bool) {
	if _, err := os.Stat(path); err != nil {
		return nil, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, true
	}
	v, err := decodeOrdered(b)
	if err != nil {
		return nil, true
	}
	o, ok := v.(*omap)
	if !ok {
		return nil, true
	}
	return o, false
}

func backupSettings(path string, now int64) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", nil
	}
	bak := fmt.Sprintf("%s.bak.%d", path, now)
	if _, err := os.Stat(bak); err == nil {
		bak = fmt.Sprintf("%s.%d", bak, os.Getpid())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(bak, b, 0o644); err != nil {
		return "", err
	}
	return bak, nil
}

func atomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeSettings(path string, settings *omap) error {
	return atomicWrite(path, []byte(prettyGenerate(settings)+"\n"))
}

func installSkill() error {
	if len(skillContent) == 0 {
		return nil
	}
	path := skillFile()
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return atomicWrite(path, skillContent)
}

func which(cmd string) bool {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		full := filepath.Join(dir, cmd)
		if fi, err := os.Stat(full); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

func ccusageLine() string {
	spec, ok := os.LookupEnv("CCPOOL_CCUSAGE_CMD")
	if !ok {
		spec = "npx -y ccusage@20"
	}
	first := ""
	if fields := strings.Fields(spec); len(fields) > 0 {
		first = fields[0]
	}
	if which(first) {
		return "ccusage: `" + first + "` found -> the $ value self-calibrates from a few days of usage history."
	}
	return "ccusage: `" + first + "` NOT found -> ccpool still works, but the $ readout stays blank until it's installed."
}

func mark(sym, label, val string, note string) string {
	s := "  " + sym + " " + ljust(label, 22) + " " + val
	if note != "" {
		s += "\n      " + note
	}
	return s
}

func ljust(s string, n int) string {
	if len(s) < n {
		return s + strings.Repeat(" ", n-len(s))
	}
	return s
}

func renderHeader(settings, target, config string) string {
	hdr := "ccpool init -- wiring plan for " + settings
	if target != settings {
		hdr += "\n  real target: " + target + " (via symlink)"
	}
	if config != "" {
		hdr += "\n  and your ccpool settings in " + config
	}
	return hdr
}

func renderPlan(pl plan) string {
	var lines []string
	switch pl.statusline {
	case slAbsent:
		lines = append(lines, mark("+", "statusLine", statuslineCmd(), "captures rate_limits + renders the pool line"))
	case slOurs:
		lines = append(lines, mark("=", "statusLine", "already wired to ccpool", ""))
	case slForeign:
		switch {
		case pl.composeHost:
			lines = append(lines, mark("*", "statusLine", "keep ccstatusline -- compose, don't replace",
				"add ccpool as a ccstatusline widget (recipe below) -- it keeps your line + adds the pool gauge"))
		case pl.addStatusline:
			lines = append(lines, mark("~", "statusLine", "REPLACE with ccpool", "was: "+pl.statuslineExisting))
		default:
			lines = append(lines, mark("!", "statusLine", "left as-is (a non-ccpool command is set)",
				"ccpool must own the statusLine to capture rate_limits -- re-run with --replace-statusline to take it over"))
		}
	}
	for _, e := range warnEvents {
		if pl.hooksPresent[e] {
			lines = append(lines, mark("=", e+" hook", "ccpool warn already present", ""))
		} else {
			lines = append(lines, mark("+", e+" hook", warnCmd(), "warn the agent mid-turn on pace / 5h / context"))
		}
	}
	if pl.skillAbsent {
		lines = append(lines, mark("+", "skill "+skillName, skillFile(),
			"lets an agent check your pool budget via `ccpool check`"))
	} else if len(skillContent) > 0 {
		lines = append(lines, mark("=", "skill "+skillName, "already installed", ""))
	}
	for _, e := range pl.config.Entries {
		sym := "="
		if e.Add {
			sym = "+"
		}
		lines = append(lines, mark(sym, e.Key, e.Value, e.Why))
	}
	return strings.Join(lines, "\n")
}

func composeRecipe() {
	fmt.Println()
	fmt.Println("ccstatusline detected -- COMPOSE, don't replace. To add ccpool's pool gauge to your line:")
	fmt.Println("  1. open ccstatusline's config  (e.g. `npx ccstatusline`)")
	fmt.Println("  2. add a 'Custom Command' widget with command:")
	fmt.Println("       " + statuslineCmd() + " --embed")
	fmt.Println("  ccstatusline forwards Claude's full payload, so ccpool renders its weekly % + pace inside your line.")
}

func preview(now int64) {
	fmt.Println()
	fmt.Println("Statusline preview:")
	previewStatusline(now)
}

func previewStatusline(now int64) {
	s, _ := store.Open()
	if s != nil {
		defer s.Close()
	}
	data, ok := statusline.NewestSnapshot(s)
	if !ok {
		fmt.Fprintln(os.Stderr, "ccpool: no statusline snapshot yet. Wire `ccpool statusline` as your Claude Code statusLine first (see README), then it self-populates.")
		return
	}
	age := now - statusline.SnapshotCapturedAt(data)
	line := statusline.Render(data, now)
	fmt.Fprintf(os.Stderr, "[preview from a %s-old snapshot -- ctx/cache may be stale; live values come from Claude Code]\n", fmtx.Dur(age))
	if line != "" {
		fmt.Println(line)
	}
}

func Run(args []string, now int64) error {
	apply := contains(args, "--apply")
	replaceSL := contains(args, "--replace-statusline")

	settings := settingsPath()

	if danglingSymlink(settings) {
		link, _ := os.Readlink(settings)
		fmt.Fprintf(os.Stderr, "ccpool init: %s is a symlink to %s, which doesn't exist.\n", settings, link)
		fmt.Fprintln(os.Stderr, "Create or stow that target first so init edits the real file (not the link), then re-run.")
		return fmt.Errorf("ccpool init: %s is a dangling symlink", settings)
	}

	target := realTarget(settings)
	existing, unreadable := loadSettings(target)
	if unreadable {
		fmt.Fprintf(os.Stderr, "ccpool init: %s exists but isn't a JSON object -- refusing to touch it.\n", settings)
		fmt.Fprintln(os.Stderr, "Fix or move it, then re-run. (ccpool never overwrites a settings file it can't parse.)")
		return fmt.Errorf("ccpool init: %s is not a JSON object", settings)
	}
	if existing == nil {
		existing = &omap{}
	}

	if hooksUnmergeable(existing) {
		fmt.Fprintf(os.Stderr, "ccpool init: %s has a 'hooks' entry ccpool can't merge into -- refusing to touch it.\n", settings)
		fmt.Fprintln(os.Stderr, "Fix or move it, then re-run. (ccpool never clobbers hooks it can't understand.)")
		return fmt.Errorf("ccpool init: unmergeable hooks in %s", settings)
	}

	skillAbsent := false
	if len(skillContent) > 0 {
		_, err := os.Stat(skillFile())
		skillAbsent = err != nil
	}

	cfg, err := configcmd.MakePlan(now)
	cfgFailed := err != nil
	if err != nil {
		fmt.Fprintf(os.Stderr, "ccpool init: %v -- leaving it alone.\n", err)
		fmt.Fprintln(os.Stderr, "Fix or move it, or run `ccpool config init --apply --force` to replace it with fresh defaults.")
		cfg = configcmd.Plan{}
	}

	pl := makePlan(existing, replaceSL, skillAbsent)
	pl.config = cfg
	fmt.Println(renderHeader(settings, target, cfg.Path))
	fmt.Println(renderPlan(pl))
	fmt.Println()
	fmt.Println(ccusageLine())
	switch {
	case pl.composeHost:
		composeRecipe()
	case !pl.conflict:
		PixelSetup(apply, os.Stdout)
	}

	note := settingsNote(pl)
	if !pl.changes() {
		fmt.Println()
		if note != "" {
			fmt.Println(note)
		}
		switch {
		case cfgFailed:
			printUnfinished(pl, []string{"reading your ccpool settings"})
		case note == "":
			fmt.Println("Already set up -- nothing to change.")
		}
		preview(now)
		return nil
	}

	if !apply {
		fmt.Println()
		if note != "" {
			fmt.Println(note)
			fmt.Println()
		}
		if cfgFailed {
			fmt.Println("Your ccpool settings file is unreadable, so --apply leaves it alone; fix or move it first.")
			fmt.Println()
		}
		fmt.Println("This is a DRY RUN -- nothing was written.")
		switch {
		case pl.conflict && !pl.composeHost && pl.settingsChanges():
			fmt.Println("`ccpool init --apply` applies the rest but leaves the statusLine as it is")
			fmt.Println("(a timestamped backup of settings.json is taken first).")
		case pl.conflict && !pl.composeHost:
			fmt.Println("`ccpool init --apply` applies the rest but leaves the statusLine as it is.")
		case pl.composeHost && pl.settingsChanges():
			fmt.Println("`ccpool init --apply` wires the hooks and leaves your ccstatusline command in place")
			fmt.Println("(a timestamped backup of settings.json is taken first).")
		case pl.settingsChanges():
			fmt.Println("Run `ccpool init --apply` to apply it (a timestamped backup is taken first).")
		default:
			fmt.Println("Run `ccpool init --apply` to apply it.")
		}
		return nil
	}

	var backup string
	if pl.settingsChanges() {
		var err error
		backup, err = backupSettings(target, now)
		if err != nil {
			return err
		}
		applyPlan(existing, pl)
		if err := writeSettings(target, existing); err != nil {
			return err
		}
	}
	skillInstalled := true
	if err := installSkill(); err != nil {
		skillInstalled = false
		fmt.Fprintf(os.Stderr, "ccpool init: couldn't install the %s skill: %v\n", skillName, err)
	}
	configSaved := false
	if err := pl.config.Apply(); err != nil {
		fmt.Fprintf(os.Stderr, "ccpool init: couldn't write %s: %v\n", pl.config.Path, err)
	} else {
		configSaved = pl.config.Changed
	}

	fmt.Println()
	if pl.settingsChanges() {
		if backup != "" {
			fmt.Println("Wired settings.json. Backup: " + backup)
		} else {
			fmt.Println("Wired settings.json. (no prior settings to back up)")
		}
	}
	if pl.skillAbsent && skillInstalled {
		fmt.Println("Installed the " + skillName + " skill.")
	}
	if configSaved {
		fmt.Println("Saved your settings to " + pl.config.Path)
	}
	var failed []string
	if pl.skillAbsent && !skillInstalled {
		failed = append(failed, "installing the "+skillName+" skill")
	}
	if pl.config.Changed && !configSaved {
		failed = append(failed, "saving "+pl.config.Path)
	}
	if cfgFailed {
		failed = append(failed, "reading your ccpool settings")
	}
	switch {
	case note != "":
		fmt.Println(note)
	case pl.composeHost:
		fmt.Println("warn hooks wired. Add the ccstatusline widget above and ccpool renders inside your line.")
	}
	switch {
	case len(failed) > 0:
		printUnfinished(pl, failed)
	case note != "" || pl.composeHost:
	case pl.settingsChanges():
		fmt.Println("You're set up: open Claude Code and it starts capturing your pool usage.")
	default:
		fmt.Println("You're set up (settings.json already wired).")
	}
	preview(now)
	return nil
}

func contains(args []string, want string) bool {
	return slices.Contains(args, want)
}

type omap struct {
	keys []string
	vals []any
}

func (o *omap) get(k string) (any, bool) {
	for i, kk := range o.keys {
		if kk == k {
			return o.vals[i], true
		}
	}
	return nil, false
}

func (o *omap) set(k string, v any) {
	for i, kk := range o.keys {
		if kk == k {
			o.vals[i] = v
			return
		}
	}
	o.keys = append(o.keys, k)
	o.vals = append(o.vals, v)
}

func hooksUnmergeable(settings *omap) bool {
	v, ok := settings.get("hooks")
	if !ok || v == nil {
		return false
	}
	hooks, ok := v.(*omap)
	if !ok {
		return true
	}
	for _, event := range warnEvents {
		ev, ok := hooks.get(event)
		if !ok || ev == nil {
			continue
		}
		if _, ok := ev.([]any); !ok {
			return true
		}
	}
	return false
}

func (o *omap) getOrCreateObject(k string) *omap {
	if v, ok := o.get(k); ok {
		if m, ok := v.(*omap); ok {
			return m
		}
	}
	m := &omap{}
	o.set(k, m)
	return m
}

func dig(o *omap, keys ...string) any {
	var cur any = o
	for _, k := range keys {
		m, ok := cur.(*omap)
		if !ok {
			return nil
		}
		v, ok := m.get(k)
		if !ok {
			return nil
		}
		cur = v
	}
	return cur
}

func decodeOrdered(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing content after JSON value")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := t.(json.Delim); ok {
		switch d {
		case '{':
			return decodeObject(dec)
		case '[':
			return decodeArray(dec)
		default:
			return nil, fmt.Errorf("unexpected delimiter %q", d)
		}
	}
	return t, nil
}

func decodeObject(dec *json.Decoder) (*omap, error) {
	o := &omap{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := kt.(string)
		if !ok {
			return nil, fmt.Errorf("object key is not a string")
		}
		val, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		o.keys = append(o.keys, key)
		o.vals = append(o.vals, val)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return o, nil
}

func decodeArray(dec *json.Decoder) ([]any, error) {
	arr := []any{}
	for dec.More() {
		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		arr = append(arr, v)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return arr, nil
}

func prettyGenerate(v any) string {
	var b strings.Builder
	writeValue(&b, v, 0)
	return b.String()
}

func writeValue(b *strings.Builder, v any, depth int) {
	switch x := v.(type) {
	case *omap:
		writeObject(b, x, depth)
	case []any:
		writeArray(b, x, depth)
	case json.Number:
		b.WriteString(x.String())
	case string:
		b.WriteString(encodeString(x))
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case nil:
		b.WriteString("null")
	default:
		b.WriteString(encodeString(fmt.Sprint(x)))
	}
}

func writeObject(b *strings.Builder, o *omap, depth int) {
	if len(o.keys) == 0 {
		b.WriteString("{}")
		return
	}
	b.WriteString("{\n")
	inner := strings.Repeat("  ", depth+1)
	for i, k := range o.keys {
		b.WriteString(inner)
		b.WriteString(encodeString(k))
		b.WriteString(": ")
		writeValue(b, o.vals[i], depth+1)
		if i < len(o.keys)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(strings.Repeat("  ", depth))
	b.WriteByte('}')
}

func writeArray(b *strings.Builder, arr []any, depth int) {
	if len(arr) == 0 {
		b.WriteString("[]")
		return
	}
	b.WriteString("[\n")
	inner := strings.Repeat("  ", depth+1)
	for i, v := range arr {
		b.WriteString(inner)
		writeValue(b, v, depth+1)
		if i < len(arr)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(strings.Repeat("  ", depth))
	b.WriteByte(']')
}

func encodeString(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(buf.String(), "\n")
}

package configcmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SeanLF/ccpool/internal/config"
	ccsettings "github.com/SeanLF/ccpool/internal/settings"
)

func TestDetectFromNeverSeedsProfile(t *testing.T) {
	var hours [24]int
	hours[12] = 100
	wdays := [7]int{10, 10, 10, 10, 10, 10, 10}

	c := detectFrom(1.0, hours, wdays)

	if c.Pace == nil {
		t.Fatal("Pace is nil, want work_days/wake_hours seeded")
	}
	if c.Pace.Profile != nil {
		t.Errorf("Pace.Profile = %q, want nil (never persist a rhythm-classified profile)", *c.Pace.Profile)
	}
}

func TestDetectFromWorkhoursPinsAllWeekWorkDays(t *testing.T) {
	var hours [24]int
	hours[12] = 100
	wdays := [7]int{10, 10, 10, 10, 10, 10, 10}

	c := detectFrom(1.0, hours, wdays)

	if c.Pace.WorkDays == nil || *c.Pace.WorkDays != "0-6" {
		t.Errorf("Pace.WorkDays = %v, want \"0-6\" (the detected all-week rhythm, restricted to the detected hours)", derefStr(c.Pace.WorkDays))
	}
	if c.Pace.WakeHours == nil || *c.Pace.WakeHours != "12-13" {
		t.Errorf("Pace.WakeHours = %v, want 12-13", derefStr(c.Pace.WakeHours))
	}
}

func TestDetectFromWeekdaysUsesRhythmsOwnWorkDays(t *testing.T) {
	var hours [24]int
	hours[12] = 100
	var wdays [7]int
	wdays[1], wdays[2], wdays[3], wdays[4], wdays[5] = 10, 10, 10, 10, 10

	c := detectFrom(1.0, hours, wdays)

	if c.Pace.WorkDays == nil || *c.Pace.WorkDays != "1-5" {
		t.Errorf("Pace.WorkDays = %v, want 1-5 (rhythm's own value, not the workhours override)", derefStr(c.Pace.WorkDays))
	}
}

func TestDetectFromEvenLeavesPaceNil(t *testing.T) {
	var hours [24]int
	var wdays [7]int
	c := detectFrom(0.0, hours, wdays)

	if c.Pace != nil {
		t.Errorf("Pace = %+v, want nil (even/no-rhythm must seed nothing)", c.Pace)
	}
}

func TestDetectFromScheduleAppliesViaGating(t *testing.T) {
	var hours [24]int
	hours[12] = 100
	var wdays [7]int
	wdays[1], wdays[3], wdays[5] = 10, 10, 10

	c := detectFrom(1.0, hours, wdays)

	if c.Pace == nil || c.Pace.Profile != nil {
		t.Fatalf("Pace = %+v, want non-nil with Profile nil", c.Pace)
	}
	if c.Pace.WorkDays == nil || *c.Pace.WorkDays != "1,3,5" {
		t.Fatalf("Pace.WorkDays = %v, want the detected irregular day set 1,3,5", derefStr(c.Pace.WorkDays))
	}

	t.Setenv("CCPOOL_CONFIG", filepath.Join(t.TempDir(), "ccpool.json"))
	t.Setenv("CCPOOL_PACE_PROFILE", "")
	t.Setenv("CCPOOL_WORK_DAYS", *c.Pace.WorkDays)
	if c.Pace.WakeHours != nil {
		t.Setenv("CCPOOL_WAKE_HOURS", *c.Pace.WakeHours)
	}

	p := ccsettings.Profile()
	if p.DayWeights != nil || p.HourWeights != nil {
		t.Error("settings.Profile took the weight-vector (custom) path; want the Days/H0/H1 gating path")
	}
	if !p.Scheduled() {
		t.Error("settings.Profile of the detected config is Uniform (24/7) -- the detected schedule was NOT applied (this is the MEDIUM-1 bug)")
	}
	if p.Days[2] {
		t.Error("Tuesday (wday=2) is marked active, want inactive -- it is not in the detected {1,3,5} set")
	}
	for _, d := range []int{1, 3, 5} {
		if !p.Days[d] {
			t.Errorf("day %d not active, want it in the detected day set", d)
		}
	}
}

func derefStr(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestInitDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ccpool.json")
	t.Setenv("CCPOOL_CONFIG", cfgPath)
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	t.Setenv("CCPOOL_HISTORY", filepath.Join(dir, "h.jsonl"))

	lines, code := Init(nil, 1_700_000_000)
	if code != 0 {
		t.Fatalf("Init dry-run: code = %d, want 0 (lines: %v)", code, lines)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "DRY RUN") {
		t.Errorf("Init dry-run: output missing DRY RUN marker: %v", lines)
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Errorf("Init dry-run wrote %s (err=%v), want no file", cfgPath, err)
	}
}

func TestInitApplyWritesFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ccpool.json")
	t.Setenv("CCPOOL_CONFIG", cfgPath)
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	t.Setenv("CCPOOL_HISTORY", filepath.Join(dir, "h.jsonl"))

	lines, code := Init([]string{"--apply"}, 1_700_000_000)
	if code != 0 {
		t.Fatalf("Init --apply: code = %d, want 0 (lines: %v)", code, lines)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("Init --apply: %s not written: %v", cfgPath, err)
	}
}

func TestInitForceOverwritesCorruptConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ccpool.json")
	if err := os.WriteFile(cfgPath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCPOOL_CONFIG", cfgPath)
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	t.Setenv("CCPOOL_HISTORY", filepath.Join(dir, "h.jsonl"))

	lines, code := Init([]string{"--apply", "--force"}, 1_700_000_000)
	if code != 0 {
		t.Fatalf("Init --apply --force on a corrupt config: code = %d, want 0 (lines: %v)", code, lines)
	}
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("Init --apply --force: %s not written: %v", cfgPath, err)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Errorf("Init --apply --force wrote invalid JSON: %v\ncontent: %s", err, b)
	}
}

func TestInitApplyWithoutForceStillFailsOnCorruptConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ccpool.json")
	if err := os.WriteFile(cfgPath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCPOOL_CONFIG", cfgPath)
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	t.Setenv("CCPOOL_HISTORY", filepath.Join(dir, "h.jsonl"))

	_, code := Init([]string{"--apply"}, 1_700_000_000)
	if code != 2 {
		t.Errorf("Init --apply (no force) on a corrupt config: code = %d, want 2", code)
	}
}

func TestShowReportsCorruptConfigLoud(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ccpool.json")
	if err := os.WriteFile(cfgPath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCPOOL_CONFIG", cfgPath)

	_, code := Show(1_700_000_000)
	if code == 0 {
		t.Error("Show on a corrupt config file returned code 0, want non-zero (fail loud)")
	}
}

func TestShowIncludesEnabledAndSourceColumns(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CCPOOL_CONFIG", filepath.Join(dir, "ccpool.json"))

	lines, code := Show(1_700_000_000)
	if code != 0 {
		t.Fatalf("Show: code = %d, want 0 (lines: %v)", code, lines)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "enabled") {
		t.Error("Show output missing an \"enabled\" row")
	}
	if !strings.Contains(joined, "source") {
		t.Error("Show output missing a \"source\" column header")
	}
}

func TestPaceLabelNamesDaysAndHours(t *testing.T) {
	days, hours, every := "1-5", "9-17", "0-6"
	cases := []struct {
		name string
		p    *config.Pace
		want string
	}{
		{"weekdays with hours", &config.Pace{WorkDays: &days, WakeHours: &hours}, "Mon-Fri, 09:00-17:00"},
		{"every day", &config.Pace{WorkDays: &every, WakeHours: &hours}, "every day, 09:00-17:00"},
		{"days only", &config.Pace{WorkDays: &days}, "Mon-Fri"},
		{"weights only", &config.Pace{}, "custom"},
	}
	for _, c := range cases {
		if got := paceLabel(c.p); got != c.want {
			t.Errorf("%s: paceLabel = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMakePlanKeepsExistingSettings(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ccpool.json")
	t.Setenv("CCPOOL_CONFIG", cfgPath)
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	if err := os.WriteFile(cfgPath, []byte(`{"clock":"12","pace":{"work_days":"1-5"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := MakePlan(1_700_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if p.Changed {
		t.Error("Changed = true, want false: every detected value is already set")
	}
	for _, e := range p.Entries {
		if e.Add {
			t.Errorf("entry %s marked Add, want already set", e.Key)
		}
	}
	if err := p.Apply(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(cfgPath); string(b) != `{"clock":"12","pace":{"work_days":"1-5"}}` {
		t.Errorf("Apply rewrote an unchanged file: %s", b)
	}
}

func TestMakePlanShowsWhatItFillsIntoAPartPace(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ccpool.json")
	t.Setenv("CCPOOL_CONFIG", cfgPath)
	projects := filepath.Join(dir, "projects", "p")
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	if err := os.MkdirAll(projects, 0o755); err != nil {
		t.Fatal(err)
	}
	const now = int64(1_721_000_000)
	var lines strings.Builder
	for day := int64(1); day <= 28; day++ {
		ts := time.Unix(now-day*86400, 0).In(time.Local)
		if wd := ts.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		for h := 9; h < 17; h++ {
			at := time.Date(ts.Year(), ts.Month(), ts.Day(), h, 30, 0, 0, time.Local).UTC()
			for range 5 {
				fmt.Fprintf(&lines, "{\"type\":\"user\",\"timestamp\":%q}\n", at.Format(time.RFC3339))
			}
		}
	}
	if err := os.WriteFile(filepath.Join(projects, "s.jsonl"), []byte(lines.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"clock":"24","pace":{"work_days":"1-5"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := MakePlan(now)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Changed {
		t.Fatal("Changed = false, want true: the detected hours fill the missing wake_hours")
	}
	found := false
	for _, e := range p.Entries {
		if e.Key != "pace" {
			continue
		}
		found = true
		if !e.Add || strings.Contains(e.Value, "already set") || !strings.Contains(e.Value, "09:00-17:00") {
			t.Errorf("pace entry = %+v, want an addition showing the filled-in hours", e)
		}
	}
	if !found {
		t.Fatal("no pace entry in the plan")
	}
}

func TestMakePlanRefusesCorruptFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ccpool.json")
	t.Setenv("CCPOOL_CONFIG", cfgPath)
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	if err := os.WriteFile(cfgPath, []byte(`{not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := MakePlan(1_700_000_000); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Errorf("MakePlan on a corrupt file: err = %v, want a corrupt-file error", err)
	}
}

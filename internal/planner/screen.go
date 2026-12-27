package planner

import (
	"fmt"
	"strings"
)

type screen struct {
	s                   *Session
	now                 Scenario
	base                *Scenario
	a                   *Analysis
	page, selected      int
	mode, query, notice string
}
type entry struct{ title, command string }

func newScreen(s *Session) (*screen, error) {
	a, err := s.Analyze(s.Initial, nil)
	return &screen{s: s, now: s.Initial, a: a}, err
}
func (u *screen) passed() bool {
	return u.a.Result.Passed && (u.a.Diff == nil || u.a.Diff.Passed)
}
func (u *screen) list() []entry {
	var all []entry
	add := func(title, command string) {
		if u.mode != "/" || strings.Contains(strings.ToLower(title), strings.ToLower(u.query)) {
			all = append(all, entry{title, command})
		}
	}
	switch u.page {
	case 1:
		for i, m := range u.s.Models {
			add(fmt.Sprintf("%s  /  %d tokens", m.Name, m.Context), fmt.Sprintf("model %d", i+1))
		}
	case 2, 3:
		rows, kind := u.a.GPUs, "gpu "
		if u.page == 3 {
			rows, kind = u.a.Precisions, "weights "
		}
		for _, o := range rows {
			name := o.Name
			if o.Label != "" {
				name = o.Label
			}
			gate := "PASS"
			if !o.Passed {
				gate = "FAIL"
			}
			add(fmt.Sprintf("%s  %-20s %6.2f / %.0f GiB  %s", gate, name, o.Peak, o.Capacity, o.Reason), kind+o.Name)
		}
	}
	return all
}

func (u *screen) edit(cmd string) {
	next := u.now
	if err := u.s.change(&next, strings.ToLower(cmd)); err != nil {
		u.notice = err.Error()
		return
	}
	a, err := u.s.Analyze(next, u.base)
	if err != nil {
		u.notice = err.Error()
		return
	}
	u.a, u.now = a, next
}
func (u *screen) key(key string) bool {
	u.notice = ""
	if key == "\x03" || key == "\x04" {
		return true
	}
	if u.mode != "" {
		switch key {
		case "esc":
			u.mode, u.query = "", ""
			u.selected = 0
		case "up":
			u.selected = max(0, u.selected-1)
		case "down":
			u.selected = max(0, min(len(u.list())-1, u.selected+1))
		case "\r", "\n":
			if u.mode == ":" {
				u.edit(u.query)
			} else {
				u.choose()
			}
			u.mode, u.query = "", ""
		case "\x7f", "\b":
			if len(u.query) > 0 {
				u.query = u.query[:len(u.query)-1]
			}
			u.selected = 0
		default:
			if len(key) == 1 && key[0] >= 32 && key[0] < 127 && len(u.query) < 80 {
				u.query += key
				u.selected = 0
			}
		}
		return false
	}
	switch key {
	case "q":
		return true
	case "1", "2", "3", "4", "5", "6":
		u.page = int(key[0] - '1')
		u.selected = 0
	case "right", "\t":
		u.page = (u.page + 1) % 6
		u.selected = 0
	case "left":
		u.page = (u.page + 5) % 6
		u.selected = 0
	case "up", "k":
		u.selected = max(0, u.selected-1)
	case "down", "j":
		u.selected = max(0, min(len(u.list())-1, u.selected+1))
	case "\r", "\n":
		u.choose()
	case "?":
		u.page = 4
	case ":":
		u.mode = key
	case "/":
		if u.page < 1 || u.page > 3 {
			u.page = 1
		}
		u.mode = key
		u.selected = 0
	case "+", "-":
		u.edit(key)
	case "f":
		if u.a.Fit > 0 {
			u.edit(fmt.Sprintf("requests %d", u.a.Fit))
		} else {
			u.notice = "No lower passing request count suggested."
		}
	case "p", "r", "esc":
		next := u.now
		var base *Scenario
		if key == "p" && u.base == nil {
			b := next
			base = &b
		}
		if key == "r" {
			next = u.s.Initial
		}
		if key == "esc" {
			base = u.base
		}
		a, err := u.s.Analyze(next, base)
		if err != nil {
			u.notice = err.Error()
			break
		}
		u.a, u.now, u.base, u.page = a, next, base, 0
	}
	return false
}
func (u *screen) choose() {
	rows := u.list()
	if u.selected >= len(rows) {
		u.notice = "No matching choice"
		return
	}
	u.edit(rows[u.selected].command)
	if u.notice == "" {
		u.page = 0
		u.selected = 0
	}
}

// Clip before applying ANSI decoration. Keep one column for automatic wrap.
func clip(s string, n int) string {
	var b strings.Builder
	for _, r := range plain(s) {
		if b.Len() >= n {
			break
		}
		if r < 32 || r > 126 {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}
func (u *screen) frame(width, height int, color bool) string {
	w := max(1, min(112, width-2))
	var lines []string
	paint := func(code, text string) string {
		if !color {
			return text
		}
		return "\033[" + code + "m" + text + "\033[0m"
	}
	line := func(code, s string, args ...any) {
		lines = append(lines, paint(code, clip(fmt.Sprintf(s, args...), w)))
	}
	r := u.a.Result
	gate, tone := "PASS", "1;92"
	if !u.passed() {
		gate, tone = "FAIL", "1;91"
	}
	if width < 32 || height < 10 {
		status := fmt.Sprintf("%s q:quit %.2f GiB | resize", gate, r.PeakVRAMGiB)
		if len(status) > w {
			status = gate + " q:quit"
		}
		return clip(status, w)
	}
	wide := height >= 24 && w >= 76
	if wide {
		line("1;92", "     +")
		line("1;97", "   #####     kvgate   /   MEMORY PLANNER")
		line("1;97", "  ## # ##    %s     +     CPU ONLY     +     OFFLINE", u.s.Version)
		line("1;97", "   ## ##")
	} else if height >= 20 && w >= 66 {
		line("92", "    +")
		line("1;97", "  [o.o]   kvgate   /   MEMORY PLANNER     %s", u.s.Version)
	} else {
		line("1;96", "[o.o] kvgate   %s", u.s.Version)
	}
	tabs := []string{"1 Plan", "2 Models", "3 GPUs", "4 Weights", "5 Help", "6 Replay"}
	if w < 60 {
		tabs = []string{"1", "2", "3", "4", "5", "6"}
		tabs[u.page] = []string{"1 Plan", "2 Models", "3 GPUs", "4 Weights", "5 Help", "6 Replay"}[u.page]
	}
	tabs[u.page] = "[" + tabs[u.page] + "]"
	line("1;96", "%s", strings.Join(tabs, "  "))
	if wide {
		line("90", "%s", strings.Repeat("-", w))
	}
	margin, state := r.HeadroomGiB, "free"
	if margin < 0 {
		margin, state = -margin, "over"
	}
	used := fmt.Sprintf("%.2f / %.2f GiB", r.PeakVRAMGiB, r.TotalVRAMGiB)
	space := fmt.Sprintf("%.2f GiB %s", margin, state)
	status := fmt.Sprintf("%s  %s   %.1f%% used   %s", gate, used, r.VRAMUsedPct, space)
	if len(status) > w {
		status = gate + "  " + used + "  " + space
	}
	if len(status) > w {
		status = fmt.Sprintf("%s %.2f GiB  %s", gate, r.PeakVRAMGiB, space)
	}
	if len(status) > w {
		status = gate + "  " + space
	}
	line(tone, "%s", status)
	n := w
	scale := float64(n) / max(r.TotalVRAMGiB, r.PeakVRAMGiB)
	a := min(n, int(scale*r.WeightGiB+.5))
	b := min(n-a, int(scale*r.KVTotalGiB+.5))
	c := min(n-a-b, int(scale*r.OverheadGiB+.5))
	lines = append(lines, paint("94", strings.Repeat("#", a))+paint("96", strings.Repeat("=", b))+paint("93", strings.Repeat("+", c))+paint("90", strings.Repeat(".", n-a-b-c)))
	if height >= 15 {
		legend := fmt.Sprintf("# Weights %.2f  = KV %.2f  + Buffer %.2f GiB", r.WeightGiB, r.KVTotalGiB, r.OverheadGiB)
		if len(legend) > w {
			legend = "# Weights  = KV  + Buffer"
		}
		line("37", "%s", legend)
	}
	if d := u.a.Diff; d != nil {
		line("1;96", "PIN  %+.2f GiB  %+.1f%%   %d max requests change", d.DeltaPeakGiB, d.DeltaPeakPct, d.DeltaMaxConcurrency)
	}
	findings := r.Findings
	if u.a.Diff != nil {
		findings = u.a.Diff.Findings
	}
	if len(findings) > 0 {
		line("91", "%s", findings[0].Message)
	}
	footer := 2
	switch u.page {
	case 0:
		if wide {
			line("90", "%s", strings.Repeat("-", w))
			line("1;96", "%-38s | %s", "WORKLOAD", "MODEL AND DEVICES")
			line("1;97", "%-38s | %s", fmt.Sprintf("%d requests  /  max %d", r.Concurrency, r.MaxSafeConcurr), u.s.Models[u.now.Model].Name)
			line("37", "%-38s | %d x %s", fmt.Sprintf("%d context tokens", r.MaxModelLen), r.GPUCount, r.GPULabel)
		} else {
			line("1;97", "%d requests  /  max %d    %d tokens", r.Concurrency, r.MaxSafeConcurr, r.MaxModelLen)
			line("1;96", "%s   %d x %s", u.s.Models[u.now.Model].Name, r.GPUCount, r.GPULabel)
		}
		source := "provided"
		if r.ParamsEstimated {
			source = "estimated"
		}
		prompt := "exact"
		if r.Prompt.Estimated {
			prompt = "heuristic"
		} else if r.Prompt.Method == "" {
			prompt = "none"
		}
		if wide {
			line("37", "%-38s | %.2fB %s", fmt.Sprintf("Prompt %d (%s)", r.Prompt.Tokens, prompt), r.ParamsB, source)
			line("37", "%-38s | %s weights / %s KV", fmt.Sprintf("Output reserve %d", r.OutputTokens), r.WeightDtype, r.KVDtype)
			line("37", "%-38s | %s, %d layers, %d KV heads", fmt.Sprintf("%d tokens available", r.RemainingTokens), strings.ToUpper(r.AttentionType), r.NumLayers, r.NumKVHeads)
			line("37", "%-38s | %d tokens/block", fmt.Sprintf("%.2f MiB/request", r.KVPerSeqMiB), r.BlockSize)
			line("90", "%s", strings.Repeat("-", w))
			line("37", "Buffer %.2f GiB + %g%%   /   1 GiB = 1024^3 bytes", r.OverheadFixedGiB, r.OverheadPct)
		} else {
			line("37", "%.2fB %s   %s weights / %s KV", r.ParamsB, source, r.WeightDtype, r.KVDtype)
			line("37", "Prompt %d (%s)  Output %d", r.Prompt.Tokens, prompt, r.OutputTokens)
			line("37", "Buffer %.2f GiB + %g%%   /   1 GiB = 1024^3 bytes", r.OverheadFixedGiB, r.OverheadPct)
			line("37", "%s  %d layers   %d KV heads   %d tokens/block", strings.ToUpper(r.AttentionType), r.NumLayers, r.NumKVHeads, r.BlockSize)
			line("37", "%.2f MiB/request   %d tokens available", r.KVPerSeqMiB, r.RemainingTokens)
		}
		if r.GPUCount > 1 {
			line("93", "Busiest GPU #%d  %.2f / %.2f GiB", r.Hottest.Index, r.Hottest.PeakGiB, r.Hottest.CapacityGiB)
		}
	case 5:
		for _, s := range u.s.preview(u.now, w) {
			line("96", "%s", s)
		}
	case 4:
		for _, s := range []string{"Tab or 1-6   Change panel", "/ Search   Arrows   Enter", "p Pin or unpin    f Fit", "+/- Requests   r Reset", ": Edit, then Enter", ":context 4096   :count 2", ":kv fp8    :requests 4", "e Export ZIP   q Quit", "Esc Cancel or return"} {
			line("37", "%s", s)
		}
	default:
		items := u.list()
		if len(items) == 0 {
			line("93", "No results. Esc to cancel.")
		}
		start := max(0, u.selected-max(1, height-footer-len(lines))+1)
		for i := start; i < len(items) && len(lines) < height-footer; i++ {
			if i == u.selected {
				line("1;30;106", "> %s", items[i].title)
			} else {
				line("37", "  %s", items[i].title)
			}
		}
	}
	lines = lines[:min(len(lines), height-footer)]
	for len(lines) < height-footer {
		lines = append(lines, "")
	}
	if u.mode != "" {
		query := u.query
		if room := w - len(u.mode) - 2; len(query) > room {
			query = "<" + query[len(query)-room+1:]
		}
		line("1;96", "%s %s_", u.mode, query)
	} else if u.notice != "" {
		line("93", "%s", u.notice)
	} else {
		line("90", "%s", strings.Repeat("-", w))
	}
	switch {
	case u.mode != "":
		line("1;97", "Enter Apply   Esc Cancel")
	case w < 65:
		line("1;97", "? Help  q Quit  / Find  : Edit")
	default:
		line("1;97", "? Help  q Quit  / Find  e ZIP  p Pin  f Fit  +/- Requests  : Edit")
	}
	return strings.Join(lines, "\r\n")
}

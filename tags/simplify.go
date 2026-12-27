package tags

import (
	"slices"
	"strconv"
	"strings"

	"github.com/null3yte/subloom"
)

type mapping struct {
	paired bool
	open   []subloom.Segment
	close  []subloom.Segment
}

type dedupeKey struct {
	paired bool
	open   string
	close  string
}

type tagSpan struct {
	paired    bool
	rawSpan   string
	innerText string
}

type cueSnapshot struct {
	cueIndex int
	source   string
	spans    map[string][]tagSpan
}

// Table stores placeholder-to-native-segment mappings and simplified source
// snapshots produced by Simplify or SimplifyCues.
type Table struct {
	prefix        string
	scope         Scope
	perCue        map[int]map[string]mapping
	perDoc        map[string]mapping
	cuePosByIndex map[int]int
	snapshots     map[int]cueSnapshot
	count         int
}

func newTable(cfg config) *Table {
	t := &Table{
		prefix:        cfg.prefix,
		scope:         cfg.scope,
		cuePosByIndex: make(map[int]int),
		snapshots:     make(map[int]cueSnapshot),
	}
	if cfg.scope == ScopePerCue {
		t.perCue = make(map[int]map[string]mapping)
	} else {
		t.perDoc = make(map[string]mapping)
	}
	return t
}

// Len returns the total number of recorded placeholder mappings.
func (t *Table) Len() int {
	if t == nil {
		return 0
	}
	return t.count
}

// Prefix returns the placeholder tag prefix configured for this Table (default "t").
func (t *Table) Prefix() string {
	if t == nil || t.prefix == "" {
		return "t"
	}
	return t.prefix
}

func (t *Table) record(cuePos int, id string, m mapping) {
	if t.scope == ScopePerCue {
		cueMap := t.perCue[cuePos]
		if cueMap == nil {
			cueMap = make(map[string]mapping)
			t.perCue[cuePos] = cueMap
		}
		if _, exists := cueMap[id]; !exists {
			cueMap[id] = m
			t.count++
		}
		return
	}

	if _, exists := t.perDoc[id]; !exists {
		t.perDoc[id] = m
		t.count++
	}
}

func (t *Table) lookup(cuePos int, id string) (mapping, bool) {
	if t == nil {
		return mapping{}, false
	}
	if t.scope == ScopePerCue {
		m, ok := t.perCue[cuePos][id]
		return m, ok
	}
	m, ok := t.perDoc[id]
	return m, ok
}

func (t *Table) cuePosForIndex(cueIndex int) (int, bool) {
	if t == nil {
		return 0, false
	}
	pos, ok := t.cuePosByIndex[cueIndex]
	return pos, ok
}

// Simplify clones doc and replaces native inline tags with minimal numbered
// placeholders, coalescing adjacent/nested runs that share the exact same span.
func Simplify(doc *subloom.Document, opts ...Option) (*subloom.Document, *Table) {
	cfg := defaultConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	table := newTable(cfg)
	if doc == nil {
		return nil, table
	}

	out := doc.Clone()
	simplifyCuesInPlace(out.Cues, table, cfg)
	return out, table
}

// SimplifyCues clones cues and replaces native inline tags with minimal numbered
// placeholders while recording per-cue source snapshots for validation and restore.
func SimplifyCues(cues []subloom.Cue, opts ...Option) ([]subloom.Cue, *Table) {
	cfg := defaultConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	table := newTable(cfg)
	if len(cues) == 0 {
		return nil, table
	}

	out := make([]subloom.Cue, len(cues))
	for i := range cues {
		out[i] = cues[i].Clone()
	}
	simplifyCuesInPlace(out, table, cfg)
	return out, table
}

func simplifyCuesInPlace(cues []subloom.Cue, table *Table, cfg config) {
	nextID := 1
	var dedupeMap map[dedupeKey]string
	if cfg.dedupe {
		dedupeMap = make(map[dedupeKey]string)
	}

	for i := range cues {
		if cues[i].Comment {
			continue
		}
		if cfg.scope == ScopePerCue {
			nextID = 1
			if cfg.dedupe {
				clear(dedupeMap)
			}
		}
		if _, exists := table.cuePosByIndex[cues[i].Index]; !exists {
			table.cuePosByIndex[cues[i].Index] = i
		}
		state := &cueTagState{
			cuePos:     i,
			table:      table,
			prefix:     cfg.prefix,
			dedupe:     cfg.dedupe,
			keepSimple: cfg.keepSimple,
			nextID:     &nextID,
			dedupeMap:  dedupeMap,
		}
		simplifyCue(&cues[i], state)
		table.snapshots[i] = buildCueSnapshot(cues[i], cfg.prefix)
	}
}

const pendingPrefix = "\x00p"

type pendingMapping struct {
	paired bool
	open   []subloom.Segment
	close  []subloom.Segment
}

type cueTagState struct {
	cuePos      int
	table       *Table
	prefix      string
	dedupe      bool
	keepSimple  bool
	nextID      *int
	dedupeMap   map[dedupeKey]string
	nextPending int
	pending     map[string]pendingMapping
}

func (s *cueTagState) hasPending() bool {
	return len(s.pending) > 0
}

func (s *cueTagState) assign(paired bool, openSegs, closeSegs []subloom.Segment) string {
	if s.pending == nil {
		s.pending = make(map[string]pendingMapping)
	}
	s.nextPending++
	tmpID := pendingPrefix + strconv.Itoa(s.nextPending)
	s.pending[tmpID] = pendingMapping{
		paired: paired,
		open:   slices.Clone(openSegs),
		close:  slices.Clone(closeSegs),
	}
	return tmpID
}

func (s *cueTagState) commit(paired bool, openSegs, closeSegs []subloom.Segment) string {
	key := dedupeKey{
		paired: paired,
		open:   segmentsRawKey(openSegs),
		close:  segmentsRawKey(closeSegs),
	}
	if s.dedupe {
		if existing, ok := s.dedupeMap[key]; ok {
			return existing
		}
	}

	id := s.prefix + strconv.Itoa(*s.nextID)
	*s.nextID++
	s.table.record(s.cuePos, id, mapping{
		paired: paired,
		open:   slices.Clone(openSegs),
		close:  slices.Clone(closeSegs),
	})
	if s.dedupe {
		s.dedupeMap[key] = id
	}
	return id
}

func (s *cueTagState) isPlaceholder(seg subloom.Segment) bool {
	return seg.Kind == subloom.SegmentTag &&
		(strings.HasPrefix(seg.TagName, pendingPrefix) || isPlaceholderID(seg.TagName, s.prefix))
}

func segmentsRawKey(segs []subloom.Segment) string {
	if len(segs) == 0 {
		return ""
	}
	var b strings.Builder
	for i := range segs {
		if segs[i].Kind == subloom.SegmentText {
			b.WriteByte('T')
			b.WriteString(strconv.Itoa(len(segs[i].Text)))
			b.WriteByte(':')
			b.WriteString(segs[i].Text)
		} else {
			b.WriteByte('G')
			b.WriteString(strconv.Itoa(len(segs[i].RawTag)))
			b.WriteByte(':')
			b.WriteString(segs[i].RawTag)
		}
	}
	return b.String()
}

func simplifyCue(cue *subloom.Cue, state *cueTagState) {
	for i := range cue.Lines {
		if cue.Lines[i].IsDrawing() {
			continue
		}
		cue.Lines[i] = simplifyLine(cue.Lines[i], state)
	}
}

func simplifyLine(line subloom.Line, state *cueTagState) subloom.Line {
	segs := line.Segments()
	if !slices.ContainsFunc(segs, func(s subloom.Segment) bool { return s.Kind == subloom.SegmentTag }) {
		return line
	}

	// Collapse inline ASS drawing spans first so drawing data never affects tag pairing.
	segs = collapseInlineDrawings(segs, state)
	// Coalesce nested HTML/SRT/VTT tag runs sharing the exact same span.
	segs = simplifyPairedTags(segs, state)
	// Group adjacent ASS/SSA override tags and pair open runs with reset runs.
	segs = simplifyOverrideRuns(segs, state)
	// Assign final placeholder IDs in strict left-to-right order.
	segs = finalizeLinePlaceholders(segs, state)

	out := subloom.NewSegmentedLine(segs, false)
	out.ApplyStyle(line.Style())
	return out
}

func finalizeLinePlaceholders(segs []subloom.Segment, state *cueTagState) []subloom.Segment {
	if !state.hasPending() {
		return segs
	}
	assigned := make(map[string]string, len(state.pending))
	for i := range segs {
		seg := &segs[i]
		if seg.Kind != subloom.SegmentTag || !strings.HasPrefix(seg.TagName, pendingPrefix) {
			continue
		}
		tmpID := seg.TagName
		finalID, ok := assigned[tmpID]
		if !ok {
			p := state.pending[tmpID]
			finalID = state.commit(p.paired, p.open, p.close)
			assigned[tmpID] = finalID
		}
		seg.TagName = finalID
		if seg.TagKind == subloom.TagClose {
			seg.RawTag = "</" + finalID + ">"
		} else {
			seg.RawTag = "<" + finalID + ">"
		}
	}
	clear(state.pending)
	return segs
}

func isSimpleBareTag(seg subloom.Segment) bool {
	if seg.Kind != subloom.SegmentTag {
		return false
	}
	name := strings.ToLower(seg.TagName)
	switch name {
	case "i", "b", "u", "s":
	default:
		return false
	}
	switch seg.TagKind {
	case subloom.TagOpen:
		return strings.EqualFold(seg.RawTag, "<"+name+">")
	case subloom.TagClose:
		return strings.EqualFold(seg.RawTag, "</"+name+">")
	case subloom.TagOverride:
		return false
	default:
		return false
	}
}

func isNonPlaceholderOverride(seg subloom.Segment, state *cueTagState) bool {
	return seg.Kind == subloom.SegmentTag && seg.TagKind == subloom.TagOverride && !state.isPlaceholder(seg)
}

func isDrawingStart(seg subloom.Segment, state *cueTagState) bool {
	return isNonPlaceholderOverride(seg, state) && entersDrawingMode(seg.RawTag, false)
}

func findDrawingSpanEnd(segs []subloom.Segment, start int, state *cueTagState) int {
	end := start + 1
	drawing := true
	for end < len(segs) && drawing {
		if isNonPlaceholderOverride(segs[end], state) {
			drawing = entersDrawingMode(segs[end].RawTag, drawing)
		}
		end++
	}
	return end
}

func collapseInlineDrawings(segs []subloom.Segment, state *cueTagState) []subloom.Segment {
	hasDrawing := slices.ContainsFunc(segs, func(s subloom.Segment) bool { return isDrawingStart(s, state) })
	if !hasDrawing {
		return segs
	}

	out := make([]subloom.Segment, 0, len(segs))
	for i := 0; i < len(segs); {
		if isDrawingStart(segs[i], state) {
			end := findDrawingSpanEnd(segs, i, state)
			id := state.assign(false, segs[i:end], nil)
			out = append(out, subloom.Segment{
				Kind:    subloom.SegmentTag,
				TagKind: subloom.TagOverride,
				TagName: id,
				RawTag:  "<" + id + ">",
			})
			i = end
			continue
		}
		out = append(out, segs[i])
		i++
	}
	return out
}

func entersDrawingMode(rawTag string, current bool) bool {
	inner := strings.TrimPrefix(strings.TrimSuffix(rawTag, "}"), "{")
	for i := 0; i+2 < len(inner); i++ {
		if inner[i] != '\\' || inner[i+1] != 'p' {
			continue
		}
		next := inner[i+2]
		if next == '0' {
			current = false
		} else if next >= '1' && next <= '9' {
			current = true
		}
	}
	return current
}

type tagReplacement struct {
	replace bool
	skip    bool
	seg     subloom.Segment
}

func isOpenCloseTag(seg subloom.Segment, state *cueTagState) bool {
	return seg.Kind == subloom.SegmentTag && !state.isPlaceholder(seg) &&
		(seg.TagKind == subloom.TagOpen || seg.TagKind == subloom.TagClose)
}

func pairOpenCloseTags(segs []subloom.Segment, state *cueTagState) map[int]int {
	type openEntry struct {
		idx  int
		name string
	}
	var stack []openEntry
	pairByOpen := make(map[int]int)

	for i, seg := range segs {
		if !isOpenCloseTag(seg, state) {
			continue
		}
		name := strings.ToLower(seg.TagName)
		if seg.TagKind == subloom.TagOpen {
			stack = append(stack, openEntry{idx: i, name: name})
			continue
		}
		for k, s := range slices.Backward(stack) {
			if s.name == name {
				pairByOpen[s.idx] = i
				stack = stack[:k]
				break
			}
		}
	}
	return pairByOpen
}

func expandCoalescedPair(openIdx, closeIdx int, pairByOpen map[int]int) (openEnd, closeStart int) {
	openEnd, closeStart = openIdx, closeIdx
	for openEnd+1 < closeStart-1 {
		c, ok := pairByOpen[openEnd+1]
		if !ok || c != closeStart-1 {
			break
		}
		openEnd++
		closeStart--
	}
	return openEnd, closeStart
}

func markHandledAndCheckSimple(segs []subloom.Segment, start, end int, handled []bool) bool {
	allSimple := true
	for k := start; k <= end; k++ {
		handled[k] = true
		if !isSimpleBareTag(segs[k]) {
			allSimple = false
		}
	}
	return allSimple
}

func simplifyPairedTags(segs []subloom.Segment, state *cueTagState) []subloom.Segment {
	if !slices.ContainsFunc(segs, func(s subloom.Segment) bool { return isOpenCloseTag(s, state) }) {
		return segs
	}

	pairByOpen := pairOpenCloseTags(segs, state)
	reps := make([]tagReplacement, len(segs))
	handled := make([]bool, len(segs))

	for i := range segs {
		closeIdx, isPairedOpen := pairByOpen[i]
		if !isPairedOpen || handled[i] {
			continue
		}
		openEnd, closeStart := expandCoalescedPair(i, closeIdx, pairByOpen)
		openSimple := markHandledAndCheckSimple(segs, i, openEnd, handled)
		closeSimple := markHandledAndCheckSimple(segs, closeStart, closeIdx, handled)
		if state.keepSimple && openSimple && closeSimple {
			continue
		}
		id := state.assign(true, segs[i:openEnd+1], segs[closeStart:closeIdx+1])
		markPairedReplacement(reps, i, openEnd, closeStart, closeIdx, id)
	}

	replaceUnmatchedComplexTags(segs, handled, reps, state)
	return applyTagReplacements(segs, reps)
}

func markPairedReplacement(reps []tagReplacement, openStart, openEnd, closeStart, closeEnd int, id string) {
	reps[openStart] = tagReplacement{
		replace: true,
		seg:     subloom.Segment{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: id, RawTag: "<" + id + ">"},
	}
	for k := openStart + 1; k <= openEnd; k++ {
		reps[k] = tagReplacement{skip: true}
	}
	reps[closeStart] = tagReplacement{
		replace: true,
		seg:     subloom.Segment{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: id, RawTag: "</" + id + ">"},
	}
	for k := closeStart + 1; k <= closeEnd; k++ {
		reps[k] = tagReplacement{skip: true}
	}
}

func replaceUnmatchedComplexTags(segs []subloom.Segment, handled []bool, reps []tagReplacement, state *cueTagState) {
	for i, seg := range segs {
		if !isOpenCloseTag(seg, state) || handled[i] {
			continue
		}
		if state.keepSimple && isSimpleBareTag(seg) {
			continue
		}
		id := state.assign(false, []subloom.Segment{seg}, nil)
		reps[i] = tagReplacement{
			replace: true,
			seg:     subloom.Segment{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: id, RawTag: "<" + id + ">"},
		}
	}
}

func applyTagReplacements(segs []subloom.Segment, reps []tagReplacement) []subloom.Segment {
	out := make([]subloom.Segment, 0, len(segs))
	for i, seg := range segs {
		if reps[i].skip {
			continue
		}
		if reps[i].replace {
			out = append(out, reps[i].seg)
			continue
		}
		out = append(out, seg)
	}
	return out
}

type overrideRun struct {
	outIdx  int
	rawSegs []subloom.Segment
}

func simplifyOverrideRuns(segs []subloom.Segment, state *cueTagState) []subloom.Segment {
	if !slices.ContainsFunc(segs, func(s subloom.Segment) bool { return isNonPlaceholderOverride(s, state) }) {
		return segs
	}

	out := make([]subloom.Segment, 0, len(segs))
	var openStack []overrideRun

	for i := 0; i < len(segs); {
		if !isNonPlaceholderOverride(segs[i], state) {
			out = append(out, segs[i])
			i++
			continue
		}
		start := i
		for i < len(segs) && isNonPlaceholderOverride(segs[i], state) {
			i++
		}
		out, openStack = processOverrideRun(out, openStack, segs[start:i], state)
	}

	for _, open := range openStack {
		id := state.assign(false, open.rawSegs, nil)
		out[open.outIdx] = subloom.Segment{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: id, RawTag: "<" + id + ">"}
	}
	return out
}

func processOverrideRun(out []subloom.Segment, openStack []overrideRun, run []subloom.Segment, state *cueTagState) ([]subloom.Segment, []overrideRun) {
	isReset := isOverrideResetRun(run)
	if isReset && len(openStack) > 0 {
		open := openStack[len(openStack)-1]
		openStack = openStack[:len(openStack)-1]
		id := state.assign(true, open.rawSegs, run)
		out[open.outIdx] = subloom.Segment{Kind: subloom.SegmentTag, TagKind: subloom.TagOpen, TagName: id, RawTag: "<" + id + ">"}
		return append(out, subloom.Segment{Kind: subloom.SegmentTag, TagKind: subloom.TagClose, TagName: id, RawTag: "</" + id + ">"}), openStack
	}
	placeholderPos := len(out)
	out = append(out, subloom.Segment{})
	if !isReset {
		return out, append(openStack, overrideRun{outIdx: placeholderPos, rawSegs: run})
	}
	id := state.assign(false, run, nil)
	out[placeholderPos] = subloom.Segment{Kind: subloom.SegmentTag, TagKind: subloom.TagOverride, TagName: id, RawTag: "<" + id + ">"}
	return out, openStack
}

func isOverrideResetRun(run []subloom.Segment) bool {
	if len(run) == 0 {
		return false
	}
	for i := range run {
		if !isOverrideResetTag(run[i].RawTag) {
			return false
		}
	}
	return true
}

func isOverrideResetTag(rawTag string) bool {
	if len(rawTag) < 3 || rawTag[0] != '{' || rawTag[len(rawTag)-1] != '}' {
		return false
	}
	inner := rawTag[1 : len(rawTag)-1]
	if !strings.ContainsRune(inner, '\\') {
		return false
	}
	commands := splitASSCommands(inner)
	if len(commands) == 0 {
		return false
	}
	for _, cmd := range commands {
		if !isResetCommand(cmd) {
			return false
		}
	}
	return true
}

func splitASSCommands(inner string) []string {
	var cmds []string
	depth := 0
	start := -1
	for i := range len(inner) {
		switch inner[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case '\\':
			if depth == 0 {
				if start >= 0 {
					cmds = append(cmds, inner[start:i])
				}
				start = i + 1
			}
		}
	}
	if start >= 0 {
		cmds = append(cmds, inner[start:])
	}
	return cmds
}

func isResetCommand(cmd string) bool {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return false
	}
	if cmd[0] == 'r' {
		return len(cmd) == 1 || cmd[1] == ' ' || isASCIIAlnum(cmd[1])
	}
	switch cmd {
	case "i0", "b0", "u0", "s0", "be0", "blur0", "bord0", "shad0":
		return true
	default:
		return false
	}
}

func isASCIIAlnum(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

func buildCueSnapshot(cue subloom.Cue, prefix string) cueSnapshot {
	snap := cueSnapshot{
		cueIndex: cue.Index,
		source:   RenderCue(cue),
		spans:    make(map[string][]tagSpan),
	}
	for i := range cue.Lines {
		if cue.Lines[i].IsDrawing() {
			continue
		}
		recordLineSpans(RenderLine(cue.Lines[i]), prefix, snap.spans)
	}
	return snap
}

func recordLineSpans(lineText, prefix string, out map[string][]tagSpan) {
	tokens := tokenizeTextPlaceholders(lineText, prefix)
	type openPos struct {
		id     string
		tokIdx int
	}
	var stack []openPos
	for i, tok := range tokens {
		if !tok.isPlaceholder {
			continue
		}
		if !tok.isClose {
			stack = append(stack, openPos{id: tok.id, tokIdx: i})
			continue
		}
		for k, s := range slices.Backward(stack) {
			if s.id == tok.id {
				rawSpan, inner := collectTokenSpan(tokens, s.tokIdx, i)
				out[tok.id] = append(out[tok.id], tagSpan{paired: true, rawSpan: rawSpan, innerText: inner})
				stack = stack[:k]
				break
			}
		}
	}
	for _, unclosed := range stack {
		tok := tokens[unclosed.tokIdx]
		out[unclosed.id] = append(out[unclosed.id], tagSpan{paired: false, rawSpan: tok.raw})
	}
}

func tokenizeTextPlaceholders(text, prefix string) []token {
	return scanTextPlaceholders(text, normalizePrefix(prefix), nil)
}

func collectTokenSpan(tokens []token, startIdx, endIdx int) (rawSpan, innerText string) {
	var rawB, innerB strings.Builder
	for i := startIdx; i <= endIdx; i++ {
		if tokens[i].isPlaceholder {
			rawB.WriteString(tokens[i].raw)
			continue
		}
		rawB.WriteString(tokens[i].text)
		if i > startIdx && i < endIdx {
			innerB.WriteString(tokens[i].text)
		}
	}
	return rawB.String(), innerB.String()
}

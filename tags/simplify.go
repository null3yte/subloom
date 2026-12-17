package tags

import (
	"strconv"

	"github.com/null3yte/subloom"
)

type mapping struct {
	paired bool
	open   subloom.Segment
	close  subloom.Segment
}

type dedupeKey struct {
	paired bool
	open   string
	close  string
}

// Table stores placeholder-to-native-tag mappings produced by Simplify.
type Table struct {
	prefix string
	scope  Scope
	perCue map[int]map[string]mapping
	perDoc map[string]mapping
	count  int
}

func newTable(cfg config) *Table {
	t := &Table{
		prefix: cfg.prefix,
		scope:  cfg.scope,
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

// Simplify clones doc and replaces native SegmentTag segments with numbered placeholders.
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
	nextID := 1
	var dedupeMap map[dedupeKey]string
	if cfg.dedupe {
		dedupeMap = make(map[dedupeKey]string)
	}

	for i := range out.Cues {
		if out.Cues[i].Comment {
			continue
		}
		if cfg.scope == ScopePerCue {
			nextID = 1
			if cfg.dedupe {
				clear(dedupeMap)
			}
		}
		simplifyCue(&out.Cues[i], i, table, cfg.dedupe, &nextID, dedupeMap)
	}

	return out, table
}

func simplifyCue(
	cue *subloom.Cue,
	cuePos int,
	table *Table,
	dedupe bool,
	nextID *int,
	dedupeMap map[dedupeKey]string,
) {
	for i := range cue.Lines {
		if cue.Lines[i].IsDrawing() {
			continue
		}
		cue.Lines[i] = simplifyLine(cue.Lines[i], cuePos, table, dedupe, nextID, dedupeMap)
	}
}

func simplifyLine(
	line subloom.Line,
	cuePos int,
	table *Table,
	dedupe bool,
	nextID *int,
	dedupeMap map[dedupeKey]string,
) subloom.Line {
	segs := line.Segments()
	hasTag := false
	for i := range segs {
		if segs[i].Kind == subloom.SegmentTag {
			hasTag = true
			break
		}
	}
	if !hasTag {
		return line
	}

	partners := pairLineTags(segs)
	outSegs := make([]subloom.Segment, 0, len(segs))

	for i := range segs {
		seg := segs[i]
		if seg.Kind != subloom.SegmentTag {
			outSegs = append(outSegs, seg)
			continue
		}

		if seg.TagKind == subloom.TagOpen && partners[i] >= 0 {
			closeSeg := segs[partners[i]]
			id := assignPlaceholder(
				dedupeKey{paired: true, open: seg.RawTag, close: closeSeg.RawTag},
				mapping{paired: true, open: seg, close: closeSeg},
				cuePos, table, dedupe, nextID, dedupeMap,
			)
			outSegs = append(outSegs, subloom.Segment{
				Kind:    subloom.SegmentTag,
				TagKind: subloom.TagOpen,
				TagName: id,
				RawTag:  "<" + id + ">",
			})
			continue
		}

		if seg.TagKind == subloom.TagClose && partners[i] >= 0 {
			id := outSegs[partners[i]].TagName
			outSegs = append(outSegs, subloom.Segment{
				Kind:    subloom.SegmentTag,
				TagKind: subloom.TagClose,
				TagName: id,
				RawTag:  "</" + id + ">",
			})
			continue
		}

		id := assignPlaceholder(
			dedupeKey{paired: false, open: seg.RawTag},
			mapping{paired: false, open: seg},
			cuePos, table, dedupe, nextID, dedupeMap,
		)
		outSegs = append(outSegs, subloom.Segment{
			Kind:    subloom.SegmentTag,
			TagKind: subloom.TagOverride,
			TagName: id,
			RawTag:  "<" + id + ">",
		})
	}

	out := subloom.NewSegmentedLine(outSegs, line.IsDrawing())
	out.ApplyStyle(line.Style())
	return out
}

func assignPlaceholder(
	key dedupeKey,
	m mapping,
	cuePos int,
	table *Table,
	dedupe bool,
	nextID *int,
	dedupeMap map[dedupeKey]string,
) string {
	if dedupe {
		if existing, ok := dedupeMap[key]; ok {
			return existing
		}
	}

	id := table.prefix + strconv.Itoa(*nextID)
	*nextID++
	table.record(cuePos, id, m)
	if dedupe {
		dedupeMap[key] = id
	}
	return id
}

func pairLineTags(segs []subloom.Segment) []int {
	partners := make([]int, len(segs))
	for i := range partners {
		partners[i] = -1
	}

	type openEntry struct {
		idx  int
		name string
	}
	var stack []openEntry

	for i, seg := range segs {
		if seg.Kind != subloom.SegmentTag {
			continue
		}
		switch seg.TagKind {
		case subloom.TagOpen:
			stack = append(stack, openEntry{idx: i, name: seg.TagName})
		case subloom.TagClose:
			for k := len(stack) - 1; k >= 0; k-- {
				if stack[k].name == seg.TagName {
					partners[stack[k].idx] = i
					partners[i] = stack[k].idx
					stack = stack[:k]
					break
				}
			}
		case subloom.TagOverride:
		}
	}

	return partners
}

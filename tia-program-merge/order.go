package main

import (
	"container/heap"
	"regexp"
	"strings"
)

// blockCategory is the fixed ordering group used when merging blocks:
// UDT -> Global Data_Block -> Function -> Function Block -> Instance Data Block -> OB.
type blockCategory int

const (
	catUDT blockCategory = iota
	catGlobalDB
	catFunction
	catFunctionBlock
	catInstanceDB
	catOB
	catOther
)

var categoryOrder = []blockCategory{
	catUDT, catGlobalDB, catFunction, catFunctionBlock, catInstanceDB, catOB, catOther,
}

func (c blockCategory) String() string {
	switch c {
	case catUDT:
		return "UDT"
	case catGlobalDB:
		return "Global Data_Block"
	case catFunction:
		return "Function"
	case catFunctionBlock:
		return "Function Block"
	case catInstanceDB:
		return "Instance Data Block"
	case catOB:
		return "OB"
	default:
		return "Other"
	}
}

var (
	dbVarRE       = regexp.MustCompile(`\bVAR\b`)
	dbEndVarRE    = regexp.MustCompile(`\bEND_VAR\b`)
	dbStructRE    = regexp.MustCompile(`\bSTRUCT\b`)
	dbEndStructRE = regexp.MustCompile(`\bEND_STRUCT\b`)
	quotedNameRE  = regexp.MustCompile(`"([^"]+)"`)
)

// classifyBlocks assigns every final block to its ordering category. DATA_BLOCK
// is split into global DB and instance DB using the tia-scan-calls heuristic
// (VAR/STRUCT declaration section => global DB) plus the bare type reference:
// a quoted reference to a TYPE => global DB, to a FUNCTION_BLOCK => instance DB.
func classifyBlocks(blocks []Block) map[string]blockCategory {
	typeByName := make(map[string]BlockType, len(blocks))
	for _, b := range blocks {
		typeByName[b.Name] = b.BlockType
	}
	cats := make(map[string]blockCategory, len(blocks))
	for _, b := range blocks {
		cats[b.Name] = classifyBlock(b, typeByName)
	}
	return cats
}

func classifyBlock(b Block, typeByName map[string]BlockType) blockCategory {
	switch b.BlockType {
	case BlockTypeTYPE:
		return catUDT
	case BlockTypeDataBlock:
		return classifyDataBlock(b, typeByName)
	case BlockTypeFunction:
		return catFunction
	case BlockTypeFunctionBlock:
		return catFunctionBlock
	case BlockTypeOrganizationBlock:
		return catOB
	default:
		return catOther
	}
}

func classifyDataBlock(b Block, typeByName map[string]BlockType) blockCategory {
	hasVar := dbVarRE.MatchString(b.Body) && dbEndVarRE.MatchString(b.Body)
	hasStruct := dbStructRE.MatchString(b.Body) && dbEndStructRE.MatchString(b.Body)
	if hasVar || hasStruct {
		return catGlobalDB
	}

	for _, m := range quotedNameRE.FindAllStringSubmatch(b.Body, -1) {
		ref := m[1]
		if ref == b.Name {
			continue
		}
		t, ok := typeByName[ref]
		if !ok {
			continue
		}
		switch t {
		case BlockTypeTYPE:
			return catGlobalDB
		case BlockTypeFunctionBlock:
			return catInstanceDB
		}
	}

	// Same fallback as tia-scan-calls: no declaration section => instance DB.
	return catInstanceDB
}

// buildRefRegex builds the same whole-word reference regex as tia-scan-calls.
func buildRefRegex(names []string) *regexp.Regexp {
	escaped := make([]string, len(names))
	for i, n := range names {
		escaped[i] = regexp.QuoteMeta(n)
	}
	return regexp.MustCompile(`\b(?:` + strings.Join(escaped, "|") + `)\b`)
}

type orderItem struct {
	idx int
	cat blockCategory
	seq int
}

func (a orderItem) less(b orderItem) bool {
	if a.cat != b.cat {
		return a.cat < b.cat
	}
	if a.seq != b.seq {
		return a.seq < b.seq
	}
	return a.idx < b.idx
}

type orderHeap []orderItem

func (h orderHeap) Len() int           { return len(h) }
func (h orderHeap) Less(i, j int) bool { return h[i].less(h[j]) }
func (h orderHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *orderHeap) Push(x any)        { *h = append(*h, x.(orderItem)) }
func (h *orderHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// orderBlocks returns blocks in dependency-first order. Among blocks that have
// no unresolved dependencies, the one with the smallest (type category, import
// sequence) is emitted first. Circular dependencies are broken deterministically
// and logged as warnings.
func orderBlocks(blocks []Block, cats map[string]blockCategory, log *logger) []Block {
	n := len(blocks)
	if n == 0 {
		return nil
	}

	idxByName := make(map[string]int, n)
	names := make([]string, n)
	for i, b := range blocks {
		idxByName[b.Name] = i
		names[i] = b.Name
	}

	re := buildRefRegex(names)
	dependents := make([][]int, n)
	indeg := make([]int, n)

	for i, b := range blocks {
		seen := make(map[int]bool)
		for _, loc := range re.FindAllStringIndex(b.Body, -1) {
			match := b.Body[loc[0]:loc[1]]
			if match == b.Name {
				continue
			}
			j, ok := idxByName[match]
			if !ok || j == i || seen[j] {
				continue
			}
			seen[j] = true
			// b references j, so j must be emitted before b.
			indeg[i]++
			dependents[j] = append(dependents[j], i)
		}
	}

	itemFor := func(i int) orderItem {
		return orderItem{idx: i, cat: cats[blocks[i].Name], seq: blocks[i].Sequence}
	}

	h := &orderHeap{}
	for i := 0; i < n; i++ {
		if indeg[i] == 0 {
			heap.Push(h, itemFor(i))
		}
	}

	done := make([]bool, n)
	result := make([]Block, 0, n)
	warnedCycle := false

	emit := func(i int) {
		done[i] = true
		result = append(result, blocks[i])
		for _, d := range dependents[i] {
			if done[d] {
				continue
			}
			indeg[d]--
			if indeg[d] == 0 {
				heap.Push(h, itemFor(d))
			}
		}
	}

	for len(result) < n {
		if h.Len() == 0 {
			if !warnedCycle {
				remaining := make([]string, 0)
				for i := 0; i < n; i++ {
					if !done[i] {
						remaining = append(remaining, blocks[i].Name)
					}
				}
				log.Warnf("circular reference detected among blocks: %s", strings.Join(remaining, ", "))
				warnedCycle = true
			}
			pick := -1
			for i := 0; i < n; i++ {
				if done[i] {
					continue
				}
				if pick == -1 || itemFor(i).less(itemFor(pick)) {
					pick = i
				}
			}
			emit(pick)
			continue
		}

		it := heap.Pop(h).(orderItem)
		if done[it.idx] {
			continue
		}
		emit(it.idx)
	}

	return result
}

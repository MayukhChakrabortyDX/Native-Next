package link

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/evanw/esbuild/pkg/api"
)

// Options configures the whole-program compilation-unit chunk linker.
type Options struct {
	// KReqBytes is the fixed per-request overhead expressed in equivalent gzipped bytes.
	// Default: 6144 (6 KB gzipped).
	KReqBytes int
	// SMaxBytes is the soft maximum gzipped byte size of a linked shared chunk.
	// Default: 122880 (120 KB gzipped).
	SMaxBytes int
}

// Stats summarizes the before/after impact of the linker pass.
type Stats struct {
	BeforeChunks int
	AfterChunks  int
	BeforeBytes  int64
	AfterBytes   int64
	MergedSole    int      // Rule 1: sole-importer absorptions (k = 1)
	MergedExact   int      // Rule 2: identical-route-set merges (u = 1)
	MergedCost    int      // Rule 3: cost-model shared-chunk merges (Gain > 0)
	MergedDyn     int      // Rule 4: dynamic chunk absorption into static dependency (Gain > 0, no export collision)
	EntryPreloads []string // Transitive static imports of entry JS chunks (prefixed with "/_nn/") for <link rel="modulepreload">
}

type esbuildMeta struct {
	Outputs map[string]esbuildOutput `json:"outputs"`
}

type esbuildOutput struct {
	Bytes      int             `json:"bytes"`
	EntryPoint string          `json:"entryPoint"`
	Exports    []string        `json:"exports"`
	Imports    []esbuildImport `json:"imports"`
}

type esbuildImport struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	External bool   `json:"external"`
}

type chunkNode struct {
	name          string // basename, e.g. "chunk-ABC.js" or "entry-XYZ.js"
	rawBytes      int
	gzipBytes     int
	isEntry       bool
	isDynamic     bool // target of any dynamic import()
	exports       []string
	staticImports []string // basenames of statically imported JS chunks
	dynImports    []string // basenames of dynamically imported JS chunks
	importers     []string // reverse static imports
	routeMask     string   // canonical sorted route-reachability key
	routeCount    int      // |R(c)|
	routeSet      map[int]bool
}

type linkGroup struct {
	id         int
	head       string   // output filename (keeps head's basename so dynamic imports stay valid)
	members    []string // all chunk basenames absorbed into this group (members[0] == head)
	isEntry    bool
	isDynamic  bool
	gzipBytes  int
	routeSet      map[int]bool
	routeMask     string
	routeCount    int
	publicExports map[string]bool // unprefixed export names exposed by this group (head + absorbed dynamic members)
	dynMembers    []string        // absorbed isDynamic members re-exported unprefixed
}

func gzipSize(data []byte) int {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return buf.Len()
}

func maskKey(s map[int]bool) string {
	if len(s) == 0 {
		return ""
	}
	ids := make([]int, 0, len(s))
	for k := range s {
		ids = append(ids, k)
	}
	sort.Ints(ids)
	var b strings.Builder
	for i, id := range ids {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%d", id)
	}
	return b.String()
}

func intersectCount(a, b map[int]bool) int {
	if len(a) > len(b) {
		a, b = b, a
	}
	n := 0
	for k := range a {
		if b[k] {
			n++
		}
	}
	return n
}

// LinkChunks performs whole-program LTO chunk linking over esbuild's Pass 1 output in nnDir.
// Every original JS module ends up in EXACTLY ONE output chunk (zero singleton duplication),
// while eliminating micro-chunks via:
//   - Rule 1 (k = 1): sole-importer absorption (0 duplication, strictly -1 request)
//   - Rule 2 (u = 1): identical-route-set coalescing (0 over-fetch, strictly -1 request)
//   - Rule 3 (Gain > 0): cost-model shared-chunk coalescing bounded by SMaxBytes
func LinkChunks(nnDir, metafileJSON string, opts Options) (*Stats, error) {
	if opts.KReqBytes <= 0 {
		opts.KReqBytes = 6 * 1024
	}
	if opts.SMaxBytes <= 0 {
		opts.SMaxBytes = 120 * 1024
	}

	var meta esbuildMeta
	if err := json.Unmarshal([]byte(metafileJSON), &meta); err != nil {
		return nil, fmt.Errorf("link: parse esbuild metafile: %w", err)
	}

	// 1. Build chunk graph from esbuild Metafile (JS outputs in nnDir only).
	chunks := map[string]*chunkNode{}
	rawContents := map[string][]byte{}
	stats := &Stats{}

	for outPath, info := range meta.Outputs {
		base := filepath.Base(outPath)
		if !strings.HasSuffix(base, ".js") {
			continue
		}
		fullPath := filepath.Join(nnDir, base)
		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		rawContents[base] = data
		cn := &chunkNode{
			name:      base,
			rawBytes:  len(data),
			gzipBytes: gzipSize(data),
			isEntry:   info.EntryPoint != "",
			exports:   info.Exports,
			routeSet:  map[int]bool{},
		}
		for _, imp := range info.Imports {
			if imp.External {
				continue
			}
			impBase := filepath.Base(imp.Path)
			if !strings.HasSuffix(impBase, ".js") || impBase == base {
				continue
			}
			if imp.Kind == "dynamic-import" {
				cn.dynImports = append(cn.dynImports, impBase)
			} else if imp.Kind == "import-statement" {
				cn.staticImports = append(cn.staticImports, impBase)
			}
		}
		chunks[base] = cn
		stats.BeforeChunks++
		stats.BeforeBytes += int64(len(data))
	}

	if len(chunks) <= 2 {
		stats.AfterChunks = stats.BeforeChunks
		stats.AfterBytes = stats.BeforeBytes
		return stats, nil
	}

	// Mark dynamic import targets & populate reverse static importer edges.
	for _, cn := range chunks {
		seenS := map[string]bool{}
		var dedupS []string
		for _, dep := range cn.staticImports {
			if _, ok := chunks[dep]; ok && !seenS[dep] {
				seenS[dep] = true
				dedupS = append(dedupS, dep)
				chunks[dep].importers = append(chunks[dep].importers, cn.name)
			}
		}
		cn.staticImports = dedupS

		seenD := map[string]bool{}
		var dedupD []string
		for _, dep := range cn.dynImports {
			if target, ok := chunks[dep]; ok && !seenD[dep] {
				seenD[dep] = true
				dedupD = append(dedupD, dep)
				target.isDynamic = true
			}
		}
		cn.dynImports = dedupD
	}

	// 2. Compute route reachability bitmasks via static-import DFS from each entry & dynamic root.
	roots := make([]string, 0)
	for name, cn := range chunks {
		if cn.isEntry || cn.isDynamic {
			roots = append(roots, name)
		}
	}
	sort.Strings(roots)
	for rid, rootName := range roots {
		visited := map[string]bool{}
		var dfs func(cur string)
		dfs = func(cur string) {
			if visited[cur] {
				return
			}
			visited[cur] = true
			cn := chunks[cur]
			if cn == nil {
				return
			}
			cn.routeSet[rid] = true
			for _, dep := range cn.staticImports {
				dfs(dep)
			}
		}
		dfs(rootName)
	}
	for _, cn := range chunks {
		cn.routeMask = maskKey(cn.routeSet)
		cn.routeCount = len(cn.routeSet)
	}

	// 3. Initialize 1 group per chunk.
	sortedNames := make([]string, 0, len(chunks))
	for name := range chunks {
		sortedNames = append(sortedNames, name)
	}
	sort.Strings(sortedNames)

	groups := map[int]*linkGroup{}
	groupOf := map[string]int{}
	for idx, name := range sortedNames {
		cn := chunks[name]
		rs := make(map[int]bool, len(cn.routeSet))
		for k := range cn.routeSet {
			rs[k] = true
		}
		pubExp := make(map[string]bool, len(cn.exports))
		for _, ex := range cn.exports {
			pubExp[ex] = true
		}
		groups[idx] = &linkGroup{
			id:            idx,
			head:          name,
			members:       []string{name},
			isEntry:       cn.isEntry,
			isDynamic:     cn.isDynamic,
			gzipBytes:     cn.gzipBytes,
			routeSet:      rs,
			routeMask:     cn.routeMask,
			routeCount:    cn.routeCount,
			publicExports: pubExp,
		}
		groupOf[name] = idx
	}

	// Helper: check if merging group srcID into dstID would create a static-import cycle.
	wouldCycle := func(srcID, dstID int) bool {
		// Check if dstID can reach srcID via static imports (excluding edges inside {srcID, dstID}),
		// OR if srcID can reach dstID through a 3rd group.
		canReach := func(startG, targetG int) bool {
			visited := map[int]bool{}
			queue := []int{}
			// Seed with direct external static imports of startG
			for _, m := range groups[startG].members {
				for _, dep := range chunks[m].staticImports {
					dg := groupOf[dep]
					if dg != startG && dg != targetG && !visited[dg] {
						visited[dg] = true
						queue = append(queue, dg)
					}
				}
			}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				for _, m := range groups[cur].members {
					for _, dep := range chunks[m].staticImports {
						dg := groupOf[dep]
						if dg == targetG {
							return true
						}
						if dg != cur && !visited[dg] {
							visited[dg] = true
							queue = append(queue, dg)
						}
					}
				}
			}
			return false
		}
		return canReach(srcID, dstID) || canReach(dstID, srcID)
	}

	mergeGroup := func(srcID, dstID int) {
		src := groups[srcID]
		dst := groups[dstID]
		if src == nil || dst == nil || srcID == dstID {
			return
		}
		dst.members = append(dst.members, src.members...)
		dst.gzipBytes += src.gzipBytes
		for _, m := range src.members {
			groupOf[m] = dstID
		}
		for r := range src.routeSet {
			dst.routeSet[r] = true
		}
		dst.routeMask = maskKey(dst.routeSet)
		dst.routeCount = len(dst.routeSet)
		delete(groups, srcID)
	}

	// Rule 1 (k = 1): Sole-importer absorption (iterative fixed point).
	// A non-entry, non-dynamic group imported by exactly ONE other group absorbs into it.
	for {
		changed := false
		gIDs := make([]int, 0, len(groups))
		for id := range groups {
			gIDs = append(gIDs, id)
		}
		sort.Ints(gIDs)
		for _, gid := range gIDs {
			g := groups[gid]
			if g == nil || g.isEntry || g.isDynamic {
				continue
			}
			// Find distinct importing groups outside g.
			impGroups := map[int]bool{}
			for _, m := range g.members {
				for _, imp := range chunks[m].importers {
					ig := groupOf[imp]
					if ig != gid {
						impGroups[ig] = true
					}
				}
			}
			if len(impGroups) == 1 {
				var soleTarget int
				for ig := range impGroups {
					soleTarget = ig
				}
				if !wouldCycle(gid, soleTarget) {
					mergeGroup(gid, soleTarget)
					stats.MergedSole++
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}

	// Rule 2 (u = 1): Identical-route-set coalescing (0 over-fetch, bounded by SMaxBytes).
	{
		byMask := map[string][]int{}
		for id, g := range groups {
			if g.isEntry || g.isDynamic || g.routeMask == "" {
				continue
			}
			byMask[g.routeMask] = append(byMask[g.routeMask], id)
		}
		masks := make([]string, 0, len(byMask))
		for m := range byMask {
			masks = append(masks, m)
		}
		sort.Strings(masks)
		for _, m := range masks {
			ids := byMask[m]
			if len(ids) < 2 {
				continue
			}
			// Sort ascending by gzip size so small chunks pack together cleanly.
			sort.Slice(ids, func(i, j int) bool {
				return groups[ids[i]].gzipBytes < groups[ids[j]].gzipBytes
			})
			targetID := ids[0]
			for i := 1; i < len(ids); i++ {
				candID := ids[i]
				if groups[targetID] == nil || groups[candID] == nil {
					continue
				}
				if groups[targetID].gzipBytes+groups[candID].gzipBytes <= opts.SMaxBytes && !wouldCycle(candID, targetID) {
					mergeGroup(candID, targetID)
					stats.MergedExact++
				} else {
					targetID = candID
				}
			}
		}
	}

	// Rule 3 (Symmetric Overlap-Union Cost Model, Gain(A, B) > 0):
	// Merge pairs of non-entry, non-dynamic shared chunks with overlapping routes when:
	//   |R(A) ∩ R(B)| * KReq - (|R(B)\R(A)| * S(A) + |R(A)\R(B)| * S(B)) * (1 + (S(A)+S(B))/SMax) > 0
	// Generalizes both strict-superset merging and partial-overlap micro-chunk coalescing
	// while keeping every module in EXACTLY ONE chunk (zero singleton duplication).
	for {
		candIDs := make([]int, 0)
		for id, g := range groups {
			if g.isEntry || g.isDynamic || g.routeCount == 0 {
				continue
			}
			candIDs = append(candIDs, id)
		}
		sort.Ints(candIDs)

		bestA, bestB := -1, -1
		bestGain := 0.0
		for i := 0; i < len(candIDs); i++ {
			aid := candIDs[i]
			a := groups[aid]
			if a == nil {
				continue
			}
			for j := i + 1; j < len(candIDs); j++ {
				bid := candIDs[j]
				b := groups[bid]
				if b == nil {
					continue
				}
				// At least one of the pair should be a small chunk (< 2*KReq) or high overlap.
				if a.gzipBytes >= opts.KReqBytes*2 && b.gzipBytes >= opts.KReqBytes*2 {
					continue
				}
				combined := a.gzipBytes + b.gzipBytes
				if combined > opts.SMaxBytes {
					continue
				}
				inter := intersectCount(a.routeSet, b.routeSet)
				if inter == 0 {
					continue
				}
				onlyB := b.routeCount - inter
				onlyA := a.routeCount - inter
				sizePressure := 1.0 + float64(combined)/float64(opts.SMaxBytes)
				overFetch := float64(onlyB*a.gzipBytes + onlyA*b.gzipBytes)
				gain := float64(inter)*float64(opts.KReqBytes) - overFetch*sizePressure
				if gain > bestGain && !wouldCycle(aid, bid) {
					bestGain = gain
					bestA, bestB = aid, bid
				}
			}
		}
		if bestA < 0 {
			break
		}
		// Keep the larger chunk as the target head so fewer external importers need rewriting.
		if groups[bestA].gzipBytes >= groups[bestB].gzipBytes {
			mergeGroup(bestB, bestA)
		} else {
			mergeGroup(bestA, bestB)
		}
		stats.MergedCost++
	}

	// Rule 4 (Dynamic Chunk Absorption into Static Dependency, Gain > 0, zero export collision):
	// A small dynamic chunk D (e.g. a thin island stub) that statically imports group T
	// can be absorbed directly into T if D's exports don't collide with T's public exports.
	// Callers doing import("./D.js") are rewritten to import("./T.js") with 0 extra requests.
	{
		dynIDs := make([]int, 0)
		for id, g := range groups {
			if g.isDynamic && !g.isEntry && g.gzipBytes <= opts.KReqBytes {
				dynIDs = append(dynIDs, id)
			}
		}
		// Sort smallest first so tiny island stubs absorb before larger ones.
		sort.Slice(dynIDs, func(i, j int) bool {
			return groups[dynIDs[i]].gzipBytes < groups[dynIDs[j]].gzipBytes
		})
		for _, did := range dynIDs {
			d := groups[did]
			if d == nil {
				continue
			}
			// Find candidate static dependency groups T of d.
			depGroups := map[int]bool{}
			for _, m := range d.members {
				for _, dep := range chunks[m].staticImports {
					tg := groupOf[dep]
					if tg != did {
						depGroups[tg] = true
					}
				}
			}
			bestT := -1
			bestGain := 0.0
			for tid := range depGroups {
				t := groups[tid]
				if t == nil || t.isEntry {
					continue
				}
				combined := t.gzipBytes + d.gzipBytes
				if combined > opts.SMaxBytes {
					continue
				}
				// Check zero export-name collision between d's public exports and t's public exports.
				collides := false
				for ex := range d.publicExports {
					if t.publicExports[ex] {
						collides = true
						break
					}
				}
				if collides {
					continue
				}
				// Routes loading D already fetch T (since D statically imports T).
				// Over-fetch falls only on routes in R(T) \ R(D).
				inter := intersectCount(d.routeSet, t.routeSet)
				if inter == 0 {
					inter = 1
				}
				onlyT := t.routeCount - inter
				if onlyT < 0 {
					onlyT = 0
				}
				sizePressure := 1.0 + float64(combined)/float64(opts.SMaxBytes)
				gain := float64(inter)*float64(opts.KReqBytes) - float64(onlyT*d.gzipBytes)*sizePressure
				if gain > bestGain && !wouldCycle(did, tid) {
					bestGain = gain
					bestT = tid
				}
			}
			if bestT >= 0 {
				t := groups[bestT]
				for ex := range d.publicExports {
					t.publicExports[ex] = true
				}
				t.dynMembers = append(t.dynMembers, d.head)
				t.dynMembers = append(t.dynMembers, d.dynMembers...)
				mergeGroup(did, bestT)
				stats.MergedDyn++
			}
		}
	}

	// Compute transitive static preloads for entry-*.js chunks (for <link rel="modulepreload">).
	computeEntryPreloads := func() []string {
		seenG := map[int]bool{}
		var queue []int
		for gid, g := range groups {
			if g.isEntry && strings.HasPrefix(g.head, "entry-") {
				seenG[gid] = true
				queue = append(queue, gid)
			}
		}
		sort.Ints(queue)
		var out []string
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			g := groups[cur]
			if g == nil {
				continue
			}
			out = append(out, "/_nn/"+g.head)
			for _, m := range g.members {
				for _, dep := range chunks[m].staticImports {
					dg := groupOf[dep]
					if !seenG[dg] {
						seenG[dg] = true
						queue = append(queue, dg)
					}
				}
			}
		}
		return out
	}

	// If nothing was merged, skip Pass 2 completely.
	if stats.MergedSole == 0 && stats.MergedExact == 0 && stats.MergedCost == 0 && stats.MergedDyn == 0 {
		stats.AfterChunks = stats.BeforeChunks
		stats.AfterBytes = stats.BeforeBytes
		stats.EntryPreloads = computeEntryPreloads()
		return stats, nil
	}

	// 4. Identify which non-head members are referenced by chunks OUTSIDE their own group
	//    so we only re-export externally-used symbols (with collision-free prefixes).
	memberPrefix := map[string]string{} // chunkName -> "$<hex>_" (empty if head, dynMember, or internal-only)
	externalMembers := map[int][]string{}
	prefixIdx := 0
	for gid, g := range groups {
		isDynMem := map[string]bool{}
		for _, dm := range g.dynMembers {
			isDynMem[dm] = true
		}
		for _, m := range g.members {
			if m == g.head || isDynMem[m] {
				continue
			}
			usedOutside := false
			for _, imp := range chunks[m].importers {
				if groupOf[imp] != gid {
					usedOutside = true
					break
				}
			}
			if usedOutside {
				memberPrefix[m] = fmt.Sprintf("$%x_", prefixIdx)
				prefixIdx++
				externalMembers[gid] = append(externalMembers[gid], m)
			}
		}
	}

	// Determine which groups actually need re-bundling via esbuild:
	// - Any group with len(members) > 1, OR
	// - Any group that statically or dynamically imports a chunk which is no longer a group head.
	needsRebuild := map[int]bool{}
	for gid, g := range groups {
		if len(g.members) > 1 {
			needsRebuild[gid] = true
			continue
		}
		for _, dep := range chunks[g.head].staticImports {
			dg := groups[groupOf[dep]]
			if dg != nil && dg.head != dep {
				needsRebuild[gid] = true
				break
			}
		}
		if needsRebuild[gid] {
			continue
		}
		for _, dep := range chunks[g.head].dynImports {
			dg := groups[groupOf[dep]]
			if dg != nil && dg.head != dep {
				needsRebuild[gid] = true
				break
			}
		}
	}

	// Stage raw Pass 1 JS files into a temp dir so Pass 2 reads clean unmutated inputs.
	rawDir, err := os.MkdirTemp("", "nat-link-raw-*")
	if err != nil {
		return nil, fmt.Errorf("link: create raw dir: %w", err)
	}
	defer os.RemoveAll(rawDir)
	for name, data := range rawContents {
		if err := os.WriteFile(filepath.Join(rawDir, name), data, 0o644); err != nil {
			return nil, fmt.Errorf("link: stage %s: %w", name, err)
		}
	}

	// 5. Re-bundle affected groups in parallel with esbuild (zero manual JS parsing!).
	rebuildIDs := make([]int, 0, len(needsRebuild))
	for gid := range needsRebuild {
		rebuildIDs = append(rebuildIDs, gid)
	}
	sort.Ints(rebuildIDs)

	linkedCode := map[string][]byte{}
	var mu sync.Mutex
	var firstErr error

	workers := 8
	if len(rebuildIDs) < workers {
		workers = len(rebuildIDs)
	}
	jobs := make(chan int, len(rebuildIDs))
	for _, gid := range rebuildIDs {
		jobs <- gid
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for gid := range jobs {
				g := groups[gid]
				code, bErr := emitLinkedGroup(rawDir, g, groups, groupOf, chunks, memberPrefix, externalMembers[gid])
				mu.Lock()
				if bErr != nil && firstErr == nil {
					firstErr = bErr
				} else if bErr == nil {
					linkedCode[g.head] = code
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	// 6. Atomically update nnDir: remove absorbed chunks, write linked groups.
	surviving := map[string]bool{}
	for _, g := range groups {
		surviving[g.head] = true
	}
	for name := range chunks {
		if !surviving[name] {
			_ = os.Remove(filepath.Join(nnDir, name))
		}
	}
	for head, code := range linkedCode {
		if err := os.WriteFile(filepath.Join(nnDir, head), code, 0o644); err != nil {
			return nil, fmt.Errorf("link: write %s: %w", head, err)
		}
	}

	// Recalculate exact post-link stats.
	for name := range surviving {
		if code, ok := linkedCode[name]; ok {
			stats.AfterBytes += int64(len(code))
		} else {
			stats.AfterBytes += int64(len(rawContents[name]))
		}
		stats.AfterChunks++
	}
	stats.EntryPreloads = computeEntryPreloads()
	return stats, nil
}

func emitLinkedGroup(
	rawDir string,
	g *linkGroup,
	groups map[int]*linkGroup,
	groupOf map[string]int,
	chunks map[string]*chunkNode,
	memberPrefix map[string]string,
	extMembers []string,
) ([]byte, error) {
	// Build virtual entry module for this linked group:
	// - Preserves exact original export names of g.head
	// - Re-exports externally-referenced absorbed members with collision-free prefixes
	var entry strings.Builder
	headNode := chunks[g.head]
	if len(headNode.exports) > 0 {
		hasDefault := false
		for _, ex := range headNode.exports {
			if ex == "default" {
				hasDefault = true
			}
		}
		fmt.Fprintf(&entry, "export * from %q;\n", "./"+g.head)
		if hasDefault {
			fmt.Fprintf(&entry, "export { default } from %q;\n", "./"+g.head)
		}
	} else {
		fmt.Fprintf(&entry, "import %q;\n", "./"+g.head)
	}

	for _, dm := range g.dynMembers {
		mn := chunks[dm]
		if len(mn.exports) == 0 {
			fmt.Fprintf(&entry, "import %q;\n", "./"+dm)
			continue
		}
		hasDefault := false
		for _, ex := range mn.exports {
			if ex == "default" {
				hasDefault = true
			}
		}
		fmt.Fprintf(&entry, "export * from %q;\n", "./"+dm)
		if hasDefault {
			fmt.Fprintf(&entry, "export { default } from %q;\n", "./"+dm)
		}
	}

	for _, m := range extMembers {
		pref := memberPrefix[m]
		mn := chunks[m]
		if len(mn.exports) == 0 {
			fmt.Fprintf(&entry, "import %q;\n", "./"+m)
			continue
		}
		var specs []string
		for _, ex := range mn.exports {
			specs = append(specs, fmt.Sprintf("%s as %s%s", ex, pref, ex))
		}
		fmt.Fprintf(&entry, "export { %s } from %q;\n", strings.Join(specs, ", "), "./"+m)
	}

	const shimNS = "nat-link-shim"
	linkerPlugin := api.Plugin{
		Name: "nat-chunk-linker",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `\.js$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if args.Namespace == shimNS {
					// Keep the target linked group external.
					return api.OnResolveResult{Path: args.Path, External: true}, nil
				}
				base := filepath.Base(args.Path)
				targetGID, known := groupOf[base]
				if !known {
					// Unknown / external asset path — keep external as-is.
					return api.OnResolveResult{Path: args.Path, External: true}, nil
				}
				// Dynamic imports ALWAYS stay external (preserve code-splitting boundaries).
				if args.Kind == api.ResolveJSDynamicImport {
					targetHead := groups[targetGID].head
					if strings.HasPrefix(args.Path, "/_nn/") {
						return api.OnResolveResult{Path: "/_nn/" + targetHead, External: true}, nil
					}
					return api.OnResolveResult{Path: "./" + targetHead, External: true}, nil
				}
				// Static import to a chunk inside THIS group -> bundle/inline it!
				if targetGID == g.id {
					return api.OnResolveResult{Path: filepath.Join(rawDir, base)}, nil
				}
				// Static import to a chunk in ANOTHER group:
				targetGroup := groups[targetGID]
				if base == targetGroup.head || memberPrefix[base] == "" {
					// Target is the head of another group or an unprefixed absorbed dynamic member (keeps original export names).
					if strings.HasPrefix(args.Path, "/_nn/") {
						return api.OnResolveResult{Path: "/_nn/" + targetGroup.head, External: true}, nil
					}
					return api.OnResolveResult{Path: "./" + targetGroup.head, External: true}, nil
				}
				// Target was absorbed into another group with a collision-free prefix -> virtual 1-line re-export shim!
				sideEffects := api.SideEffectsTrue
				if len(chunks[base].exports) > 0 {
					sideEffects = api.SideEffectsFalse
				}
				return api.OnResolveResult{
					Path:        base,
					Namespace:   shimNS,
					SideEffects: sideEffects,
				}, nil
			})

			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: shimNS}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				base := args.Path
				targetGroup := groups[groupOf[base]]
				pref := memberPrefix[base]
				mn := chunks[base]
				var shim strings.Builder
				if len(mn.exports) == 0 {
					fmt.Fprintf(&shim, "import %q;\n", "./"+targetGroup.head)
				} else {
					var specs []string
					for _, ex := range mn.exports {
						specs = append(specs, fmt.Sprintf("%s%s as %s", pref, ex, ex))
					}
					fmt.Fprintf(&shim, "export { %s } from %q;\n", strings.Join(specs, ", "), "./"+targetGroup.head)
				}
				contents := shim.String()
				return api.OnLoadResult{Contents: &contents, Loader: api.LoaderJS}, nil
			})
		},
	}

	res := api.Build(api.BuildOptions{
		Stdin: &api.StdinOptions{
			Contents:   entry.String(),
			ResolveDir: rawDir,
			Loader:     api.LoaderJS,
		},
		Bundle:            true,
		Splitting:         false,
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2020,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		Write:             false,
		Plugins:           []api.Plugin{linkerPlugin},
	})
	if len(res.Errors) > 0 {
		return nil, fmt.Errorf("link: bundle group %s: %s", g.head, res.Errors[0].Text)
	}
	if len(res.OutputFiles) == 0 {
		return nil, fmt.Errorf("link: group %s produced no output", g.head)
	}
	return res.OutputFiles[0].Contents, nil
}

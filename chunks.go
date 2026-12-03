package main

import (
	"encoding/json"
	"math"
	"math/bits"
	"sort"
)

const (
	SparseMapThreshold = 1024
	ChunkSize          = 32
	ChunkShift         = 5
	ChunkMask          = ChunkSize - 1
	ChunkCells         = ChunkSize * ChunkSize
)

// TileChunk stores one 32x32 spatial tile block for sparse large maps (>=1024).
// Untouched chunks are never allocated; their cells are generated deterministically
// from defaultTile(size, x, y).
type TileChunk struct {
	cx, cy int
	Tiles  [ChunkCells]Tile
}

type chunkRow struct {
	cy     int
	chunks []*TileChunk
}

func defaultTile(size, x, y int) Tile {
	fx := float64(x)
	s := float64(size) / 128.0
	wave := math.Sin(float64(y)/12.0) * 5.0
	if fx > 94.0*s+wave && fx < 102.0*s+wave {
		return Tile{Terrain: "water", Elevation: -1}
	}
	return Tile{Terrain: "land"}
}

func isDefaultTile(size, x, y int, t Tile) bool {
	return t == defaultTile(size, x, y)
}

func (w *World) IsSparse() bool {
	return w.Size >= SparseMapThreshold && len(w.Tiles) == 0
}

func (w *World) chunkStride() int {
	return (w.Size + ChunkSize - 1) >> ChunkShift
}

func (w *World) chunkKeyAndLocal(i int) (key, local int) {
	size := w.Size
	var x, y int
	if size > 0 && size&(size-1) == 0 {
		shift := uint(bits.TrailingZeros(uint(size)))
		x = i & (size - 1)
		y = i >> shift
	} else {
		x, y = i%size, i/size
	}
	cx, cy := x>>ChunkShift, y>>ChunkShift
	lx, ly := x&ChunkMask, y&ChunkMask
	return cy*w.chunkStride() + cx, (ly << ChunkShift) | lx
}

func (w *World) ActiveChunkCount() int {
	if !w.IsSparse() {
		return (w.Size / ChunkSize) * (w.Size / ChunkSize)
	}
	return len(w.chunks)
}

// TileAt returns the tile value at index i for both dense (<=512) and sparse (>=1024) maps.
func (w *World) TileAt(i int) Tile {
	if len(w.Tiles) > 0 {
		return w.Tiles[i]
	}
	if w.chunks != nil {
		key, local := w.chunkKeyAndLocal(i)
		if ch := w.chunks[key]; ch != nil {
			return ch.Tiles[local]
		}
	}
	return defaultTile(w.Size, i%w.Size, i/w.Size)
}

// TilePtr returns a pointer to the stored tile if dense or inside an allocated chunk,
// or nil if the cell is an untouched procedural default tile.
func (w *World) TilePtr(i int) *Tile {
	if len(w.Tiles) > 0 {
		return &w.Tiles[i]
	}
	if w.chunks == nil {
		return nil
	}
	key, local := w.chunkKeyAndLocal(i)
	if ch := w.chunks[key]; ch != nil {
		return &ch.Tiles[local]
	}
	return nil
}

// MutTile returns a mutable pointer to tile i, lazily allocating its 32x32 chunk on sparse maps.
func (w *World) MutTile(i int) *Tile {
	if len(w.Tiles) > 0 {
		return &w.Tiles[i]
	}
	if w.chunks == nil {
		w.chunks = map[int]*TileChunk{}
	}
	x, y := i%w.Size, i/w.Size
	cx, cy := x>>ChunkShift, y>>ChunkShift
	stride := w.chunkStride()
	key := cy*stride + cx
	ch := w.chunks[key]
	if ch == nil {
		ch = &TileChunk{cx: cx, cy: cy}
		baseX, baseY := cx<<ChunkShift, cy<<ChunkShift
		for ly := 0; ly < ChunkSize; ly++ {
			gy := baseY + ly
			if gy >= w.Size {
				break
			}
			row := ly << ChunkShift
			for lx := 0; lx < ChunkSize; lx++ {
				gx := baseX + lx
				if gx >= w.Size {
					break
				}
				ch.Tiles[row+lx] = defaultTile(w.Size, gx, gy)
			}
		}
		w.chunks[key] = ch
		w.chunkRowsDirty = true
	}
	return &ch.Tiles[((y&ChunkMask)<<ChunkShift)|(x&ChunkMask)]
}

func (w *World) ensureChunkRows() []chunkRow {
	if !w.chunkRowsDirty && w.chunkRows != nil {
		return w.chunkRows
	}
	if len(w.chunks) == 0 {
		w.chunkRows = nil
		w.chunkRowsDirty = false
		return nil
	}
	keys := make([]int, 0, len(w.chunks))
	for k := range w.chunks {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	stride := w.chunkStride()
	rows := make([]chunkRow, 0, len(keys))
	for start := 0; start < len(keys); {
		cy := keys[start] / stride
		end := start + 1
		for end < len(keys) && keys[end]/stride == cy {
			end++
		}
		chs := make([]*TileChunk, end-start)
		for idx := start; idx < end; idx++ {
			chs[idx-start] = w.chunks[keys[idx]]
		}
		rows = append(rows, chunkRow{cy: cy, chunks: chs})
		start = end
	}
	w.chunkRows = rows
	w.chunkRowsDirty = false
	return rows
}

// ForEachActiveTile visits every tile in dense maps or every tile inside allocated
// chunks in sparse maps, strictly in ascending global tile index order.
func (w *World) ForEachActiveTile(fn func(i int, t *Tile)) {
	if len(w.Tiles) > 0 {
		for i := range w.Tiles {
			fn(i, &w.Tiles[i])
		}
		return
	}
	if len(w.chunks) == 0 {
		return
	}
	rows := w.ensureChunkRows()
	size := w.Size
	for _, r := range rows {
		baseY := r.cy << ChunkShift
		for ly := 0; ly < ChunkSize; ly++ {
			gy := baseY + ly
			if gy >= size {
				break
			}
			globalRow := gy * size
			localRow := ly << ChunkShift
			for _, ch := range r.chunks {
				baseX := ch.cx << ChunkShift
				maxLX := ChunkSize
				if baseX+maxLX > size {
					maxLX = size - baseX
				}
				base := globalRow + baseX
				tiles := &ch.Tiles
				for lx := 0; lx < maxLX; lx++ {
					fn(base+lx, &tiles[localRow+lx])
				}
			}
		}
	}
}

func (w *World) collectSparseTiles() map[int]Tile {
	out := map[int]Tile{}
	if len(w.chunks) == 0 {
		return out
	}
	stride := w.chunkStride()
	size := w.Size
	for key, ch := range w.chunks {
		cy, cx := key/stride, key%stride
		baseX, baseY := cx<<ChunkShift, cy<<ChunkShift
		for ly := 0; ly < ChunkSize; ly++ {
			gy := baseY + ly
			if gy >= size {
				break
			}
			localRow := ly << ChunkShift
			globalRow := gy * size
			for lx := 0; lx < ChunkSize; lx++ {
				gx := baseX + lx
				if gx >= size {
					break
				}
				t := ch.Tiles[localRow+lx]
				if !isDefaultTile(size, gx, gy, t) {
					out[globalRow+gx] = t
				}
			}
		}
	}
	return out
}

type worldAlias World

func (w World) MarshalJSON() ([]byte, error) {
	alias := worldAlias(w)
	if w.IsSparse() {
		alias.Tiles = nil
		alias.SparseTiles = w.collectSparseTiles()
	} else {
		alias.SparseTiles = nil
	}
	return json.Marshal(alias)
}

func (w *World) UnmarshalJSON(b []byte) error {
	var alias worldAlias
	if err := json.Unmarshal(b, &alias); err != nil {
		return err
	}
	*w = World(alias)
	if w.Size >= SparseMapThreshold && len(w.Tiles) == 0 {
		w.chunks = map[int]*TileChunk{}
		for i, t := range w.SparseTiles {
			if w.validTile(i) {
				*w.MutTile(i) = t
			}
		}
		w.SparseTiles = nil
	}
	return nil
}

// RoadLabel returns the road component id for tile i, or -1 if not a road.
func (a *Analysis) RoadLabel(i int) int {
	if a == nil {
		return -1
	}
	if len(a.RoadLabels) > 0 {
		if i >= 0 && i < len(a.RoadLabels) {
			return a.RoadLabels[i]
		}
		return -1
	}
	if a.SparseRoadLabels != nil {
		if c, ok := a.SparseRoadLabels[i]; ok {
			return c
		}
	}
	return -1
}

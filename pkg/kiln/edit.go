package kiln

import (
	"cmp"
	"fmt"
	"slices"
)

// A EditBuffer is a queue of edits to apply to a given byte slice.
type EditBuffer struct {
	old []byte
	q   []edit
}

// An edit records a single text modification: change the bytes in [start,end) to new.
type edit struct {
	start int
	end   int
	new   string
}

// cmpEdits sorts edits by start offset, breaking ties by end offset.
func cmpEdits(a, b edit) int {
	return cmp.Or(a.start-b.start, a.end-b.end)
}

// Edit returns a new buffer to accumulate changes to an initial data slice.
func Edit(old string) *EditBuffer {
	return EditBuf([]byte(old))
}

// EditBuf returns a new buffer to accumulate changes to an initial data slice.
func EditBuf(old []byte) *EditBuffer {
	return &EditBuffer{old: old}
}

// Insert inserts the new string at old[pos:pos].
func (b *EditBuffer) Insert(pos int, new string) {
	if pos < 0 || pos > len(b.old) {
		panic("invalid edit position")
	}
	b.q = append(b.q, edit{pos, pos, new})
}

// Delete deletes the text old[start:end].
func (b *EditBuffer) Delete(start, end int) {
	if end < start || start < 0 || end > len(b.old) {
		panic("invalid edit position")
	}
	b.q = append(b.q, edit{start, end, ""})
}

// Replace replaces old[start:end] with new.
func (b *EditBuffer) Replace(start, end int, new string) {
	if end < start || start < 0 || end > len(b.old) {
		panic("invalid edit position")
	}
	b.q = append(b.q, edit{start, end, new})
}

// Bytes returns a new byte slice containing the original data with the queued edits applied.
func (b *EditBuffer) Bytes() []byte {
	slices.SortStableFunc(b.q, cmpEdits)

	offset := 0
	var edited []byte
	for i, e := range b.q {
		if e.start < offset {
			e0 := b.q[i-1]
			panic(
				fmt.Sprintf("overlapping edits: [%d,%d)->%q, [%d,%d)->%q",
					e0.start, e0.end, e0.new,
					e.start, e.end, e.new,
				),
			)
		}
		edited = append(edited, b.old[offset:e.start]...)
		offset = e.end
		edited = append(edited, e.new...)
	}
	edited = append(edited, b.old[offset:]...)
	return edited
}

// String returns a string containing the original data with the queued edits applied.
func (b *EditBuffer) String() string {
	return string(b.Bytes())
}

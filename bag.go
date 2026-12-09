package logf

import (
	"context"
	"sync/atomic"
)

// maxCacheSlots is the maximum number of encoders whose output a single
// Bag caches. Typical setup: 1 encoder (JSON to file). Two entries provide
// headroom for a second destination (e.g., text to stderr). Further
// encoders encoding the same Bag work correctly but without caching.
const maxCacheSlots = 2

// bagCacheEntry is the encoded output of one Bag node for one encoder:
// data[:n] is the fragment, data[n:] the text encoder's group prefix
// after it, and groups the number of groups the chain opens.
type bagCacheEntry struct {
	slot   int
	data   []byte
	n      int32
	groups int32
}

func (e *bagCacheEntry) fragment() []byte { return e.data[:e.n] }

func (e *bagCacheEntry) prefix() []byte { return e.data[e.n:] }

// bagCache is an immutable snapshot of a Bag's cached encodings. Storing
// a new entry publishes a new snapshot, so readers never see a partially
// written entry.
type bagCache struct {
	n       int
	entries [maxCacheSlots]bagCacheEntry
}

// find returns the entry for slot, or nil. c may be nil.
func (c *bagCache) find(slot int) *bagCacheEntry {
	if c == nil {
		return nil
	}
	for i := 0; i < c.n; i++ {
		if c.entries[i].slot == slot {
			return &c.entries[i]
		}
	}
	return nil
}

// nextSlot is the global counter for encoder slot allocation.
// Slots are 1-based: 0 means "uninitialized / no caching".
var nextSlot atomic.Int64

// AllocEncoderSlot returns a unique 1-based slot index for an encoder to
// use with Bag.LoadCache and Bag.StoreCache. Call this once when you
// create an encoder — the slot lets the Bag cache encoded bytes per
// encoder so repeated encoding is nearly free.
//
// Each Bag caches the output of at most maxCacheSlots encoders. Encoders
// beyond that encode the Bag every time (graceful degradation — everything
// still works, just without the cache speedup).
func AllocEncoderSlot() int {
	return int(nextSlot.Add(1))
}

// Bag is an immutable, goroutine-safe linked list of Fields — the backbone
// of logf's zero-copy field accumulation. Every call to With or WithGroup
// creates a new node pointing to the parent in O(1) time with no field
// copies. The encoder walks the chain at encoding time, and results are
// cached per encoder so repeated encoding of the same Bag is essentially
// free.
type Bag struct {
	fields []Field
	parent *Bag
	group  string // group name; empty = no group
	seen   atomic.Bool
	cache  atomic.Pointer[bagCache]
}

// NewBag creates a root Bag node with the given fields. Most of the time
// you will not call this directly — Logger.With and logf.With handle Bag
// creation for you.
//
// The Bag keeps fs and the data that slice-backed fields point to (Bytes,
// ByteString, Strings, Ints on 64-bit platforms, Ints64, Floats64,
// Durations, Group) by reference, without copying. That data is read when
// an entry is encoded, and the built-in encoders may cache and reuse the
// result, so a later change to it may or may not show up in the output.
// Do not modify fs or that data after passing it here.
//
// Fields whose value is read while encoding (Object, Array, Inline, Error,
// NamedError, and Any when it does not convert the value on the spot, such
// as an error, a map or a pointer to a struct) keep the value they were
// given without deep-copying what it refers to, and encoding reads that
// state. The encoded output of a Bag may be cached and reused, so do not
// rely on such a value being read for every entry or a fixed number of
// times. Pass a value that changes in a field built at each log call
// instead. The value must also be safe to read from every goroutine that
// logs.
func NewBag(fs ...Field) *Bag {
	return &Bag{fields: fs}
}

// With returns a new Bag that includes the given additional fields. The
// original Bag is not modified — the new node simply points to the parent.
// O(1) time, zero copies: fs is kept by reference as in NewBag, so do not
// modify fs or the data its fields point to afterwards.
func (b *Bag) With(fs ...Field) *Bag {
	return &Bag{fields: fs, parent: b}
}

// WithGroup returns a new Bag that opens a named group. All fields added
// to descendant nodes via subsequent With calls will be logically nested
// under this group name when encoded (e.g., as a nested JSON object).
// The original Bag is not modified.
func (b *Bag) WithGroup(name string) *Bag {
	return &Bag{group: name, parent: b}
}

// Group returns the group name for this Bag node, or an empty string if
// it is a regular field node.
func (b *Bag) Group() string {
	if b == nil {
		return ""
	}
	return b.group
}

// Fields collects all fields across the entire Bag chain in parent-first
// order. This allocates a new slice when the chain has more than one node,
// so for hot-path encoding prefer walking OwnFields + Parent directly.
func (b *Bag) Fields() []Field {
	if b == nil {
		return nil
	}
	if b.parent == nil {
		return b.fields
	}

	// Count total fields.
	n := 0
	for node := b; node != nil; node = node.parent {
		n += len(node.fields)
	}

	// Collect in reverse (child→parent), then reverse to get parent-first.
	all := make([]Field, n)
	i := n
	for node := b; node != nil; node = node.parent {
		i -= len(node.fields)
		copy(all[i:], node.fields)
	}

	return all
}

// OwnFields returns only the fields stored directly in this Bag node,
// without walking up to parents. Useful for cache-aware encoding.
func (b *Bag) OwnFields() []Field {
	if b == nil {
		return nil
	}
	return b.fields
}

// Parent returns the parent Bag in the linked list, or nil if this is
// the root node.
func (b *Bag) Parent() *Bag {
	if b == nil {
		return nil
	}
	return b.parent
}

// LoadCache returns previously cached encoded bytes for the given encoder
// slot, or nil on a cache miss. Slot 0 (no caching) always returns nil.
func (b *Bag) LoadCache(slot int) []byte {
	if slot == 0 || b == nil {
		return nil
	}
	if e := b.cache.Load().find(slot); e != nil {
		return e.fragment()
	}
	return nil
}

// StoreCache saves encoded bytes for the given encoder slot so future
// Encode calls can skip re-encoding this Bag. Slot 0 (no caching) is a
// no-op, and so is a store when the Bag already caches maxCacheSlots
// encoders. The first stored value for a slot wins. data must not be
// modified after the call.
func (b *Bag) StoreCache(slot int, data []byte) {
	if slot == 0 || b == nil {
		return
	}
	b.storeEntry(bagCacheEntry{slot: slot, data: data, n: int32(len(data))})
}

// bagAction tells an encoder what to do with a field node.
type bagAction uint8

const (
	// bagEncode: encode the node and its parents; do not cache.
	bagEncode bagAction = iota
	// bagHit: write the cached fragment and restore the cached group state.
	bagHit
	// bagStore: encode the node and its parents, then call store.
	bagStore
)

// cached looks up the node's cache entry for slot and decides what the
// encoder does with the node. A node is cached only from its second
// encode on, counting encodes by any encoder, so a node encoded only
// once, such as one made by a per-call With and written by a single
// encoder, never allocates a cache entry. Once maxCacheSlots encoders
// are cached, any other encoder just encodes the node.
func (b *Bag) cached(slot int) (*bagCacheEntry, bagAction) {
	if slot == 0 {
		return nil, bagEncode
	}
	c := b.cache.Load()
	if e := c.find(slot); e != nil {
		return e, bagHit
	}
	if c != nil && c.n == maxCacheSlots {
		return nil, bagEncode
	}
	if !b.seen.Load() && !b.seen.Swap(true) {
		return nil, bagEncode
	}
	return nil, bagStore
}

// store caches fragment, the encoded node and its parents without the
// separator in front of it, together with the group state the encoder
// has after the fragment: prefix for the text encoder, groups opened.
// Both slices are copied.
func (b *Bag) store(slot int, fragment, prefix []byte, groups int) {
	data := make([]byte, len(fragment)+len(prefix))
	copy(data, fragment)
	copy(data[len(fragment):], prefix)
	b.storeEntry(bagCacheEntry{slot: slot, data: data, n: int32(len(fragment)), groups: int32(groups)})
}

// storeEntry publishes a snapshot with e added, unless the slot is already
// cached or the cache is full.
func (b *Bag) storeEntry(e bagCacheEntry) {
	for {
		old := b.cache.Load()
		if old.find(e.slot) != nil || old != nil && old.n == maxCacheSlots {
			return
		}
		c := &bagCache{}
		if old != nil {
			*c = *old
		}
		c.entries[c.n] = e
		c.n++
		if b.cache.CompareAndSwap(old, c) {
			return
		}
	}
}

// acceptFields writes the node's own fields to enc.
func (b *Bag) acceptFields(enc FieldEncoder) {
	for i := range b.fields {
		b.fields[i].Accept(enc)
	}
}

// HasField reports whether any node in the Bag chain contains a field with
// the given key. Walks the full chain from this node up to the root.
func (b *Bag) HasField(key string) bool {
	for node := b; node != nil; node = node.parent {
		for i := range node.fields {
			if node.fields[i].Key == key {
				return true
			}
		}
	}

	return false
}

type bagKey struct{}

// ContextWithBag returns a new context carrying the given Bag. This is
// the low-level API — most callers should use logf.With(ctx, fields...)
// instead, which handles Bag creation and chaining automatically.
func ContextWithBag(ctx context.Context, bag *Bag) context.Context {
	return context.WithValue(ctx, bagKey{}, bag)
}

// BagFromContext returns the Bag stored in the context, or nil if none
// was set. Safe to call on any context.
func BagFromContext(ctx context.Context) *Bag {
	bag, _ := ctx.Value(bagKey{}).(*Bag)

	return bag
}

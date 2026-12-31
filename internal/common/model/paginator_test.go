package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaginateSlice(t *testing.T) {
	items := []string{"a", "b", "c", "d", "e"}

	p := PaginateSlice(items, 2, 2)
	assert.Equal(t, []string{"c", "d"}, p.Items)
	assert.Equal(t, 2, p.Page)
	assert.Equal(t, 2, p.PageSize)
	assert.EqualValues(t, 5, p.TotalItems)
	assert.Equal(t, 3, p.TotalPages())
	assert.True(t, p.HasPrev())
	assert.True(t, p.HasNext())
	assert.Equal(t, 1, p.PrevPage())
	assert.Equal(t, 3, p.NextPage())
	assert.Equal(t, 2, p.Offset())
	assert.Equal(t, 2, p.Limit())

	p.Items[0] = "mutated"
	assert.Equal(t, "c", items[2])

	clamped := PaginateSlice(items, 99, 2)
	assert.Equal(t, 3, clamped.Page)
	assert.Equal(t, []string{"e"}, clamped.Items)
	assert.False(t, clamped.HasNext())
}

func TestPaginateOffset(t *testing.T) {
	items := []string{"a", "b", "c", "d"}

	first := PaginateOffset(items, -5, 2)
	assert.Equal(t, []string{"a", "b"}, first.Items)
	assert.False(t, first.HasPrev())
	assert.True(t, first.HasNext())
	assert.Equal(t, 0, first.PrevOffset())
	assert.Equal(t, 2, first.NextOffset())

	middle := PaginateOffset(items, 1, 2)
	assert.Equal(t, []string{"b", "c"}, middle.Items)
	assert.True(t, middle.HasPrev())
	assert.True(t, middle.HasNext())
	assert.Equal(t, 0, middle.PrevOffset())
	assert.Equal(t, 3, middle.NextOffset())

	last := PaginateOffset(items, 2, 2)
	assert.Equal(t, []string{"c", "d"}, last.Items)
	assert.True(t, last.HasPrev())
	assert.False(t, last.HasNext())

	past := PaginateOffset(items, 10, 2)
	assert.Nil(t, past.Items)
	assert.EqualValues(t, 4, past.TotalItems)
	assert.False(t, past.HasNext())

	all := PaginateOffset(items, 1, 0)
	require.Len(t, all.Items, 3)
	assert.False(t, all.HasNext())
}

func TestWithBounds(t *testing.T) {
	page, size := WithBounds(0, 500, 50, 200)
	assert.Equal(t, 1, page)
	assert.Equal(t, 200, size)

	page, size = WithBounds(3, 0, 50, 200)
	assert.Equal(t, 3, page)
	assert.Equal(t, 50, size)
}

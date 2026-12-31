package model

import (
	"math"
	"slices"
)

type Paginator[T any] struct {
	Items      []T   `json:"items"`
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalItems int64 `json:"total_items"`

	offset       int
	customOffset bool
}

func NewPaginator[T any](items []T, totalItems int64, page, pageSize int) Paginator[T] {
	p, s := normalizePage(page), normalizeSize(pageSize)
	return Paginator[T]{
		Items:      slices.Clone(items),
		Page:       p,
		PageSize:   s,
		TotalItems: max(totalItems, 0),
	}
}

func (p Paginator[T]) TotalPages() int {
	if p.TotalItems == 0 {
		return 0
	}
	return int(int64(math.Ceil(float64(p.TotalItems) / float64(max(p.PageSize, 1)))))
}

func (p Paginator[T]) HasPrev() bool {
	if p.customOffset {
		return p.offset > 0
	}
	return p.Page > 1 && p.TotalPages() > 0
}

func (p Paginator[T]) HasNext() bool {
	if p.customOffset {
		return int64(p.offset+len(p.Items)) < p.TotalItems
	}
	return p.Page < p.TotalPages()
}

func (p Paginator[T]) PrevPage() int {
	if !p.HasPrev() {
		return 1
	}
	return p.Page - 1
}

func (p Paginator[T]) NextPage() int {
	if !p.HasNext() {
		if tp := p.TotalPages(); tp > 0 {
			return tp
		}
		return 1
	}
	return p.Page + 1
}

func (p Paginator[T]) Offset() int {
	if p.customOffset {
		return p.offset
	}
	return (max(p.Page, 1) - 1) * max(p.PageSize, 1)
}

func (p Paginator[T]) Limit() int { return max(p.PageSize, 1) }

func (p Paginator[T]) PrevOffset() int {
	return max(0, p.Offset()-p.Limit())
}

func (p Paginator[T]) NextOffset() int {
	return p.Offset() + p.Limit()
}

func (p Paginator[T]) Empty() bool { return p.TotalItems == 0 }

func PaginateSlice[T any](all []T, page, pageSize int) Paginator[T] {
	p, s := normalizePage(page), normalizeSize(pageSize)
	n := len(all)
	if n == 0 {
		return Paginator[T]{Items: nil, Page: p, PageSize: s, TotalItems: 0}
	}
	start := (p - 1) * s
	if start >= n {
		totalPages := int(math.Ceil(float64(n) / float64(s)))
		if totalPages <= 0 {
			totalPages = 1
		}
		p = totalPages
		start = (p - 1) * s
	}
	end := min(start+s, n)
	return NewPaginator(all[start:end], int64(n), p, s)
}

func PaginateOffset[T any](all []T, offset, limit int) Paginator[T] {
	if offset < 0 {
		offset = 0
	}
	total := len(all)
	pageSize := limit
	if pageSize <= 0 {
		pageSize = max(total-offset, 1)
	}
	page := offset/pageSize + 1
	if offset >= total {
		return Paginator[T]{
			Items:        nil,
			Page:         page,
			PageSize:     pageSize,
			TotalItems:   int64(total),
			offset:       offset,
			customOffset: true,
		}
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return Paginator[T]{
		Items:        slices.Clone(all[offset:end]),
		Page:         page,
		PageSize:     pageSize,
		TotalItems:   int64(total),
		offset:       offset,
		customOffset: true,
	}
}

func WithBounds(page, size, defaultSize, maxSize int) (normalizedPage, normalizedSize int) {
	p := normalizePage(page)
	s := size
	if s <= 0 {
		s = defaultSize
	}
	s = normalizeSize(s)
	if maxSize > 0 && s > maxSize {
		s = maxSize
	}
	return p, s
}

func normalizePage(p int) int {
	if p < 1 {
		return 1
	}
	return p
}

func normalizeSize(s int) int {
	if s < 1 {
		return 1
	}
	return s
}

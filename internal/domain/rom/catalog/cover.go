package catalog

import "slices"

type Cover struct {
	data        []byte
	contentType string
}

func NewCover(data []byte, contentType string) Cover {
	return Cover{data: slices.Clone(data), contentType: contentType}
}

func (c Cover) Data() []byte {
	return slices.Clone(c.data)
}

func (c Cover) ContentType() string {
	return c.contentType
}

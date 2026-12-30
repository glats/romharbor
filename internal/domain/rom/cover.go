package rom

type Cover struct {
	data        []byte
	contentType string
}

func NewCover(data []byte, contentType string) Cover {
	return Cover{data: data, contentType: contentType}
}

func (c Cover) Data() []byte {
	return c.data
}

func (c Cover) ContentType() string {
	return c.contentType
}

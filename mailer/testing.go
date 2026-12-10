package mailer

import (
	"github.com/dkotik/mdsend"
	"github.com/dkotik/mdsend/internal"
	"github.com/dkotik/mdsend/media"
)

var mockMediaContraints = media.Constraints{
	Width:   100,
	Height:  100,
	Quality: 20,
}

func NewMockAttachment(name string) mdsend.Attachment {
	var b []byte
	switch name {
	case "cat_1":
		b = internal.Cat1
	case "cat_2":
		b = internal.Cat2
	case "cat_3":
		b = internal.Cat3
	case "cat_4":
		b = internal.Cat4
	default:
		panic("unknown mock attachment name")
	}

	attachment, err := mdsend.NewAttachment(b, mockMediaContraints)
	if err != nil {
		panic(err)
	}
	attachment.Name = name + ".jpg"
	return attachment
}

func NewInlineMockAttachment(name string) mdsend.Attachment {
	attachment := NewMockAttachment(name)
	attachment.ContentID = attachment.Hash + "@test.com"
	return attachment
}

package internal

import (
	_ "embed" // for images
)

var (
	//go:embed testdata/image/cat_1.jpg
	Cat1 []byte
	//go:embed testdata/image/cat_2.jpg
	Cat2 []byte
	//go:embed testdata/image/cat_3.jpg
	Cat3 []byte
	//go:embed testdata/image/cat_4.jpg
	Cat4 []byte
)

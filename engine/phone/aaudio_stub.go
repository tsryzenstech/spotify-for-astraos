//go:build !android

package output

import "errors"

func newAAudioOutput(*NewOutputOptions) (Output, error) {
	return nil, errors.New("AAudio is only on phones")
}

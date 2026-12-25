//go:build !(windows && (amd64 || arm64)) && !(darwin && !ios) && !(linux && !android && (amd64 || arm64 || loong64))

package spellcheck

import "errors"

func open() (system, error) { return nil, errors.ErrUnsupported }

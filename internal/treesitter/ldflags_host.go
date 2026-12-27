//go:build !cross

package treesitter

/*
#cgo LDFLAGS: -L${SRCDIR}/../../native/bridge/lib -ldiffmantic_grammars
*/
import "C"

//go:build cross

package treesitter

/*
#cgo linux,amd64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/linux_amd64 -ldiffmantic_grammars
#cgo linux,arm64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/linux_arm64 -ldiffmantic_grammars
#cgo darwin,amd64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/darwin_amd64 -ldiffmantic_grammars
#cgo darwin,arm64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/darwin_arm64 -ldiffmantic_grammars
#cgo windows,amd64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/windows_amd64 -ldiffmantic_grammars
*/
import "C"

package treesitter

/*
#cgo CFLAGS: -I${SRCDIR}/../../native/bridge/include -O3
#cgo linux,amd64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/linux_amd64
#cgo linux,arm64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/linux_arm64
#cgo darwin,amd64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/darwin_amd64
#cgo darwin,arm64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/darwin_arm64
#cgo windows,amd64 LDFLAGS: -L${SRCDIR}/../../native/bridge/lib/windows_amd64
#cgo darwin LDFLAGS: -lc++
#cgo !darwin LDFLAGS: -lstdc++
#cgo LDFLAGS: -L${SRCDIR}/../../native/bridge/lib -ldiffmantic_grammars
#include "bridge.h"
#include "../../native/bridge/src/bridge.c"

extern const TSLanguage* diffmantic_get_native_language(const char* name);

static uint32_t get_ts_lang_symbol_count(const void* ts_lang_ptr) {
    return ts_language_symbol_count((const TSLanguage*)ts_lang_ptr);
}

static const char* get_ts_lang_symbol_name(const void* ts_lang_ptr, uint16_t symbol_id) {
    return ts_language_symbol_name((const TSLanguage*)ts_lang_ptr, symbol_id);
}

static uint32_t get_ts_lang_field_count(const void* ts_lang_ptr) {
    return ts_language_field_count((const TSLanguage*)ts_lang_ptr);
}

static const char* get_ts_lang_field_name(const void* ts_lang_ptr, uint16_t field_id) {
    return ts_language_field_name_for_id((const TSLanguage*)ts_lang_ptr, field_id);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"unsafe"
)

type cachedLang struct {
	ptr     unsafe.Pointer
	symbols []string
}

var (
	nativeLangCache  = make(map[string]cachedLang)
	nativeFieldCache = make(map[unsafe.Pointer][]string)
	nativeLangMu     sync.RWMutex
)

func getLanguageSymbols(langName string) (unsafe.Pointer, []string, error) {
	if langName == "" {
		return nil, nil, errors.New("empty language name")
	}

	nativeLangMu.RLock()
	if entry, ok := nativeLangCache[langName]; ok {
		nativeLangMu.RUnlock()
		return entry.ptr, entry.symbols, nil
	}
	nativeLangMu.RUnlock()

	nativeLangMu.Lock()
	defer nativeLangMu.Unlock()

	if entry, ok := nativeLangCache[langName]; ok {
		return entry.ptr, entry.symbols, nil
	}

	ptr, err := GetNativeLanguage(langName)
	if err != nil || ptr == nil {
		return nil, nil, fmt.Errorf("native parser not available for %s: %w", langName, err)
	}

	symbols := NativeLanguageSymbols(ptr)
	nativeLangCache[langName] = cachedLang{ptr: ptr, symbols: symbols}
	return ptr, symbols, nil
}

// NodeLimitError is returned when a parsed CST exceeds the configured node limit.
type NodeLimitError struct {
	Count int
}

func (e *NodeLimitError) Error() string {
	return fmt.Sprintf("ast node count %d exceeded limit", e.Count)
}

// ParseWithLanguage parses source bytes for a given language name.
func ParseWithLanguage(src []byte, langName string) (*ASTNode, error) {
	ptr, symbols, err := getLanguageSymbols(langName)
	if err != nil {
		return nil, err
	}
	return parseWithNativeFlatBuffer(src, ptr, langName, symbols, 0)
}

// ParseWithNodeLimit parses source bytes for a given language name, aborting
// before Go AST ingestion if the native flat-buffer node count exceeds maxNodes.
func ParseWithNodeLimit(src []byte, langName string, maxNodes int) (*ASTNode, error) {
	ptr, symbols, err := getLanguageSymbols(langName)
	if err != nil {
		return nil, err
	}
	return parseWithNativeFlatBuffer(src, ptr, langName, symbols, maxNodes)
}

// ParseCST parses source bytes into flat Tree-sitter nodes and symbols for CST debugging dumps.
func ParseCST(src []byte, langName string) ([]FlatNode, []string, error) {
	ptr, symbols, err := getLanguageSymbols(langName)
	if err != nil {
		return nil, nil, err
	}
	if ptr == nil {
		return nil, nil, errors.New("nil native language pointer")
	}

	var srcPtr *C.uint8_t
	if len(src) > 0 {
		srcPtr = (*C.uint8_t)(unsafe.Pointer(&src[0]))
	}

	res := C.parse_to_flat_ast(
		srcPtr,
		C.size_t(len(src)),
		ptr,
	)
	if res.error_code != 0 {
		return nil, nil, fmt.Errorf("native flat tree-sitter parse failed (code %d)", int(res.error_code))
	}
	defer C.free_flat_ast(res)

	var nodes []FlatNode
	if res.node_count > 0 && res.nodes_ptr != nil {
		nodes = unsafe.Slice((*FlatNode)(unsafe.Pointer(res.nodes_ptr)), int(res.node_count))
	}

	return slices.Clone(nodes), symbols, nil
}

type FlatASTResult = C.FlatASTResult

// GetNativeLanguage retrieves the statically linked native Tree-sitter language for any of the 10 core languages (11 grammars).
func GetNativeLanguage(langName string) (unsafe.Pointer, error) {
	cName := C.CString(langName)
	defer C.free(unsafe.Pointer(cName))

	ptr := unsafe.Pointer(C.diffmantic_get_native_language(cName))
	if ptr == nil {
		return nil, fmt.Errorf("unsupported or unregistered native language: %s", langName)
	}
	return ptr, nil
}

// NativeLanguageSymbols returns the slice of symbol names defined by the native Tree-sitter language.
func NativeLanguageSymbols(tsLangPtr unsafe.Pointer) []string {
	if tsLangPtr == nil {
		return nil
	}
	count := int(C.get_ts_lang_symbol_count(tsLangPtr))
	symbols := make([]string, count)
	for i := range count {
		cName := C.get_ts_lang_symbol_name(tsLangPtr, C.uint16_t(i))
		if cName != nil {
			symbols[i] = C.GoString(cName)
		}
	}
	return symbols
}

// NativeLanguageFields returns cached, read-only field names indexed by native
// Tree-sitter field ID. Index zero is empty; a nil language pointer returns nil.
func NativeLanguageFields(tsLangPtr unsafe.Pointer) []string {
	if tsLangPtr == nil {
		return nil
	}
	nativeLangMu.RLock()
	fields, ok := nativeFieldCache[tsLangPtr]
	nativeLangMu.RUnlock()
	if ok {
		return fields
	}

	nativeLangMu.Lock()
	defer nativeLangMu.Unlock()
	if fields, ok := nativeFieldCache[tsLangPtr]; ok {
		return fields
	}

	count := int(C.get_ts_lang_field_count(tsLangPtr))
	fields = make([]string, count+1)
	for id := 1; id <= count; id++ {
		if name := C.get_ts_lang_field_name(tsLangPtr, C.uint16_t(id)); name != nil {
			fields[id] = C.GoString(name)
		}
	}
	nativeFieldCache[tsLangPtr] = fields
	return fields
}

func parseWithNativeFlatBuffer(src []byte, tsLangPtr unsafe.Pointer, langName string, symbols []string, maxNodes int) (*ASTNode, error) {
	if tsLangPtr == nil {
		return nil, errors.New("nil native language pointer")
	}

	if len(symbols) == 0 {
		symbols = NativeLanguageSymbols(tsLangPtr)
	}

	var srcPtr *C.uint8_t
	if len(src) > 0 {
		srcPtr = (*C.uint8_t)(unsafe.Pointer(&src[0]))
	}

	res := C.parse_to_flat_ast(
		srcPtr,
		C.size_t(len(src)),
		tsLangPtr,
	)

	if res.error_code != 0 {
		return nil, fmt.Errorf("native flat tree-sitter parse failed (code %d)", int(res.error_code))
	}

	// Release the C flat buffer on return, even if ingestion panics.
	defer C.free_flat_ast(res)

	if maxNodes > 0 && int(res.node_count) > maxNodes {
		return nil, &NodeLimitError{Count: int(res.node_count)}
	}

	var nodes []FlatNode
	if res.node_count > 0 && res.nodes_ptr != nil {
		nodes = unsafe.Slice((*FlatNode)(unsafe.Pointer(res.nodes_ptr)), int(res.node_count))
	}

	root := IngestFlatAST(nodes, symbols, NativeLanguageFields(tsLangPtr), src, langName)

	return root, nil
}

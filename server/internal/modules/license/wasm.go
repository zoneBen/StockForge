package license

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"github.com/emmansun/gmsm/sm3"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"stockforge/server/internal/licensekit"
)

const (
	sigilABIVersion = 1
	maxRequestSize  = 2 << 20
	maxResponseSize = 2 << 20
)

// wasmHost owns one Sigil core instance. The core is pure computation and is
// not concurrency-safe, so Invoke serialises calls.
type wasmHost struct {
	mu      sync.Mutex
	runtime wazero.Runtime
	module  api.Module
	memory  api.Memory
	alloc   api.Function
	invoke  api.Function
	free    api.Function
}

func newWasmHost(ctx context.Context, wasmBytes []byte, expectedSM3 string) (*wasmHost, error) {
	if expectedSM3 != "" {
		sum := sm3.Sum(wasmBytes)
		got := hex.EncodeToString(sum[:])
		if !strings.EqualFold(got, expectedSM3) {
			return nil, fmt.Errorf("sigil_core.wasm SM3 mismatch: expected %s, got %s", expectedSM3, got)
		}
	}
	config := wazero.NewRuntimeConfig().WithMemoryLimitPages(1024)
	runtime := wazero.NewRuntimeWithConfig(ctx, config)
	compiled, err := runtime.CompileModule(ctx, wasmBytes)
	if err != nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("compile sigil core: %w", err)
	}
	if len(compiled.ImportedFunctions()) != 0 {
		_ = compiled.Close(ctx)
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("sigil core must not import host functions")
	}
	module, err := runtime.InstantiateModule(ctx, compiled, wazero.NewModuleConfig())
	if err != nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("instantiate sigil core: %w", err)
	}
	host := &wasmHost{runtime: runtime, module: module, memory: module.Memory()}
	if host.memory == nil {
		host.Close(ctx)
		return nil, fmt.Errorf("sigil core has no exported memory")
	}
	versionFn := module.ExportedFunction("sigil_abi_version")
	if versionFn == nil {
		host.Close(ctx)
		return nil, fmt.Errorf("sigil core is missing sigil_abi_version")
	}
	version, err := versionFn.Call(ctx)
	if err != nil || len(version) != 1 || version[0] != sigilABIVersion {
		host.Close(ctx)
		return nil, fmt.Errorf("unsupported sigil core ABI: %v", version)
	}
	host.alloc = module.ExportedFunction("sigil_alloc")
	host.invoke = module.ExportedFunction("sigil_invoke")
	host.free = module.ExportedFunction("sigil_free")
	if host.alloc == nil || host.invoke == nil || host.free == nil {
		host.Close(ctx)
		return nil, fmt.Errorf("sigil core is missing alloc/invoke/free")
	}
	return host, nil
}

func (h *wasmHost) Close(ctx context.Context) {
	if h != nil && h.runtime != nil {
		_ = h.runtime.Close(ctx)
	}
}

func (h *wasmHost) Invoke(ctx context.Context, request []byte) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if len(request) == 0 || len(request) > maxRequestSize {
		return nil, fmt.Errorf("request size out of range")
	}
	allocated, err := h.alloc.Call(ctx, uint64(len(request)))
	if err != nil || len(allocated) != 1 {
		return nil, fmt.Errorf("sigil_alloc failed: %w", err)
	}
	requestPtr := uint32(allocated[0])
	if requestPtr == 0 {
		return nil, fmt.Errorf("sigil_alloc returned null")
	}
	if !h.memory.Write(requestPtr, request) {
		_, _ = h.free.Call(ctx, uint64(requestPtr), uint64(len(request)))
		return nil, fmt.Errorf("request does not fit in wasm memory")
	}

	packedValues, err := h.invoke.Call(ctx, uint64(requestPtr), uint64(len(request)))
	_, _ = h.free.Call(ctx, uint64(requestPtr), uint64(len(request)))
	if err != nil || len(packedValues) != 1 {
		return nil, fmt.Errorf("sigil_invoke failed: %w", err)
	}
	packed := packedValues[0]
	outPtr := uint32(packed >> 32)
	outLen := uint32(packed)
	if outPtr == 0 || outLen == 0 || outLen > maxResponseSize {
		return nil, fmt.Errorf("sigil core returned an invalid response buffer")
	}
	if uint64(outPtr)+uint64(outLen) > uint64(h.memory.Size()) {
		return nil, fmt.Errorf("sigil core response points outside memory")
	}
	out, ok := h.memory.Read(outPtr, outLen)
	if !ok {
		return nil, fmt.Errorf("failed to read sigil core response")
	}
	response := append([]byte(nil), out...)
	_, _ = h.free.Call(ctx, uint64(outPtr), uint64(outLen))
	return response, nil
}

// coreRequest is the Sigil verify request. State/quota fields stay null because
// StockForge only uses the stateless verify operation.
type coreRequest struct {
	Op         string             `json:"op"`
	LicenseHex string             `json:"license_hex"`
	Profile    licensekit.Profile `json:"profile"`
	Now        int64              `json:"now"`
}

// coreResponse is the Sigil response.
type coreResponse struct {
	OK       bool             `json:"ok"`
	Code     int              `json:"code"`
	Message  string           `json:"message"`
	License  *coreLicenseView `json:"license,omitempty"`
	Warnings []string         `json:"warnings,omitempty"`
	Detail   any              `json:"detail,omitempty"`
}

type coreLicenseView struct {
	LicenseID      string   `json:"license_id"`
	Product        string   `json:"product"`
	Modules        []string `json:"modules"`
	NotBefore      int64    `json:"not_before"`
	ExpiresAt      *int64   `json:"expires_at"`
	MachineMode    string   `json:"machine_mode"`
	MachineScoreBP int      `json:"machine_score_bp"`
}

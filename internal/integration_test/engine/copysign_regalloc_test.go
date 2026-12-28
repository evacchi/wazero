package adhoc

import (
	"context"
	_ "embed"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/internal/testing/require"
)

//go:embed testdata/copysign_regalloc.wasm
var copysignRegallocWasm []byte

// TestCopysignRegalloc is a regression test for an amd64 compiler bug where
// copysign modified its mask registers in place without declaring a def, so a
// spill of the sign mask reloaded a stale value and negated the result. See
// #2555.
func TestCopysignRegalloc(t *testing.T) {
	ctx := context.Background()
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig())
	defer r.Close(ctx)

	mod, err := r.Instantiate(ctx, copysignRegallocWasm)
	require.NoError(t, err)
	defer mod.Close(ctx)

	result, err := mod.ExportedFunction("f32").Call(ctx, api.EncodeF32(1.5))
	require.NoError(t, err)
	require.Equal(t, float32(1.5), api.DecodeF32(result[0]))

	result, err = mod.ExportedFunction("f64").Call(ctx, api.EncodeF64(2.5))
	require.NoError(t, err)
	require.Equal(t, 2.5, api.DecodeF64(result[0]))
}

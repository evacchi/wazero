//go:build openbsd_verify

package openbsd_verify

import (
	"fmt"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/internal/leb128"
	"github.com/tetratelabs/wazero/internal/testing/binaryencoding"
	"github.com/tetratelabs/wazero/internal/testing/require"
	"github.com/tetratelabs/wazero/internal/wasm"
)

const (
	loopExport = "loop"
	// codeOffsets is how many positions each loop is measured at, since
	// landing pads also shift alignment.
	codeOffsets = 8

	blockTypeEmpty = 0x40

	// Function indexes.
	leafFunc = 0
	loopFunc = 1

	// Locals of the loop function.
	counterLocal = 0
	accLocal     = 1
)

// callLeaf replaces the counter on the stack with leaf(counter), i.e. counter-1.
var callLeaf = []byte{wasm.OpcodeCall, leafFunc}

var callLeafIndirect = []byte{
	wasm.OpcodeI32Const, 0, // Table offset.
	wasm.OpcodeCallIndirect, 0, 0, // Type 0, table 0.
}

// decrement is the call-free equivalent of callLeaf.
var decrement = []byte{wasm.OpcodeI64Const, 1, wasm.OpcodeI64Sub}

// BenchmarkLoop reports ns per iteration of loops dominated by landing pads.
func BenchmarkLoop(b *testing.B) {
	for _, bc := range []struct {
		name       string
		body, step []byte
	}{
		{name: "call", step: callLeaf},
		{name: "call_indirect", step: callLeafIndirect},
		{name: "br_table", body: brTableBody(), step: decrement},
		{name: "control", step: decrement},
	} {
		for pad := 0; pad < codeOffsets; pad++ {
			b.Run(fmt.Sprintf("%s/pad=%d", bc.name, pad), func(b *testing.B) {
				r := wazero.NewRuntimeWithConfig(testCtx, wazero.NewRuntimeConfigCompiler())
				defer r.Close(testCtx)

				m, err := r.Instantiate(testCtx, loopModule(bc.body, bc.step, pad))
				require.NoError(b, err)
				f := m.ExportedFunction(loopExport)

				b.ResetTimer()
				_, err = f.Call(testCtx, uint64(b.N))
				require.NoError(b, err)
			})
		}
	}
}

// brTableBody jumps to one of four cases by counter%4. Each updates acc.
func brTableBody() []byte {
	const cases = 4

	code := []byte{wasm.OpcodeBlock, blockTypeEmpty} // Label for "done".
	for i := 0; i < cases; i++ {
		code = append(code, wasm.OpcodeBlock, blockTypeEmpty)
	}

	code = append(code,
		wasm.OpcodeLocalGet, counterLocal,
		wasm.OpcodeI32WrapI64,
		wasm.OpcodeI32Const, cases-1,
		wasm.OpcodeI32And,
		wasm.OpcodeBrTable, cases-1, 0, 1, 2, cases-1,
	)

	for i := byte(0); i < cases; i++ {
		code = append(code,
			wasm.OpcodeEnd,
			wasm.OpcodeLocalGet, accLocal,
			wasm.OpcodeI64Const, i+1,
			wasm.OpcodeI64Add,
			wasm.OpcodeLocalSet, accLocal,
			wasm.OpcodeBr, cases-1-i, // done
		)
	}
	return append(code, wasm.OpcodeEnd)
}

// loopModule encodes:
//
//	<pad global updates>
//	loop
//	  <body>
//	  counter = <step>(counter)
//	  br_if (counter != 0) loop
//	end
func loopModule(body, step []byte, pad int) []byte {
	var code []byte

	// Shifts the loop. Global writes are not optimized away.
	for i := 0; i < pad; i++ {
		code = append(code,
			wasm.OpcodeGlobalGet, 0,
			wasm.OpcodeI64Const, byte(i+1),
			wasm.OpcodeI64Add,
			wasm.OpcodeGlobalSet, 0,
		)
	}

	code = append(code, wasm.OpcodeLoop, blockTypeEmpty)
	code = append(code, body...)
	code = append(code, wasm.OpcodeLocalGet, counterLocal)
	code = append(code, step...)
	code = append(code,
		wasm.OpcodeLocalTee, counterLocal,
		wasm.OpcodeI64Eqz,
		wasm.OpcodeI32Eqz,
		wasm.OpcodeBrIf, 0,
		wasm.OpcodeEnd,
		wasm.OpcodeLocalGet, accLocal,
		wasm.OpcodeEnd,
	)

	leaf := append([]byte{wasm.OpcodeLocalGet, 0}, decrement...)
	leaf = append(leaf, wasm.OpcodeEnd)

	i64 := []wasm.ValueType{wasm.ValueTypeI64}

	return binaryencoding.EncodeModule(&wasm.Module{
		TypeSection:     []wasm.FunctionType{{Params: i64, Results: i64}},
		FunctionSection: []wasm.Index{0, 0},
		TableSection:    []wasm.Table{{Min: 1, Type: wasm.RefTypeFuncref}},
		GlobalSection: []wasm.Global{{
			Type: wasm.GlobalType{ValType: wasm.ValueTypeI64, Mutable: true},
			Init: wasm.NewConstantExpressionFromI64(0),
		}},
		ExportSection: []wasm.Export{{Name: loopExport, Type: wasm.ExternTypeFunc, Index: loopFunc}},
		ElementSection: []wasm.ElementSegment{{
			OffsetExpr: wasm.NewConstantExpressionFromI32(0),
			Init:       []wasm.ConstantExpression{wasm.NewConstantExpressionFromOpcode(wasm.OpcodeRefFunc, leb128.EncodeUint32(leafFunc))},
			Type:       wasm.RefTypeFuncref,
			Mode:       wasm.ElementModeActive,
		}},
		CodeSection: []wasm.Code{
			{Body: leaf},
			{Body: code, LocalTypes: i64},
		},
	})
}

package adhoc

import (
	"context"
	"fmt"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/internal/testing/binaryencoding"
	"github.com/tetratelabs/wazero/internal/testing/require"
	"github.com/tetratelabs/wazero/internal/wasm"
)

// icmpBandOps lists the integer comparisons in opcode order.
var icmpBandOps = []struct {
	name string
	eval func(xs, ys int64, xu, yu uint64) bool
}{
	{"eq", func(_, _ int64, x, y uint64) bool { return x == y }},
	{"ne", func(_, _ int64, x, y uint64) bool { return x != y }},
	{"lt_s", func(x, y int64, _, _ uint64) bool { return x < y }},
	{"lt_u", func(_, _ int64, x, y uint64) bool { return x < y }},
	{"gt_s", func(x, y int64, _, _ uint64) bool { return x > y }},
	{"gt_u", func(_, _ int64, x, y uint64) bool { return x > y }},
	{"le_s", func(x, y int64, _, _ uint64) bool { return x <= y }},
	{"le_u", func(_, _ int64, x, y uint64) bool { return x <= y }},
	{"ge_s", func(x, y int64, _, _ uint64) bool { return x >= y }},
	{"ge_u", func(_, _ int64, x, y uint64) bool { return x >= y }},
}

// TestIcmpBandZero is a regression test for a compiler bug where icmp(band, 0)
// fused into one flag-setting instruction got the wrong result for unsigned or
// operand-swapped conditions. See #2620.
func TestIcmpBandZero(t *testing.T) {
	types := []struct {
		name                string
		valueType           wasm.ValueType
		constant, and, base wasm.Opcode
	}{
		{"i32", wasm.ValueTypeI32, wasm.OpcodeI32Const, wasm.OpcodeI32And, wasm.OpcodeI32Eq},
		{"i64", wasm.ValueTypeI64, wasm.OpcodeI64Const, wasm.OpcodeI64And, wasm.OpcodeI64Eq},
	}

	exportName := func(typ, op string, zeroLeft bool) string {
		return fmt.Sprintf("%s.%s/zeroLeft=%v", typ, op, zeroLeft)
	}

	m := &wasm.Module{}
	for i, typ := range types {
		m.TypeSection = append(m.TypeSection, wasm.FunctionType{
			Params:  []wasm.ValueType{typ.valueType, typ.valueType},
			Results: []wasm.ValueType{wasm.ValueTypeI32},
		})
		zero := []byte{typ.constant, 0}
		band := []byte{wasm.OpcodeLocalGet, 0, wasm.OpcodeLocalGet, 1, typ.and}
		for j, op := range icmpBandOps {
			for _, zeroLeft := range []bool{true, false} {
				x, y := band, zero
				if zeroLeft {
					x, y = zero, band
				}
				var body []byte
				body = append(body, x...)
				body = append(body, y...)
				body = append(body,
					typ.base+wasm.Opcode(j),
					wasm.OpcodeIf, 0x7f, // (result i32)
					wasm.OpcodeI32Const, 1,
					wasm.OpcodeElse,
					wasm.OpcodeI32Const, 0,
					wasm.OpcodeEnd,
					wasm.OpcodeEnd,
				)
				m.ExportSection = append(m.ExportSection, wasm.Export{
					Name:  exportName(typ.name, op.name, zeroLeft),
					Type:  wasm.ExternTypeFunc,
					Index: wasm.Index(len(m.FunctionSection)),
				})
				m.FunctionSection = append(m.FunctionSection, wasm.Index(i))
				m.CodeSection = append(m.CodeSection, wasm.Code{Body: body})
			}
		}
	}
	bin := binaryencoding.EncodeModule(m)

	params := [][2]uint64{
		{5, 0xffffffff},
		{0, 0xffffffff},
		{5, 2},
		{0x80000000, 0xffffffff},
		{0x80000000_00000000, 0xffffffff_ffffffff},
	}

	ctx := context.Background()
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig())
	defer r.Close(ctx)

	mod, err := r.Instantiate(ctx, bin)
	require.NoError(t, err)

	for _, typ := range types {
		for _, op := range icmpBandOps {
			for _, zeroLeft := range []bool{true, false} {
				name := exportName(typ.name, op.name, zeroLeft)
				t.Run(name, func(t *testing.T) {
					for _, p := range params {
						a, b := p[0], p[1]
						if typ.valueType == wasm.ValueTypeI32 {
							a, b = uint64(uint32(a)), uint64(uint32(b))
						}

						unsigned := a & b
						signed := int64(unsigned)
						if typ.valueType == wasm.ValueTypeI32 {
							signed = int64(int32(unsigned))
						}
						want := op.eval(signed, 0, unsigned, 0)
						if zeroLeft {
							want = op.eval(0, signed, 0, unsigned)
						}

						res, err := mod.ExportedFunction(name).Call(ctx, a, b)
						require.NoError(t, err)
						// The upper 32 bits of an i32 result are unspecified.
						require.Equal(t, want, uint32(res[0]) == 1, "%#x & %#x", a, b)
					}
				})
			}
		}
	}
}

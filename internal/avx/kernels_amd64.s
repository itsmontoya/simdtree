//go:build !purego

#include "textflag.h"

// DI = key base, SI = live length, DX = node width, CX = query.
// BX is the physical lower-bound candidate, initially the missing index.
// R8 is the current node's first lane and R9 its live length.
#define INIT \
	MOVQ data+0(FP), DI; \
	MOVQ length+8(FP), SI; \
	MOVQ width+16(FP), DX; \
	MOVQ query+24(FP), CX; \
	MOVQ SI, BX; \
	XORQ R8, R8; \
	MOVQ CX, X0

// Bias both operands to preserve unsigned order in signed AVX2 comparisons.
#define VECTOR2x32 \
	VPXOR (R10), Y1, Y2; \
	VPCMPGTD Y2, Y0, Y2; \
	VMOVMSKPS Y2, AX

#define VECTOR2x64 \
	VPXOR (R10), Y1, Y2; \
	VPCMPGTQ Y2, Y0, Y2; \
	VMOVMSKPD Y2, AX

// Predicate 6 selects query > key in the unsigned domain.
#define VECTOR512x32 \
	VPCMPUD $6, (R10), Z0, K1; \
	KMOVW K1, AX

#define VECTOR512x64 \
	VPCMPUQ $6, (R10), Z0, K1; \
	KMOVW K1, AX

// Count strictly smaller live lanes in R12. Consume only whole vectors,
// then handle any short tail with unsigned scalar comparisons. The next
// starting lane is current + (current + slot + 1) * width.
#define SEARCH(scale, lanes, bytes, vector, load) \
node: \
	CMPQ R8, SI; \
	JAE done; \
	MOVQ SI, R9; \
	SUBQ R8, R9; \
	CMPQ R9, DX; \
	CMOVQHI DX, R9; \
	LEAQ (DI)(R8*scale), R10; \
	MOVQ R9, R11; \
	XORQ R12, R12; \
vectors: \
	CMPQ R11, $lanes; \
	JB tail; \
	vector; \
	POPCNTL AX, AX; \
	ADDQ AX, R12; \
	ADDQ $bytes, R10; \
	SUBQ $lanes, R11; \
	JMP vectors; \
tail: \
	TESTQ R11, R11; \
	JZ candidate; \
	load (R10), AX; \
	CMPQ AX, CX; \
	ADCQ $0, R12; \
	ADDQ $scale, R10; \
	DECQ R11; \
	JMP tail; \
candidate: \
	CMPQ R12, R9; \
	JAE child; \
	LEAQ (R8)(R12*1), BX; \
	load (DI)(BX*scale), AX; \
	CMPQ AX, CX; \
	JE done; \
child: \
	LEAQ 1(R8)(R12*1), R12; \
	IMULQ DX, R12; \
	ADDQ R12, R8; \
	JMP node; \
done: \
	VZEROUPPER; \
	MOVQ BX, index+32(FP); \
	RET

TEXT ·search2x32(SB), NOSPLIT, $0-40
	INIT
	VPBROADCASTD X0, Y0
	VPCMPEQD Y1, Y1, Y1
	VPSLLD $31, Y1, Y1
	VPXOR Y1, Y0, Y0
	SEARCH(4, 8, 32, VECTOR2x32, MOVL)

TEXT ·search2x64(SB), NOSPLIT, $0-40
	INIT
	VPBROADCASTQ X0, Y0
	VPCMPEQD Y1, Y1, Y1
	VPSLLQ $63, Y1, Y1
	VPXOR Y1, Y0, Y0
	SEARCH(8, 4, 32, VECTOR2x64, MOVQ)

TEXT ·search512x32(SB), NOSPLIT, $0-40
	INIT
	VPBROADCASTD X0, Z0
	SEARCH(4, 16, 64, VECTOR512x32, MOVL)

TEXT ·search512x64(SB), NOSPLIT, $0-40
	INIT
	VPBROADCASTQ X0, Z0
	SEARCH(8, 8, 64, VECTOR512x64, MOVQ)

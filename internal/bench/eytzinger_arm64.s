//go:build !purego

#include "textflag.h"

// n is the last live heap index. A left edge records a lower-bound candidate.
// The compared keys are unsigned, so LO chooses the right child when key < query.
#define STEP(load, scale) \
	load (R0)(R4<<scale), R5; \
	CMP R2, R5; \
	CSET LO, R5; \
	ADD R4<<1, R5, R4; \
	CMP R1, R4

// Check node <= n >> prefetch before shifting to keep the hint in the allocation.
#define PREFETCH(scale) \
	LSL R3, R4, R6; \
	ADD R6<<scale, R0, R7; \
	PRFM (R7), PLDL1KEEP

// Discard trailing right edges, then discard the last left edge.
// Each key occupies at least four bytes, so this shift is less than 64.
#define RETURN_NODE \
	MVN R4, R5; \
	RBIT R5, R5; \
	CLZ R5, R5; \
	ADD $1, R5; \
	LSR R5, R4, R4; \
	MOVD R4, node+32(FP); \
	RET

TEXT ·eytzingerSearch32(SB), NOSPLIT, $0-40
	MOVD data+0(FP), R0
	MOVD n+8(FP), R1
	MOVWU query+24(FP), R2
	MOVD prefetch+16(FP), R3
	MOVD $1, R4
	CBZ R1, done32
	CBNZ R3, setup32
	PCALIGN $16
plain32:
	STEP(MOVWU, 2)
	BLS plain32
	B done32
setup32:
	LSR R3, R1, R8
	PCALIGN $16
hint32:
	CMP R8, R4
	BHI descend32
	PREFETCH(2)
descend32:
	STEP(MOVWU, 2)
	BLS hint32
done32:
	RETURN_NODE

TEXT ·eytzingerSearch64(SB), NOSPLIT, $0-40
	MOVD data+0(FP), R0
	MOVD n+8(FP), R1
	MOVD query+24(FP), R2
	MOVD prefetch+16(FP), R3
	MOVD $1, R4
	CBZ R1, done64
	CBNZ R3, setup64
	PCALIGN $16
plain64:
	STEP(MOVD, 3)
	BLS plain64
	B done64
setup64:
	LSR R3, R1, R8
	PCALIGN $16
hint64:
	CMP R8, R4
	BHI descend64
	PREFETCH(3)
descend64:
	STEP(MOVD, 3)
	BLS hint64
done64:
	RETURN_NODE

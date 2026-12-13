//go:build !purego

#include "textflag.h"

// V0 broadcasts the query. Each true mask is -1, so subtracting it counts
// the matching lane in V3. A full vector is read only when enough lanes remain.
#define STEP32 \
	VLD1.P 16(R9), [V1.S4]; \
	VCMHI V1.S4, V0.S4, V2.S4; \
	VSUB V2.S4, V3.S4, V3.S4; \
	SUB $4, R10

#define STEP64 \
	VLD1.P 16(R9), [V1.D2]; \
	VCMHI V1.D2, V0.D2, V2.D2; \
	VSUB V2.D2, V3.D2, V3.D2; \
	SUB $2, R10

#define REDUCE32 \
	VADDV V3.S4, V3; \
	VMOV V3.S[0], R11

#define REDUCE64 \
	VADDP V3.D2, V3.D2, V3.D2; \
	VMOV V3.D[0], R11

#define TAIL(load, size) \
	load (R9), R14; \
	ADD $size, R9; \
	CMP R4, R14; \
	CINC LO, R11, R11; \
	SUBS $1, R10

TEXT ·slot32(SB), NOSPLIT, $0-32
	MOVD keys+0(FP), R9
	MOVD length+8(FP), R10
	MOVWU query+16(FP), R4
	MOVD ZR, R11
	CMP $4, R10
	BLO slotTail32
	VDUP R4, V0.S4
	VEOR V3.B16, V3.B16, V3.B16
slotVector32:
	STEP32
	CMP $4, R10
	BHS slotVector32
	REDUCE32
slotTail32:
	CBZ R10, slotDone32
slotScalar32:
	TAIL(MOVWU, 4)
	BNE slotScalar32
slotDone32:
	MOVD R11, slot+24(FP)
	RET

TEXT ·slot64(SB), NOSPLIT, $0-32
	MOVD keys+0(FP), R9
	MOVD length+8(FP), R10
	MOVD query+16(FP), R4
	MOVD ZR, R11
	CMP $2, R10
	BLO slotTail64
	VDUP R4, V0.D2
	VEOR V3.B16, V3.B16, V3.B16
slotVector64:
	STEP64
	CMP $2, R10
	BHS slotVector64
	REDUCE64
slotTail64:
	CBZ R10, slotDone64
slotScalar64:
	TAIL(MOVD, 8)
	BNE slotScalar64
slotDone64:
	MOVD R11, slot+24(FP)
	RET

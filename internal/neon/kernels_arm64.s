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

// The split comparison keeps one accumulator per vector in each 32-byte
// load. Combine the accumulators before processing any remaining lanes.
#define PAIR(lanes) \
	VLD1.P 32(R9), [V1.lanes, V2.lanes]; \
	VCMHI V1.lanes, V0.lanes, V1.lanes; \
	VCMHI V2.lanes, V0.lanes, V2.lanes; \
	VSUB V1.lanes, V3.lanes, V3.lanes; \
	VSUB V2.lanes, V4.lanes, V4.lanes

TEXT ·slotSplit32(SB), NOSPLIT, $0-32
	MOVD keys+0(FP), R9
	MOVD length+8(FP), R10
	MOVWU query+16(FP), R4
	MOVD ZR, R11
	CMP $4, R10
	BLO splitTail32
	VDUP R4, V0.S4
	VEOR V3.B16, V3.B16, V3.B16
	CMP $8, R10
	BLO splitSingle32
	VEOR V4.B16, V4.B16, V4.B16
splitPair32:
	PAIR(S4)
	SUB $8, R10
	CMP $8, R10
	BHS splitPair32
	VADD V4.S4, V3.S4, V3.S4
	CMP $4, R10
	BLO splitReduce32
splitSingle32:
	STEP32
splitReduce32:
	REDUCE32
splitTail32:
	CBZ R10, splitDone32
splitScalar32:
	TAIL(MOVWU, 4)
	BNE splitScalar32
splitDone32:
	MOVD R11, slot+24(FP)
	RET

TEXT ·slotSplit64(SB), NOSPLIT, $0-32
	MOVD keys+0(FP), R9
	MOVD length+8(FP), R10
	MOVD query+16(FP), R4
	MOVD ZR, R11
	CMP $2, R10
	BLO splitTail64
	VDUP R4, V0.D2
	VEOR V3.B16, V3.B16, V3.B16
	CMP $4, R10
	BLO splitSingle64
	VEOR V4.B16, V4.B16, V4.B16
splitPair64:
	PAIR(D2)
	SUB $4, R10
	CMP $4, R10
	BHS splitPair64
	VADD V4.D2, V3.D2, V3.D2
	CMP $2, R10
	BLO splitReduce64
splitSingle64:
	STEP64
splitReduce64:
	REDUCE64
splitTail64:
	CBZ R10, splitDone64
splitScalar64:
	TAIL(MOVD, 8)
	BNE splitScalar64
splitDone64:
	MOVD R11, slot+24(FP)
	RET

// R6 is the current node. R7 is its lane offset, R8 its live lane count, and
// R12/R13 hold the best candidate and its presence across child visits.
#define NODE(scale) \
	MUL R2, R6, R7; \
	SUB R7, R1, R8; \
	CMP R2, R8; \
	CSEL LO, R8, R2, R8; \
	ADD R7<<scale, R0, R9; \
	MOVD R8, R10; \
	MOVD ZR, R11

#define CANDIDATE(load, scale) \
	ADD R7, R11, R14; \
	load (R0)(R14<<scale), R12; \
	MOVD $1, R13; \
	CMP R4, R12

#define CHILD \
	ADD $1, R11; \
	MADD R6, R11, R5, R6; \
	CMP R3, R6

TEXT ·lowerBound32(SB), NOSPLIT, $0-45
	MOVD keys+0(FP), R0
	MOVD length+8(FP), R1
	MOVD width+16(FP), R2
	MOVD nodes+24(FP), R3
	MOVWU query+32(FP), R4
	ADD $1, R2, R5
	MOVD ZR, R6
	MOVD ZR, R12
	MOVD ZR, R13
	VDUP R4, V0.S4
node32:
	NODE(2)
	CMP $4, R10
	BLO nodeTail32
	VEOR V3.B16, V3.B16, V3.B16
nodeVector32:
	STEP32
	CMP $4, R10
	BHS nodeVector32
	REDUCE32
nodeTail32:
	CBZ R10, candidate32
nodeScalar32:
	TAIL(MOVWU, 4)
	BNE nodeScalar32
candidate32:
	CMP R8, R11
	BHS child32
	CANDIDATE(MOVWU, 2)
	BEQ done32
child32:
	CHILD
	BLO node32
done32:
	MOVW R12, value+40(FP)
	MOVB R13, ok+44(FP)
	RET

TEXT ·lowerBound64(SB), NOSPLIT, $0-49
	MOVD keys+0(FP), R0
	MOVD length+8(FP), R1
	MOVD width+16(FP), R2
	MOVD nodes+24(FP), R3
	MOVD query+32(FP), R4
	ADD $1, R2, R5
	MOVD ZR, R6
	MOVD ZR, R12
	MOVD ZR, R13
	VDUP R4, V0.D2
node64:
	NODE(3)
	CMP $2, R10
	BLO nodeTail64
	VEOR V3.B16, V3.B16, V3.B16
nodeVector64:
	STEP64
	CMP $2, R10
	BHS nodeVector64
	REDUCE64
nodeTail64:
	CBZ R10, candidate64
nodeScalar64:
	TAIL(MOVD, 8)
	BNE nodeScalar64
candidate64:
	CMP R8, R11
	BHS child64
	CANDIDATE(MOVD, 3)
	BEQ done64
child64:
	CHILD
	BLO node64
done64:
	MOVD R12, value+40(FP)
	MOVB R13, ok+48(FP)
	RET

//go:build !purego

#include "textflag.h"

// Broadcast each common separator to the independent queries in V0.
#define START \
 MOVD data+0(FP), R0; \
 MOVD src+8(FP), R1; \
 MOVD dst+16(FP), R2; \
 MOVD length+24(FP), R3; \
 VLD1 (R1), [V0.B16]; \
 VEOR V3.B16, V3.B16, V3.B16

TEXT ·root32(SB), NOSPLIT, $0-32
 START
loop32:
 MOVWU.P 4(R0), R4
 VDUP R4, V1.S4
 VCMHI V1.S4, V0.S4, V2.S4
 VSUB V2.S4, V3.S4, V3.S4
 SUBS $1, R3
 BNE loop32
 VST1 [V3.B16], (R2)
 RET

TEXT ·root64(SB), NOSPLIT, $0-32
 START
loop64:
 MOVD.P 8(R0), R4
 VDUP R4, V1.D2
 VCMHI V1.D2, V0.D2, V2.D2
 VSUB V2.D2, V3.D2, V3.D2
 SUBS $1, R3
 BNE loop64
 VST1 [V3.B16], (R2)
 RET

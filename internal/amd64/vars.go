package amd64

var (
	argRegs   = []string{"rcx", "rdx", "r8", "r9"}
	savedRegs = []string{"rbx", "rsi", "rdi", "r12", "r13", "r14", "r15", "rbp"}
	savedXMM  = []string{
		"xmm6",
		"xmm7",
		"xmm8",
		"xmm9",
		"xmm10",
		"xmm11",
		"xmm12",
		"xmm13",
		"xmm14",
		"xmm15",
	}
	aliases = map[string][3]string{
		"rax": {"al", "ax", "eax"},
		"rbx": {"bl", "bx", "ebx"},
		"rcx": {"cl", "cx", "ecx"},
		"rdx": {"dl", "dx", "edx"},
		"rsi": {"sil", "si", "esi"},
		"rdi": {"dil", "di", "edi"},
		"rbp": {"bpl", "bp", "ebp"},
	}
)

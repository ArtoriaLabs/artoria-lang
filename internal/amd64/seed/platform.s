# Only the Go seed uses this assembly. Native ATL emits the same primitives
# from its instruction set in src/compiler/amd64/platform.atl.
.intel_syntax noprefix
.text

# Called before subtracting a large frame from RSP. Touch each guard page
# without changing the argument registers, the stack or the size in RAX.
.globl atl_probe_stack
atl_probe_stack:
    lea r10, [rsp+8]
    mov r11, rax
.Lprobe:
    cmp r11, 4096
    jb .Llast
    sub r10, 4096
    test BYTE PTR [r10], 0
    sub r11, 4096
    jmp .Lprobe
.Llast:
    sub r10, r11
    test BYTE PTR [r10], 0
    ret

.globl atl_zero
.seh_proc atl_zero
atl_zero:
    push rdi
    .seh_pushreg rdi
    .seh_endprologue
    mov rdi, rcx
    mov rcx, rdx
    xor eax, eax
    rep stosb
    pop rdi
    ret
.seh_endproc

.globl atl_move
.seh_proc atl_move
atl_move:
    push rdi
    .seh_pushreg rdi
    push rsi
    .seh_pushreg rsi
    .seh_endprologue
    mov rdi, rcx
    mov rsi, rdx
    mov rcx, r8
    mov rax, rdi
    sub rax, rsi
    cmp rax, rcx
    jb .Lback
    rep movsb
    pop rsi
    pop rdi
    ret
.Lback:
    # Keep DF clear even if a copy faults.
    test rax, rax
    jz .Ldone
.Lbyte:
    dec rcx
    mov al, [rsi+rcx]
    mov [rdi+rcx], al
    jnz .Lbyte
.Ldone:
    pop rsi
    pop rdi
    ret
.seh_endproc

# The caller proves divisor > high before entering DIV. The two outputs
# of MUL and DIV share an instruction and cross the ABI in RAX and memory.
.globl atl_mul_wide
atl_mul_wide:
    mov rax, rcx
    mul rdx
    mov [r8], rdx
    ret

.globl atl_div_wide
atl_div_wide:
    mov rax, rdx
    mov rdx, rcx
    div r8
    mov [r9], rdx
    ret

.globl atl_leading_zeros
atl_leading_zeros:
    bsr rax, rcx
    jz .Lzero
    xor eax, 63
    ret
.Lzero:
    mov eax, 64
    ret

.globl atl_fetch_add
atl_fetch_add:
    lock xadd [rcx], rdx
    mov rax, rdx
    ret

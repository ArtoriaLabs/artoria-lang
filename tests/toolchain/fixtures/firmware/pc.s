# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

# Test ROM mapped at 0xf0000. Start one processor, identity-map the first
# 128 MiB and enter the ELF image in long mode. QEMU loads the segments.
.text
.code16
start:
	cli
	cld
	xorw %ax, %ax
	movw %ax, %es
	movw $0xf000, %ax
	movw %ax, %ds
	lgdtl descriptor - start
	movw $0x1000, %di
	movw $3072, %cx
	xorl %eax, %eax
	rep stosl
	movl $0x2003, %es:0x1000
	movl $0x3003, %es:0x2000
	movw $0x3000, %di
	movw $64, %cx
	movl $0x83, %eax
map_page:
	stosl
	addw $4, %di
	addl $0x200000, %eax
	loop map_page

	# CR4.PAE, OSFXSR, OSXMMEXCPT and EFER.LME
	movl $0x620, %eax
	movl %eax, %cr4
	movl $0x1000, %eax
	movl %eax, %cr3
	movl $0xc0000080, %ecx
	rdmsr
	orl $0x100, %eax
	wrmsr
	movl $0x80000013, %eax
	movl %eax, %cr0
	ljmpl $8, $(0xf0000 + long_mode - start)

.balign 8
gdt:
	.quad 0, 0x00af9a000000ffff, 0x00cf92000000ffff
descriptor:
	.word descriptor - gdt - 1
	.long 0xf0000 + gdt - start

.code64
long_mode:
	movw $16, %ax
	movw %ax, %ss
	movw %ax, %ds
	movw %ax, %es
	movabs $ENTRY, %rax
	jmp *%rax

# A firmware service with the ATL AMD64 calling convention.
.org 0x1000
put_byte:
	movb %cl, %al
	outb %al, $0xe9
	ret

.code16
.org 0xfff0
	ljmp $0xf000, $0
.org 0x10000

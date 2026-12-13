# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

@{
    go = @{
        Repository = 'golang/go'
        Paths = 'src', 'misc', 'lib'
    }
    'rust/rust' = @{
        Repository = 'rust-lang/rust'
        Paths = 'compiler', 'library', 'src/bootstrap', 'src/tools/miri', 'LICENSES'
    }
    'rust/llvm' = @{
        Repository = 'llvm/llvm-project'
        Paths = @(
            'llvm/include', 'llvm/lib', 'llvm/tools', 'llvm/utils/TableGen'
            'clang/include', 'clang/lib', 'clang/tools/driver'
            'lld/COFF', 'lld/Common', 'lld/ELF', 'lld/MachO', 'lld/MinGW', 'lld/include', 'lld/wasm'
            'compiler-rt/include', 'compiler-rt/lib', 'libunwind/include', 'libunwind/src'
            'libc/include', 'libc/src', 'libcxx/include', 'libcxx/src', 'libcxxabi/include', 'libcxxabi/src'
            'mlir/include', 'mlir/lib'
        )
    }
    'csharp/roslyn' = @{
        Repository = 'dotnet/roslyn'
        Paths = @(
            'src/Compilers/CSharp/Portable', 'src/Compilers/CSharp/csc'
            'src/Compilers/Core/Portable', 'src/Compilers/Shared', 'src/Compilers/Server'
            'src/Dependencies'
        )
    }
    'csharp/runtime' = @{
        Repository = 'dotnet/runtime'
        Paths = @(
            'src/coreclr', 'src/mono/mono', 'src/native/minipal', 'src/native/libs'
            'src/libraries/Common', 'src/libraries/System.Private.CoreLib'
            'src/libraries/System.Collections*', 'src/libraries/System.Linq*'
            'src/libraries/System.Memory', 'src/libraries/System.Numerics*'
            'src/libraries/System.Runtime*', 'src/libraries/System.Reflection*'
            'src/libraries/System.Text*', 'src/libraries/System.Threading*'
        )
    }
    'python/cpython' = @{
        Repository = 'python/cpython'
        Paths = @(
            'Grammar', 'Include', 'Lib', 'Modules', 'Objects', 'Parser', 'PC', 'Programs', 'Python'
            'Tools/cases_generator', 'Tools/jit', 'Tools/peg_generator'
        )
    }
    'swift/swift' = @{
        Repository = 'swiftlang/swift'
        Paths = 'include', 'lib', 'stdlib', 'SwiftCompilerSources', 'Runtimes', 'tools'
    }
    'java/jdk' = @{
        Repository = 'openjdk/jdk'
        Paths = @(
            'src/hotspot', 'src/java.base', 'src/java.compiler', 'src/jdk.compiler'
            'src/jdk.incubator.vector'
        )
    }
    'lean/lean4' = @{
        Repository = 'leanprover/lean4'
        Paths = 'src'
    }
    'wasm/wasmtime' = @{
        Repository = 'bytecodealliance/wasmtime'
        Paths = 'cranelift', 'crates', 'pulley', 'src', 'winch'
    }
    'allocators/mimalloc' = @{
        Repository = 'microsoft/mimalloc'
        Paths = 'include', 'src'
    }
}

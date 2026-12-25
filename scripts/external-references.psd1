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
    'cpp/abseil-cpp' = @{
        Repository = 'abseil/abseil-cpp'
        Paths = 'absl'
    }
    'cpp/highway' = @{
        Repository = 'google/highway'
        Paths = 'hwy'
    }
    'gnu/gcc' = @{
        Repository = 'gcc-mirror/gcc'
        Paths = @(
            'gcc', 'include', 'libcpp', 'libiberty', 'libgcc', 'libatomic', 'libgomp'
            'libquadmath', 'libdecnumber', 'libstdc++-v3/include', 'libstdc++-v3/libsupc++'
            'libstdc++-v3/src'
        )
        Exclude = 'testsuite/', 'ChangeLog*', 'po/', 'doc/', '*.texi'
        # GCC machine descriptions use the Markdown extension.
        Include = 'gcc/common.md', 'gcc/config/**/*.md'
    }
    'compilers/xla' = @{
        Repository = 'openxla/xla'
        Paths = 'xla'
        Exclude = 'benchmarks/', 'examples/', 'docs/'
    }
    'os/linux' = @{
        Repository = 'torvalds/linux'
        Paths = @(
            'arch', 'block', 'crypto', 'drivers', 'fs', 'include', 'init', 'io_uring'
            'ipc', 'kernel', 'lib', 'mm', 'net', 'rust', 'security', 'sound', 'usr', 'virt'
        )
        Exclude = '/drivers/video/logo/', '/net/wireless/certs/', '/drivers/gpu/drm/ci/', 'Documentation/'
        Include = 'kernel/time/timeconst.bc'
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
    'python/numpy' = @{
        Repository = 'numpy/numpy'
        Paths = 'numpy'
        Exclude = 'doc/', 'testing/'
    }
    'python/pandas' = @{
        Repository = 'pandas-dev/pandas'
        Paths = 'pandas', 'LICENSES'
        Exclude = '_testing/'
    }
    'python/pytorch' = @{
        Repository = 'pytorch/pytorch'
        Paths = 'aten', 'c10', 'torch', 'torchgen', 'functorch'
        Exclude = 'benchmarks/', 'examples/', 'docs/', 'testing/'
    }
    'python/scipy' = @{
        Repository = 'scipy/scipy'
        Paths = @(
            'scipy', 'LICENSES', 'subprojects/duccfft', 'subprojects/qhull_r'
            'subprojects/superlu', 'subprojects/cobyqa', 'subprojects/pyprima'
        )
    }
    'math/openblas' = @{
        Repository = 'OpenMathLib/OpenBLAS'
        Paths = @(
            '*.h', '*.c', 'GotoBLAS_00License.txt', 'driver', 'interface', 'kernel'
            'lapack', 'lapack-netlib/SRC', 'reference', 'relapack/inc', 'relapack/src'
        )
    }
    'math/sleef' = @{
        Repository = 'shibatch/sleef'
        Paths = 'include', 'src/arch', 'src/common', 'src/dft', 'src/gencoef', 'src/libm', 'src/quad'
    }
    'math/igraph' = @{
        Repository = 'igraph/igraph'
        Paths = 'include', 'src'
    }
    'math/xsf' = @{
        Repository = 'scipy/xsf'
        Paths = 'include'
    }
    'math/x86-simd-sort' = @{
        Repository = 'numpy/x86-simd-sort'
        Paths = 'src', 'lib'
    }
    'hashing/blake3' = @{
        Repository = 'BLAKE3-team/BLAKE3'
        Paths = 'c', 'src', 'reference_impl', 'build.rs'
    }
    'hashing/openssl' = @{
        Repository = 'openssl/openssl'
        Paths = 'crypto/sha', 'crypto/aes', 'crypto/modes', 'crypto/perlasm', 'include/openssl/sha.h', 'providers/implementations/digests/sha*.c'
    }
    'crypto/block-ciphers' = @{
        Repository = 'RustCrypto/block-ciphers'
        Paths = 'aes'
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

# Vendored MathArena parser

`matharena/parser.py` and `matharena/parse_manual.py` are copied from
[`eth-sri/matharena`](https://github.com/eth-sri/matharena) at commit
`d98156fa6782` (MIT, see `matharena/LICENSE`).

Only the answer extraction and sympy equivalence code is vendored. The upstream
package's full dependency set (vLLM, CUDA, web app, etc.) is intentionally not
installed.

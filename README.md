# recipes

The recipes we own, read by
[`go-zpkg/artifact`](https://github.com/go-zpkg/artifact). This describes
`artifact` v0.109.4 (the merge below changed at v0.90.0). This repository is
`artifact`'s compiled-in default overlay (`zpkg.go:75`, `:125`);
`ZPKG_RECIPES_OVERLAY` overrides it with another URL or directory, and the value
`none` turns the overlay off. `ZPKG_RECIPES` likewise overrides the pkgx pantry
underneath.

Where a project exists in both this tree and the pkgx pantry that `artifact`
reads, a recipe here that stands alone (it states its own versions,
distributable and build, or it states a `members` set, which exempts it from all
three) is used whole; otherwise it is merged over the pantry's recipe. The merge
is recursive, but only where both sides hold a map: a map-valued key such as
`dependencies` is merged key by key when the pantry's value is a map too, so a
pantry entry we do not restate survives (an overlay stating
`dependencies: {openssl.org: ^3}` over a pantry
`{openssl.org: ^1.1, zlib.net: ^1}` yields `{openssl.org: ^3, zlib.net: ^1}`).
Any other pairing replaces the pantry's value whole: a scalar or a list stated
here, and a key whose pantry value is not a map. An omitted key is inherited. A
project absent here is resolved from that pantry alone.

The hazard runs the other way from what one expects. Where the pantry's `build`
is a map (the usual case, see the table), an overlay `build` is merged into it
and silently inherits the pantry's `build.dependencies` and `build.env`
(`zpkg.go:410` names this: upstream's keys underneath "would hand a consumer
dependencies we never declared"); it replaces the pantry's `build` only where
that is not a map. Which
keys are maps is a property of the document `artifact` parses (a `package.yml`
is converted to HCL first, and the converter, not the pantry's author, chooses
block or attribute), so the examples below are measured with that parser by
`tools/readmecheck`, which CI runs: change a row without re-measuring it and the
test fails. Measured at the pantry commit below:

<!-- readmecheck:pantry-commit 34f6abf2309e0bcfdea1e5306272b8e486f7c892 -->
<!-- readmecheck:begin -->
| side | recipe | key | shape |
|---|---|---|---|
| pantry | `rust-lang.org` | `build` | map |
| pantry | `rust-lang.org` | `test` | list |
| pantry | `pandoc.org/crossref` | `test` | list |
| pantry | `elixir-lang.org` | `build` | string |
| pantry | `dotenvx.com` | `build` | list |
| pantry | `curl.se` | `dependencies` | map |
| pantry | `nvidia.com/cuda-cudart` | `-` | absent |
| ours | `nvidia.com/cuda-cudart` | `distributable` | absent |
| ours | `nvidia.com/cuda-cudart` | `sources` | absent |
| ours | `go-zpkg/base-toolchain` | `members` | map |
<!-- readmecheck:end -->

So `rust-lang.org` is the recursive case for `build` (a map on both sides) and
the replacing case for `test` (a list); `elixir-lang.org` and `dotenvx.com` are
pantry recipes whose `build` is not a map.

⛔ That fallback is the half that is going away, and it is why this repository
is no longer called `pantry-overlay`: we are no longer compatible with pkgx, the
sovereign recipe set is being written
([packages#420](https://github.com/go-zpkg/packages/issues/420),
[#431](https://github.com/go-zpkg/packages/issues/431)), and `pantry` was always
pkgx's word rather than ours. `overlay` describes a relationship to an upstream
that is being removed; `recipes` describes the contents, which stays true before
and after. Of these 437 recipes, 416 stand alone and are the part that is
already ours; the other 21 are still fragments (the list is `.fragments/`,
enforced by CI). Most of them resolve only because upstream's recipe sits
underneath, but not all: `nvidia.com/cuda-cudart` has no upstream recipe at all
(the pantry has no `nvidia.com` directory). For such a fragment `artifact`
returns our document whole. It states no `distributable` and no `sources`,
because its build script fetches `redistrib_{{version}}.json` and then
`cudart.tar.xz` itself, so no digest the recipe pins reaches those bytes. The
script does run `sha256sum -c -` on the archive, but against the sha256 printed
from `redistrib.json`, which the same host served in the same build (trust on
first use), and `redistrib.json` itself is checked by nothing. That is the one
recipe the `--max-script-fetches 1` ceiling in `.github/workflows/ci.yml` is
held open for (rationale: go-zpkg/zpkb#487); the ceiling counts fetches in
build scripts only (five recipes fetch from a test script, counted apart) and
keeps this one from growing without removing it.

⚠ Two names deliberately keep the old word, because they name somebody else's
thing: `PantryBase` (it *is* pkgx's pantry, compiled in) and the
`ZPKG_RECIPES_OVERLAY` *overlay* mechanism itself, which exists only for as long
as there is an upstream to sit over.

Two purposes.

**1. Correct stale dependency constraints** so `zpkm install` resolves the
closure that our published artifacts were actually built against — e.g. curl/wget/git
pin `openssl.org: ^1.1`, but openssl is now 3.x/4.x, so the upstream recipe is
unsatisfiable against the current registry.

**2. Carry recipes that exist only here.** A recipe the go-zpkg factory adds
through `packages/overrides/` (a creation patch) reaches the BUILD and nothing
else: `overrides/` is applied to the pantry checkout the factory builds from,
while a consumer resolving a closure reads the pantry over HTTP and gets a 404.

`kernel.org/linux` is the case that showed it. The artifact is published, signed
and attested — and `artifact.ResolveClosureFor` could not resolve it at all, so
the only way to install the kernel was to pick its version straight from the
registry and skip the closure walk. **A package published without a readable
recipe is half published.** Recipes created by an override belong here too.

BSD-3-Clause, © the go-zpkg authors.

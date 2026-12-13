# recipes

The recipes we own, consumed by
[`go-zpkg/artifact`](https://github.com/go-zpkg/artifact) via
`ZPKG_RECIPES_OVERLAY`. Where a project exists in both this tree and the pkgx
pantry that `artifact` reads, a recipe here that stands alone (its own versions,
distributable and build) is used whole; otherwise it is merged over the
pantry's recipe. The merge is recursive: a map-valued key (`dependencies`,
`build`, `test`) is merged key by key, so a pantry entry we do not restate
survives (an overlay stating `dependencies: {openssl.org: ^3}` over a pantry
`{openssl.org: ^1.1, zlib.net: ^1}` yields `{openssl.org: ^3, zlib.net: ^1}`);
a scalar or list key stated here replaces the pantry's value whole; an omitted
key is inherited. A project absent here is resolved from that pantry alone.

⛔ That fallback is the half that is going away, and it is why this repository
is no longer called `pantry-overlay`: we are no longer compatible with pkgx, the
sovereign recipe set is being written
([packages#420](https://github.com/go-zpkg/packages/issues/420),
[#431](https://github.com/go-zpkg/packages/issues/431)), and `pantry` was always
pkgx's word rather than ours. `overlay` describes a relationship to an upstream
that is being removed; `recipes` describes the contents, which stays true before
and after. Of these 437 recipes, 416 stand alone and are the part that is already ours;
the other 21 are still fragments (the list is `.fragments/`, enforced by CI).
Most of them resolve only because upstream's recipe sits underneath, but not
all: `nvidia.com/cuda-cudart` has no upstream recipe at all (the pantry has no
`nvidia.com` directory). For such a fragment `artifact` returns our document
whole, and since it states no `distributable` the result has no source to
fetch. Neither `.fragments/` nor the standalone gate detects this, because
they judge whether a recipe is standalone, never whether upstream carries it.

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

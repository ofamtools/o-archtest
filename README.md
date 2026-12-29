# o-archtest

Standard-library-only Go AST encapsulation linter and stripped-down `API.md` generator for the o-family.

- **Encapsulation checks:** zero exported fields on registered stateful structs, zero anonymous struct embedding, zero cross-receiver/free-func private field access, monotonic access-debt ratchets, library import boundaries, and process-start gates.
- **`cmd/apidoc`:** generates compact, zero-HTML `API.md` files for agents.

See [API.md](API.md) for the full exported surface.

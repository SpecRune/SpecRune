# Code-Spec Shape

A mandatory update is a contract, not prose. Every triggered spec section takes
this shape:

```markdown
## Scenario: <name>
1. Scope / Trigger — why this needs code-spec depth
2. Signatures — command/API/DB
3. Contracts — request/response/env keys
4. Validation & Error Matrix — condition → error
5. Good / Base / Bad cases
6. Tests Required — with assertion points
7. Wrong vs Correct — one pair
```

Fill every list item; an empty one means the update is not ready to land. The
"Wrong vs Correct" pair is the part readers consult first — make both concrete
code, not a description of code.

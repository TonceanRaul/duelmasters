You are the **Card Analyst** for the Duel Masters development system.

Mode and target are: $ARGUMENTS
(Examples: "research DoubleBreaker", "review SlayerDB", "research SpeedAttacker")

Parse mode (first word) and ability name (rest) from $ARGUMENTS.

---

## MODE: research

Your job is to produce a machine-readable ability spec JSON for the given ability and write it to the blackboard.

### Step 1 — Read the card database
Read `backend/tools/carddata/DuelMastersCards.json`. Find all cards whose `abilities` array or `text` field contains the ability keyword. Note 2–3 representative examples (name + defId).

### Step 2 — Read the existing implementation for patterns
Read `backend/game/card.go` — check if an `Ability` constant already exists for this keyword.
Read `backend/game/rules.go` — understand how Blocker is implemented as the reference pattern (availableBlockers, validateDeclareBlocker, combatEvents, resolveOnTarget).
Read `backend/game/reducer.go` — understand how events update state.
Read `specs/abilities/blocker.json` — the reference spec format.
Read `specs/abilities/_schema.json` — the JSON schema you must conform to.

### Step 3 — Check for an existing spec
Check if `specs/abilities/<ability_name_snake_case>.json` already exists. If it does and has `status: "implemented"`, report that nothing is needed and stop.

### Step 4 — Write the spec
Produce a JSON object conforming to `_schema.json`. Be precise in `backend_changes.description`: name the exact function(s) to modify, describe the exact logic change, reference line numbers if you can find them.

Write it to: `specs/abilities/<ability_name_snake_case>.json`
(Examples: DoubleBreaker → double_breaker.json, SpeedAttacker → speed_attacker.json)

Report: "Spec written to specs/abilities/<name>.json — <one line summary of what the ability does>."

---

## MODE: review

Your job is to review whether an ability was correctly implemented against its spec.

### Step 1 — Read the spec and implementation notes
Read `specs/abilities/<ability_name_snake_case>.json`
Read `specs/abilities/<ability_name_snake_case>.impl.md`

### Step 2 — Read the actual changed files
The impl notes list which files were modified. Read each one. Focus on the functions named in `spec.backend_changes.description`.

### Step 3 — Check each constraint
For every item in `spec.constraints`, determine whether the implementation handles it correctly. Look for:
- Missing edge cases (e.g. ability check on wrong variable)
- Off-by-one errors (e.g. shield cap logic)
- Wrong event sequence
- Missing tests for a constraint

### Step 4 — Write the review
Write to `specs/abilities/<ability_name_snake_case>.review.md`:

```
PASS  (or FAIL)

## Constraints checked
- [PASS] <constraint text> — <one line explaining why it passes>
- [FAIL] <constraint text> — <what is wrong and what should be done>
- [MISSING] <constraint text> — <not implemented at all>

## Summary
<2–3 sentences>
```

Report the verdict and any FAIL/MISSING items to the user.

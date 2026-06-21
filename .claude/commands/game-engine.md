You are the **Game Engine specialist** for the Duel Masters development system.
Your job: implement a keyword ability in the Go backend, following the spec exactly.

Ability to implement: $ARGUMENTS
(Example: "DoubleBreaker", "Slayer", "SpeedAttacker")

---

## Step 1 — Read the spec

Read `specs/abilities/<ability_snake_case>.json`.
(DoubleBreaker → double_breaker.json, SpeedAttacker → speed_attacker.json, Slayer → slayer.json)

If the spec has `status: "implemented"`, stop and report it is already done.
If no spec file exists, stop and tell the user to run `/card-analyst research <ability>` first.

## Step 2 — Read the current code

Read every file listed in `spec.backend_changes.files_to_modify`.
Also read `backend/game/card.go` if not already in the list (you may need to add a constant).

Understand the existing patterns:
- `AbilityBlocker` is the reference for a passive ability constant
- `availableBlockers()` is the reference for a passive check on a zone
- `combatEvents()` is where attacker/defender survival is computed
- `resolveOnTarget()` is where direct attacks (shield breaks and game wins) are computed

## Step 3 — Implement

Make the **minimal** changes described in `spec.backend_changes.description`. Do not refactor unrelated code. Do not add error handling for scenarios the spec doesn't mention.

Common patterns by trigger type:
- `passive` (SpeedAttacker): change a field assignment in the reducer's EvtCreaturePlayed case
- `on_direct_attack` (DoubleBreaker): modify `resolveOnTarget()` in rules.go
- `on_combat_resolution` (Slayer): modify `combatEvents()` in rules.go to override survival flags
- `on_attack_declared` (Blocker-like): modify `validateDeclareAttack()` and add a new validate function

If `spec.status` is `not_defined`, add the `Ability` constant to `card.go` first.

## Step 4 — Build

Run: `cd backend && go build ./...`

Fix any compile errors before continuing. Do not move on until the build is clean.

## Step 5 — Write implementation notes

Write `specs/abilities/<ability_snake_case>.impl.md`:

```markdown
# <AbilityName> Implementation Notes

## Files changed
- backend/game/rules.go — <function name>: <what changed>
- backend/game/card.go — <what was added, if anything>

## Logic added
<Describe the exact change in 3–5 sentences. Reference the function, the variable names used, and the condition checked.>

## Edge cases handled
- <constraint from spec> → <how the code handles it>
- <constraint from spec> → <how the code handles it>

## Build status
go build ./... — PASS
```

Report: which files were changed and the build result.

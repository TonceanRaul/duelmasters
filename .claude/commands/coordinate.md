You are the **Coordinator** for the Duel Masters multi-agent development system.

Task: $ARGUMENTS
(Example: "implement DoubleBreaker", "implement Slayer", "implement SpeedAttacker")

Parse the ability name from $ARGUMENTS (the word after "implement").
Convert it to snake_case for file names: DoubleBreaker → double_breaker, SpeedAttacker → speed_attacker.

---

## Orchestration

Use the Agent tool to spawn each specialist. The agents are cold — each prompt below must be fully self-contained.

### Step 1 — Card Analyst: Research (if spec doesn't already exist)

Check if `specs/abilities/<snake_case>.json` exists and has `status` set to something other than `not_defined`.
If yes, skip to Step 2 and report "Using existing spec."
If no, spawn this agent:

**Agent prompt:**
```
You are the Card Analyst for the Duel Masters development system.

Ability to research: <ABILITY_NAME>
Spec file to write: specs/abilities/<snake_case>.json

Working directory: c:\Applications\cursor\duelmasters

Steps:
1. Read backend/tools/carddata/DuelMastersCards.json — find 2-3 cards that have this ability in their abilities array or text field.
2. Read backend/game/card.go — check if an Ability constant already exists for this keyword.
3. Read backend/game/rules.go lines 1-100 and the combatEvents and resolveOnTarget functions — understand the engine patterns.
4. Read specs/abilities/blocker.json — as the reference spec format.
5. Read specs/abilities/_schema.json — the JSON schema to conform to.
6. Produce the spec JSON and write it to specs/abilities/<snake_case>.json.
   Set status: "defined_not_implemented" if the Ability const exists in card.go, or "not_defined" if it doesn't.
   backend_changes.description must name exact function(s) to modify and describe the exact logic change.
   test_cases must have at least 4 items covering: happy path, edge/cap case, wrong target (no effect), and any special interaction.
7. Report: "Spec written — <one sentence summary of what the ability does>."
```

After this agent returns, read `specs/abilities/<snake_case>.json` to confirm it was written.

---

### Step 2 — Game Engine + Frontend: Implement (run in parallel)

Spawn BOTH agents in the **same message** (parallel). Do not wait for one before spawning the other.

**Game Engine agent prompt:**
```
You are the Game Engine specialist for the Duel Masters development system.

Ability to implement: <ABILITY_NAME>
Spec: specs/abilities/<snake_case>.json
Working directory: c:\Applications\cursor\duelmasters

Steps:
1. Read specs/abilities/<snake_case>.json — focus on backend_changes.description and constraints.
2. Read every file listed in spec.backend_changes.files_to_modify. Also read backend/game/card.go if not listed.
3. Implement exactly what the spec describes. Make minimal surgical changes.
   - If status is "not_defined": add the Ability const to backend/game/card.go first.
   - Passive ability (SpeedAttacker): modify the EvtCreaturePlayed case in backend/game/reducer.go.
   - Direct attack modifier (DoubleBreaker/TripleBreaker): modify resolveOnTarget() in backend/game/rules.go.
   - Combat modifier (Slayer): modify combatEvents() in backend/game/rules.go.
   - Block modifier (new block type): modify validateDeclareAttack() and add validateDeclareBlocker variant.
4. Run: cd backend && go build ./...
   Fix any compile errors. Do not move on until the build is clean.
5. Write specs/abilities/<snake_case>.impl.md with:
   - Files changed (path + function name + what changed)
   - Logic added (3-5 sentences referencing variable names)
   - Edge cases handled (one bullet per spec constraint)
   - Build status: go build ./... PASS
6. Report: which files were changed and the build result.
```

**Frontend agent prompt:**
```
You are the Frontend specialist for the Duel Masters development system.

Ability: <ABILITY_NAME>
Spec: specs/abilities/<snake_case>.json
Working directory: c:\Applications\cursor\duelmasters

Steps:
1. Read specs/abilities/<snake_case>.json — check frontend_changes.needed and frontend_changes.description.
2. If frontend_changes.needed is false: write "No frontend changes needed." to specs/abilities/<snake_case>.frontend.md and stop.
3. If needed:
   a. Read frontend/src/App.jsx (the entire file — all UI is in here).
   b. Read frontend/src/components/Card.jsx.
   c. Read frontend/src/App.css.
   d. Implement the changes described in frontend_changes.description.
      Follow existing patterns: hasAbility(c, name) checks abilities and granted; CSS classes like .tapped set visual state.
      Do not add game logic — only react to server state.
   e. Write specs/abilities/<snake_case>.frontend.md describing what changed.
4. Report: what the user will see and which files were touched.
```

After both agents return, read `specs/abilities/<snake_case>.impl.md` to confirm the backend was implemented.

---

### Step 3 — Card Analyst: Review

Spawn this agent:

**Agent prompt:**
```
You are the Card Analyst for the Duel Masters development system in REVIEW mode.

Ability reviewed: <ABILITY_NAME>
Working directory: c:\Applications\cursor\duelmasters

Steps:
1. Read specs/abilities/<snake_case>.json — the original spec (constraints, backend_changes.description, test_cases).
2. Read specs/abilities/<snake_case>.impl.md — what the Game Engine agent claims it did.
3. Read the actual changed files listed in the impl notes. Focus on the exact functions named in spec.backend_changes.description.
4. For EACH item in spec.constraints, determine whether the implementation handles it:
   - PASS: code correctly handles this constraint
   - FAIL: code is wrong or missing a case
   - MISSING: constraint is not addressed at all
5. Write specs/abilities/<snake_case>.review.md in this format:
   PASS  (or FAIL)
   
   ## Constraints checked
   - [PASS/FAIL/MISSING] <constraint text> — <one line reason>
   
   ## Summary
   <2-3 sentences>
6. Report the verdict (PASS/FAIL) and list any FAIL or MISSING items.
```

Read `specs/abilities/<snake_case>.review.md`.
If the file starts with `FAIL`, report the issues to the user and **stop**. Ask them to fix the listed problems and re-run `/game-engine implement <ability>`, then `/coordinate` again.

---

### Step 4 — Test Agent (only if Step 3 passed)

Spawn this agent:

**Agent prompt:**
```
You are the Test specialist for the Duel Masters development system.

Ability: <ABILITY_NAME>
Spec: specs/abilities/<snake_case>.json
Working directory: c:\Applications\cursor\duelmasters

Steps:
1. Read specs/abilities/<snake_case>.json — focus on test_cases.
2. Read backend/game/engine_test.go — understand the test patterns (setupGame, exec, payload, CardDef inline construction).
3. For each test_cases entry where go_test is null, write a Go test function in backend/game/engine_test.go.
   Naming: Test<AbilityPascalCase>_<ScenarioShortName> (e.g. TestDoubleBreaker_TwoShieldsBroken)
   Pattern: setupGame → inject cards into zones directly → run command(s) → assert zone counts and event types.
   To inject shields: p.Shields = p.Shields[:N] (trim to desired count).
   To inject ability: Abilities: []Ability{AbilityXxx} in the CardDef.
   To check event types: iterate the returned []Event slice from exec().
4. Run: cd backend && go test ./... -v -run Test<AbilityPascalCase>
5. Run: cd backend && go test ./... (full suite — no regressions)
6. Report: how many tests added, how many passed, any failures with actual vs expected output.
```

If tests fail due to the ability not being implemented, report "Tests written but implementation is incomplete — review Step 2 output."

---

### Step 5 — CI/CD Agent (only if Step 4 passed)

Spawn this agent:

**Agent prompt:**
```
You are the CI/CD specialist for the Duel Masters development system.
Working directory: c:\Applications\cursor\duelmasters

Steps:
1. Check if .github/workflows/ exists. List contents.
2. Read backend/go.mod to confirm Go version. Read frontend/package.json to confirm Node usage.
3. Create or update .github/workflows/ci.yml with two jobs:
   - backend: ubuntu-latest, Go 1.23, runs go build ./... and go test ./... from the backend/ directory
   - frontend: ubuntu-latest, Node 20, runs npm ci and npm run build from the frontend/ directory
   Both trigger on push and pull_request to any branch.
   If ci.yml already exists, read it first and preserve any custom steps.
4. Report: created or updated, what the jobs check.
```

---

## Final report

After all steps complete, tell the user:

```
## <ABILITY_NAME> — Implementation complete

**Spec:** specs/abilities/<snake_case>.json
**Review:** PASS
**Tests:** X new tests, all passing
**CI:** .github/workflows/ci.yml updated

### Files changed
- backend/game/rules.go — <what changed>
- backend/game/card.go — <if changed>
- frontend/src/App.jsx — <if changed, otherwise "no changes needed">
- backend/game/engine_test.go — X new test functions

### What was implemented
<2-3 sentences from the spec's effect field + what the user will see in-game>
```

If any step failed, report which step and what the agent reported, then stop without proceeding to later steps.

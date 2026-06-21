# Duel Masters Multi-Agent Development System

This directory is the **blackboard** shared by all development agents. Agents communicate by reading and writing structured files here — no message bus, no network protocol.

## Directory layout

```
specs/
  abilities/
    _schema.json          ← JSON Schema that all ability specs must conform to
    blocker.json          ← Reference spec: Blocker (fully implemented)
    double_breaker.json   ← DoubleBreaker + TripleBreaker (defined, not yet implemented)
    slayer.json           ← Slayer (defined, not yet implemented)
    speed_attacker.json   ← SpeedAttacker (not yet defined or implemented)
    <name>.impl.md        ← Written by Game Engine agent after implementing
    <name>.frontend.md    ← Written by Frontend agent after its changes
    <name>.review.md      ← Written by Card Analyst in review mode (PASS/FAIL)
  tasks/
    queue.json            ← Coordinator's work queue
```

## Slash commands

| Command | Usage | What it does |
|---|---|---|
| `/coordinate` | `/coordinate implement DoubleBreaker` | Full pipeline: analyst → engine+frontend → review → tests → CI |
| `/card-analyst` | `/card-analyst research SpeedAttacker` | Research ability, write spec JSON |
| `/card-analyst` | `/card-analyst review SpeedAttacker` | Review implementation vs spec |
| `/game-engine` | `/game-engine implement DoubleBreaker` | Implement backend rules for a specced ability |
| `/frontend-agent` | `/frontend-agent implement SpeedAttacker` | Implement UI changes for a specced ability |
| `/test-agent` | `/test-agent DoubleBreaker` | Write and run Go tests from spec test_cases |
| `/ci-agent` | `/ci-agent` | Create/update GitHub Actions workflow |

## Ability pipeline (what `/coordinate` runs)

```
1. Card Analyst (research)  →  writes specs/abilities/<name>.json
2a. Game Engine             →  edits backend/game/*.go, writes <name>.impl.md
2b. Frontend Agent          →  edits frontend/src/*, writes <name>.frontend.md
        (2a and 2b run in parallel)
3. Card Analyst (review)    →  reads spec + impl notes + code diff, writes <name>.review.md
        if FAIL: coordinator stops and reports issues
4. Test Agent               →  writes tests to engine_test.go, runs go test ./...
        if FAIL: coordinator stops and reports failures
5. CI/CD Agent              →  creates/updates .github/workflows/test.yml
```

## Ability status reference

| Ability | Go constant | Status |
|---|---|---|
| Blocker | `AbilityBlocker` | ✅ Fully implemented |
| Double Breaker | `AbilityDoubleBreaker` | ⏳ Defined, awaiting impl |
| Triple Breaker | `AbilityTripleBreaker` | ⏳ Defined, awaiting impl |
| Slayer | `AbilitySlayer` | ⏳ Defined, awaiting impl |
| Shield Trigger | `AbilityShieldTrigger` | ⏳ Defined, awaiting impl |
| Attack Untapped | `AbilityAttackUntapped` | ⚠️ Defined + partially wired (rules hook exists, no card grants it yet) |
| Speed Attacker | `AbilitySpeedAttacker` | ❌ Not yet defined in card.go |

## Writing a new spec manually

1. Copy `specs/abilities/blocker.json` as a starting point
2. Conform to `_schema.json`
3. Set `status` to `defined_not_implemented` or `not_defined`
4. Fill in `backend_changes.description` with exact function names and what to change
5. Write `test_cases` with enough detail that the Test Agent can generate Go tests without reading any source

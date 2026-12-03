# Design: «Учить» — the asked form differs from the shown one; anchor label is back

Date: 2026-12-03. Bug fix.

## Problem
A user got `🎓 lay` / `Введите past:`, typed `laid`, and was marked wrong:
the word was `lie`, the anchor was its **past** `lay`, and the target was also
**past**, so the answer was the shown word itself.

Two causes:
1. `buildRound` picked anchor and target kinds independently, so they could be
   equal (1 in 3 rounds asked for the form already on screen).
2. Since 2026-06-29 the anchor has no form label, so `lay` (base of *lay*) and
   `lay` (past of *lie*) look the same. In `data/verbs.json` this is the only
   form shared by two verbs, but within a verb the label also tells
   `lit/lighted` (past) from `lit/lighted` (participle).

## Change
- `internal/service/learn.go` `buildRound`: target is drawn from the two kinds
  other than the anchor (`rng(2)`, skipping the anchor index) — uniform, never
  equal.
- `internal/bot/quiz.go` `learnPrompt`: anchor is rendered as
  `<value> (<kindLabel>)`, e.g. `🎓 lay (past)`. This reverts «Правка 2» of
  `2026-06-29-learn-mode0-and-anchor-label-design.md`.

## Tests
- `service/learn_target_test.go`: for every rng pair, target ≠ anchor; all 6
  pairs reachable.
- `bot/learn_anchor_label_test.go`: label for base/past/participle.
- Updated: `TestRenderLearnInputHasShowAndMenuOnly` (label expected),
  `TestBuildRoundPicksFormsOnly` (new rng mapping).

## Out of scope
Test flow, answer checking, choice options.

# Skill provenance

Attribution for every vendored skill that declares a licence. MIT and
Apache-2.0 both permit redistribution and both require the notice to travel
with the work, so this file exists to keep that obligation visible when the
skills are read through the symlink farm rather than in their own repos.

Each skill's own `SKILL.md` frontmatter carries the authoritative `license:`
and `author:` fields — never strip them. `tests/provenance_test.go` fails if a
licensed skill is missing from the table below.

Skills with no licence line are this repo's own work.

The "Writing code" rules in `config/claude/CLAUDE.md` and the review lenses in
`config/claude/agents/review-*.md` are this repo's own text, inspired by the
method of [ponytail](https://github.com/dietrichgebert/ponytail) (MIT): the reuse-first ladder, deletion over addition, and "no case, no
finding". No ponytail file is vendored.

| Skill | Licence | Author |
| ----- | ------- | ------ |
| `accessibility` | MIT | web-quality-skills |
| `branch-pr` | Apache-2.0 | gentleman-programming |
| `chained-pr` | Apache-2.0 | gentleman-programming |
| `cognitive-doc-design` | Apache-2.0 | gentleman-programming |
| `issue-creation-pro` | Apache-2.0 | gentleman-programming |
| `prs-pro` | Apache-2.0 | alvaroofernaandez |
| `react-19` | Apache-2.0 | gentleman-programming |
| `readme-guardian` | Apache-2.0 | gentleman-programming |
| `readme-portal` | Apache-2.0 | alvaroofernaandez |
| `skill-creator` | Apache-2.0 | gentleman-programming |
| `typescript` | Apache-2.0 | gentleman-programming |
| `work-unit-commits` | Apache-2.0 | gentleman-programming |

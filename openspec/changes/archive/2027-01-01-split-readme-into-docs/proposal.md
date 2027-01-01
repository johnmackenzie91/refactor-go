# Proposal

## Why

`README.md` is a single 159-line page that mixes what a new user needs (what the plugin is, what it requires, how to install it) with reference material on the guard, multi-module repositories, the helper's commands and plugin development. Splitting it lets new users get started from one short page and gives each reference topic its own page.

## What Changes

`README.md` is cut down to, in order:

- the title and existing CI badge
- the one-line pitch
- **Features**: the existing three bullets (CRAP + churn, mutation testing, hooks)
- **Requirements**: the existing three bullets
- **Install**, in three steps: add the marketplace, install the plugin, optionally install gremlins
- **Documentation**: a link to each page below, with a one-line description

Everything else moves to new pages under `docs/`:

| Page | Sections it takes from the README |
| --- | --- |
| `docs/usage.md` | Quick start steps 3–4 (find a target, refactor it, review and commit), "Skills and agents", "What happens during `/go-refactor:refactor`" |
| `docs/guard.md` | "How the guard works" |
| `docs/multi-module.md` | "Multi-module repos and custom builds" |
| `docs/helper.md` | "The helper", "Scripts: who runs them and when" |
| `docs/development.md` | "Try it locally", and the command that runs the helper's tests |
| `docs/limitations.md` | "Known limitations" |

The request names three sections to move: the guard, multi-module repos and the helper. The other rows follow from its description of what the README should contain, which leaves no place for those sections.

Text moves as it is. The only wording changes are headings, the Install steps, references to sections that have moved, and links between pages.

Out of scope: rewriting or correcting the moved text, the CI badge's GitHub URL, a docs site or generator, and any change to code, scripts, skills, hooks or manifests.

## Capabilities

### New Capabilities

None. This is a documentation-only change, so `.openspec.yaml` sets `skip_specs: true`.

### Modified Capabilities

None.

## Impact

- `README.md`: shortened.
- `docs/`: new folder with six Markdown pages.
- Existing links to README section anchors, such as `#how-the-guard-works`, will open the README without jumping to a section. Nothing in this repository uses them.
- `README.md` has an uncommitted edit from the archived `reword-gremlins-limitation` change. The split must carry the edited wording into `docs/limitations.md`. Committing that edit first keeps the two changes separate in history.
- No code, scripts, skills, hooks, manifests or CI are affected.

# Contributing

New mishaps, fixes to the script and bug reports are all welcome.

```bash
git clone https://github.com/navingamage/dogear && cd dogear
make test    # needs Chrome, Chromium, Edge or Brave
make demo
dogear demo --serve    # leaves both demo forms running to poke at
```

There are no dependencies beyond Go's standard library, and it should stay that
way.

## Where things are

| | |
|---|---|
| `internal/mishap` | fills in the form, stages each mishap and counts what is left |
| `internal/draft/keep.js` | the script that `dogear script` prints |
| `internal/chrome` | drives the browser over a pipe |
| `internal/demo` | two built-in forms, one forgetful and one that uses the script |
| `internal/report` | text, HTML and GitHub output |

## Adding a mishap

1. Add an entry to `mishaps` in `internal/mishap/mishap.go`. It gets a form that
   is already filled in, and has to leave the browser where the person would be.
2. Return `errSkip` with a reason when the page has nothing to try it on.
3. Say in `docs/mishaps.md` what the person is assumed to do next. That choice
   decides the result more than anything else.
4. Both demo forms run every mishap in the tests, and the one with the script
   has to keep every answer.

## Changing the script

`TestKeepScript` holds the awkward cases: rows that share a name, several
choices, questions added later, private answers, undo and expiry. Add yours
there. Whatever it saves may be read by the next person at a shared computer, so
new features should lean towards forgetting.

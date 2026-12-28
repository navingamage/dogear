# dogear

[![CI](https://github.com/navingamage/dogear/actions/workflows/ci.yml/badge.svg)](https://github.com/navingamage/dogear/actions/workflows/ci.yml)

Finds out how your form loses what people typed.

A housing application can take an hour. The person filling it in may be on a
borrowed laptop, on a phone at 4% battery, or writing down the worst day of
their life one sentence at a time. Then the page refreshes, or the session
expires, and all of it is gone. They do not report a bug. They give up.

`dogear` fills in your form in a real browser, lets something ordinary go wrong,
and counts the answers that are still there.

```
an ordinary form

  ✗ The page is refreshed                      lost 8 of 8 answers
  ✓ They follow a link, then press Back        kept
  ✗ The tab is closed and opened again         lost 8 of 8 answers
  ✗ The browser crashes, or the battery dies   lost 8 of 8 answers
  ✗ They leave one question blank and send it  lost 7 of 7 answers
  ✗ They press Clear instead of Send           lost 8 of 8 answers
  ✗ They switch the page to another language   lost 8 of 8 answers
  ✓ They turn the phone, or resize the window  kept
  ✓ The connection drops as they send it       kept
    reloading the error page sent them
  ✓ The server fails as they send it           kept
  ✗ They took too long and were signed out     lost 8 of 8 answers

  7 of 11 mishaps cost the person their answers.
```

`--html report.html` writes the same thing with pictures of the form before and
after:

![Report showing the filled-in form, then the empty form left after each mishap](docs/report.png)

## Install

```bash
go install github.com/navingamage/dogear/cmd/dogear@latest
```

Or take a ready-made program for macOS, Linux or Windows from
[Releases](https://github.com/navingamage/dogear/releases).

It needs Chrome, Chromium, Edge or Brave to be installed, and nothing else.

## Use

```bash
dogear demo                                   # two built-in forms, nothing to set up
dogear check localhost:3000/apply
dogear check localhost:3000/apply --cookie session=abc123      # behind a sign-in
dogear check localhost:3000/apply --only refresh,expired
dogear check localhost:3000/apply --step 3    # answer two steps, then test the third
```

If your page saves on a timer, tell `dogear` how long to wait after the last
answer with `--settle 5s`. The default is one second.

**This really submits the form, several times.** It refuses any address that is
not on your own machine or network unless you name the host with `--submit-to`.
Point it at a test copy.

## In CI

```yaml
- uses: navingamage/dogear@v0.1.0
  with:
    url: http://localhost:3000/apply
    args: --allow clear
```

Each loss is listed on the run and in its summary. Start your site in an earlier
step. `--allow` names the losses you accept for now, so the check can start today
and fail only for new ones.

Anywhere else, `check` exits 1 if anything was lost, or if answers or passwords
were left in the browser afterwards. `--json` prints the report for another
program.

## Keeping the answers

```bash
dogear script > public/keep.js
```

```html
<form data-keep> ... </form>
<script src="/keep.js" defer></script>
```

That is the second demo, so the test suite puts it through every mishap on each
run. It saves each answer as it is typed and puts them back when the page opens.

It copes with rows that share a name, lists with several choices, questions that
a script adds later, and forms drawn by React and similar frameworks. After
someone presses Clear, it offers to bring the answers back.

| On the form | |
|---|---|
| `data-keep="2"` | days to keep a draft, 7 when left empty |
| `data-keep-id="housing"` | share one draft between addresses, such as `/apply` and `/fr/apply` |
| `data-keep-words="..."` | the notices in your own words, four parts separated by a vertical bar |

On the page that confirms the form was received, load the script too and mark
any element with `data-keep-clear`. Without that, the answers stay on the
computer for up to seven days. `dogear` checks for exactly this mistake.

Think about who shares the computer before you use it. The script never saves
passwords, card details, files or anything inside `data-private`, and it shows a
notice with a button to remove what was kept. For a form about abuse or health,
keeping drafts on your server behind the person's own sign-in is the better
answer.

## The mishaps

| Id | What happens |
|---|---|
| refresh | the page is reloaded |
| back | they leave the page, then press Back |
| close | the tab is closed and the address opened again |
| crash | the page's process is killed, so nothing can be saved on the way out |
| mistake | one required question is left blank and the form is sent |
| clear | the button that empties the form is pressed by mistake |
| language | they follow a link marked with `hreflang` to the same page in another language |
| rotate | the window changes to the shape of a phone, upright and then on its side |
| offline | the connection drops during sending, then returns |
| broken | the server answers with a 503 |
| expired | the session cookie vanishes, they send, then sign in again |

Afterwards it sends the form properly and looks for answers or passwords left in
the browser's storage, and for a form that greets the next person with the last
person's answers.

[docs/mishaps.md](docs/mishaps.md) explains how each is staged and what it
assumes the person does next.

## What it cannot tell you

- **It tests one page at a time.** `--step` reaches the later pages of a longer
  form, and only the answers on that page are counted.
- **It answers what it can see.** File uploads, and questions that appear only
  after certain answers, are left alone.
- **It uses Chrome.** Safari and Firefox differ in what they put back by
  themselves after a refresh or a press of Back.
- **"Signed out" means the cookie went.** A site that keeps its session
  somewhere else needs checking by hand.

## Development

```bash
make test    # everything, against real Chrome
make lint    # gofmt and go vet
make demo    # build, then run both demo forms
```

[CONTRIBUTING.md](CONTRIBUTING.md) shows where things are and how to add a
mishap.

## Licence

MIT.

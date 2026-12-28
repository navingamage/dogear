# How the mishaps are staged

Each one runs in a browser context of its own. The form is filled in with real
key input, menus are set to something other than their first choice, and any
box can be ticked. Only answers that differ from what the form started with are
counted, so a default that comes back is never mistaken for a kept answer.

After the mishap, the page gets a second and a half to put things back. If
answers are still missing, `dogear` looks for a button offering to restore a
draft, presses it, and counts again.

## What the person is assumed to do next

The result depends on how people recover, so here is what is assumed.

**refresh, close, crash.** They open the same address again. A crash kills the
page's process, so code that saves in `beforeunload` or `visibilitychange` never
runs. That is what a flat battery does.

**back.** They press Back once. Chrome usually puts the answers back by itself,
even on pages sent with `Cache-Control: no-store`. Forms drawn by script often
lose them, because the fields do not exist yet when Chrome tries.

**mistake.** The first required text question is blanked and the browser's own
check is turned off, so the answer comes from your server. If the form is
accepted anyway the mishap is reported as not tried.

**offline, broken.** If the form is still on screen, nothing more is done. If an
error page took its place, they press Back. A dropped connection replaces the
form in Chrome's history, so there is nothing to go back to, and they press
Reload. Chrome asks before sending the answers again. If they say yes and the
server accepts, the answers count as kept.

**expired.** Every cookie is removed and the form is sent. If that lost the page,
the cookies are put back, which stands in for signing in again, and the form's
address is opened. A site that returns the person to a different address after
signing in may do better than this suggests.

## Warnings

When the browser asks "Leave site?" the prompt is accepted and the result is
marked with `!` in place of `✗`. It still counts as lost. A warning helps with a
careless click and does nothing for a crash.

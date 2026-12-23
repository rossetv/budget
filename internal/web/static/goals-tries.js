'use strict';
// What becomes of a save of a goal, from the press until the server has said. Neither part here touches the page.
{
  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

  // The saves of every sheet and button, one at a time. Each press has a token of its own and is sent once, and nothing
  // else is sent before the server has said of that token that it is held, or has made it void, which no copy still on
  // its way can undo. One press can wait for that.
  //
  // budget.goalTries({ send, settle, kept, newToken, young, wait, tell }, state)
  //   press(key, kind, ask, { guarded, what })   a save asked for: key is who asks and is told, kind what it is, ask what
  //                            is sent. guarded is for one that says what it was made from, which the server refuses
  //                            once that is no longer so. what tells apart those of a kind that all are to be stored: a
  //                            later one of the same key, kind and what replaces the earlier, and any other does not
  //   drop(key)                takes back a press of key's that has not been sent; says if one was waiting
  //   check()                  settles the try that is open, here or left by another page, and sends the press that
  //                            waits once none is; says if one is open
  //   answered(answer, why)    an answer that names a token and its state, whenever it comes and whatever was asked
  //   silent(token, why)       the time given to what was last asked about a token is up, or it failed without an answer
  //   open()                   the try that is open
  //   seen(token)              what was told of it has been on the page long enough to be read
  //   owe(kind)                a press that cannot be asked for yet. Gives what is called once it can be, which says if it
  //                            still is to be: a page that went meanwhile has left it to the next to tell of
  //   leave()                  the page is going: nothing it hears from now on is told, and what it told of too late to
  //                            be read is left to the next page
  //   back()                   it was only put aside, and is shown again
  // The ports: send(token, ask) and settle(token) ask the server, and each ends in answered or silent. kept has read(),
  // add({ token, kind }), drop(token) and back(all), which puts them before the others: the presses not known of yet, in
  // their order, for every page of this person's in this browser. One put back is known: nothing of it is on its way. young(token) says whether one of another page's may still be on its way, and wait(token) calls
  // check once it cannot be. tell(key, told) says what became of a press, key being null for one of another page's, or
  // one whose sheet has gone on to a press that does not replace it.
  // told has its token and kind, and state:
  //   held     the server has it: told.stored is what it stored, told.ask what was sent
  //   void     it is not stored and never will be
  //   unsure   the server cannot be asked; again when that was said before
  //   unsent   it waited for an older try and was never sent
  budget.goalTries = ({ send, settle, kept, newToken, young, wait, tell: say }, state = { open: null, next: null, said: [], gone: false }) => {
    const twin = (a, b) => a.key === b.key && same(a.ask, b.ask);
    const replaces = (later, one) => later.key === one.key && later.kind === one.kind && later.what === one.what;
    const isKept = (token) => kept.read().some((one) => one.token === token);
    // The end of a press can still be missed, by a page that goes as it says it.
    function tell(key, told) {
      if (told.state !== 'unsure') state.said.push({ token: told.token, kind: told.kind, known: true });
      say(key, told);
    }
    const unsent = ({ token, key, kind }, why) => tell(key, { state: 'unsent', token, kind, why });

    // Another page may be at one, or may have gone before it knew. One pressed after what waits here waits for that.
    function open() {
      const { open: was, next } = state;
      if (was && !was.key && was.phase !== 'settling' && !isKept(was.token)) state.open = null;
      if (!state.open) {
        const all = kept.read();
        const at = next ? all.findIndex((one) => one.token === next.token) : -1;
        const left = (at < 0 ? all : all.slice(0, at))[0];
        if (left) state.open = { ...left, key: null, ask: null, phase: 'theirs', told: false, passed: null };
      }
      return state.open;
    }

    function check() {
      const was = open();
      if (was?.phase === 'theirs' && !was.known && young(was.token)) wait(was.token);
      else if (was?.phase === 'theirs' || was?.phase === 'unsure') {
        was.phase = 'settling';
        settle(was.token);
      } else if (!was && state.next) {
        const { next } = state;
        state.next = null;
        state.open = { ...next, phase: 'out', told: false, passed: null };
        kept.add({ token: next.token, kind: next.kind });
        send(next.token, next.ask);
      }
      return !!state.open;
    }

    // Lets go of the press left with the open try, as its sheet has gone on to a later one.
    function overtaken(later) {
      const { open: was } = state;
      const { passed } = was;
      if (!passed) return;
      was.passed = null;
      kept.drop(passed.token);
      if (!twin(passed, was) && !replaces(later, passed)) unsent({ ...passed, key: null });
    }
    // Leaves a press with the try of its own sheet that is in doubt, which may still have held.
    function pass(press) {
      const was = state.open;
      overtaken(press);
      was.passed = press;
      if (twin(press, was)) kept.drop(press.token);
    }

    function press(key, kind, ask, { guarded = false, what = '' } = {}) {
      const asked = { token: newToken(), key, kind, ask, guarded, what };
      const was = state.open;
      if (state.next && key !== was.key) return unsent(asked);
      // The same again is the open one's to tell of, should the page go.
      if (!was || !twin(asked, was)) kept.add({ token: asked.token, kind });
      if (was?.key === key) overtaken(asked);
      if (state.next) {
        pass(asked);
        return tell(key, { state: 'unsure', token: was.token, kind });
      }
      state.next = asked;
      check();
    }

    function drop(key) {
      const { open: was, next } = state;
      if (was?.key === key && was.passed) {
        kept.drop(was.passed.token);
        was.passed = null;
      }
      if (next?.key !== key) return false;
      state.next = null;
      kept.drop(next.token);
      return true;
    }

    function answered(answer, why) {
      const was = state.open;
      if (state.gone || !was || answer.token !== was.token) return;
      const { next } = state;
      const { token, key, kind, ask } = was;
      const passed = next?.key !== key && was.passed;
      // Its own page has told of one that is kept no more.
      const known = !key && !isKept(token);
      state.open = null;
      kept.drop(token);
      if (was.passed) kept.drop(was.passed.token);
      if (answer.state === 'held') {
        // The figures are other than those a press that waits was made from. One that is guarded can go all the same.
        const goes = next?.guarded && !twin(next, was);
        if (next && !goes) {
          state.next = null;
          kept.drop(next.token);
        }
        if (!known) tell(key, { state: 'held', token, kind, ask, stored: answer.stored, answer });
        for (const left of [passed, !goes && next]) if (left && !twin(left, was)) unsent(left);
      } else if (!known) {
        // What its own sheet asked for since is told of there. One that it replaces is not told of again.
        const later = next?.key === key ? next : passed;
        const other = later && !replaces(later, was);
        if (other || next?.key !== key) tell(other ? null : key, { state: 'void', token, kind, why });
        if (other && passed) unsent(passed);
      }
      check();
    }

    function silent(token, why) {
      const was = state.open;
      if (state.gone || !was || token !== was.token) return;
      if (was.phase === 'out') {
        was.phase = 'unsure';
        return void check();
      }
      if (was.phase !== 'settling') return;
      const { next } = state;
      const own = next?.key === was.key;
      const again = was.told && !own;
      Object.assign(was, { phase: 'unsure', told: true });
      state.next = null;
      if (own) pass(next);
      else if (next) kept.drop(next.token);
      tell(was.key, { state: 'unsure', token, kind: was.kind, why, again });
      if (next && !own) unsent(next, why);
    }

    function seen(token) {
      const all = state.said;
      state.said = all.filter((one) => one.token !== token);
      return state.said.length < all.length;
    }
    function owe(kind) {
      const token = newToken();
      state.said.push({ token, kind, known: true });
      return () => seen(token);
    }

    function leave() {
      state.gone = true;
      if (state.said.length) kept.back(state.said);
      state.said = [];
    }

    // What was asked last may have ended unheard.
    function back() {
      state.gone = false;
      if (['out', 'settling'].includes(state.open?.phase)) silent(state.open.token);
      else check();
    }

    return { press, drop, check, answered, silent, open, seen, owe, leave, back, state };
  };

  // What one sheet makes of its saves: what counts as a press, and whether what is told is of what it holds.
  //
  // budget.goalSheet({ content, typed, press, drop, show }, state)
  //   takes(byEnter)     whether a submit is a press. After a try that failed the button may say something else, which has
  //                      to be read and pressed, so Enter in a field is none
  //   again()            the last ask where pressing now is asking for that one again, as while it is in doubt
  //   press(kind, ask)   sends it
  //   repeats()          whether what it holds is still what was tried, so that Retry would repeat that
  //   tell(told)         what goalTries says of its presses
  //   leave()            a question that is answered with no, or closed: nothing that still waits is to go
  //   free()             it stays open after a save, for the next
  // The ports: content() is all that it would send as things stand, whoever changed it, the page too. typed() is the same
  // for as long as the person changes nothing, whatever the page does. press(kind, ask) and drop() go to goalTries.
  // show(told) is given told with as added:
  //   saved    what it holds is stored, and plain says that this was never in doubt
  //   other    an older press of its own is stored, and not what the person has made of it since
  //   failed   what it holds is not stored, or may not be
  budget.goalSheet = ({ content, typed = content, press, drop, show }, state = { last: null, busy: false, mark: '', saved: false }) => {
    const repeats = () => !!state.mark && !!state.last && same(content(), state.last.content);
    return {
      state,
      takes: (byEnter) => !state.busy && !state.saved && !(byEnter && state.mark),
      again: () => (state.mark === 'unsure' && repeats() ? state.last.ask : null),
      repeats,
      press(kind, ask) {
        const doubt = state.mark === 'unsure';
        Object.assign(state, { last: { ask, content: content(), typed: typed(), doubt }, busy: true, mark: '' });
        press(kind, ask);
      },
      tell(told) {
        if (state.saved || (told.again && !state.busy)) return;
        if (told.state !== 'held') {
          Object.assign(state, { busy: false, mark: told.state });
          return show({ ...told, as: 'failed' });
        }
        const { last, mark } = state;
        const own = !!last && same(told.ask, last.ask);
        state.mark = '';
        // While it is out nobody can change the sheet, and what the page alone has redrawn never counts.
        if (own && (state.busy || same(typed(), last.typed) || same(content(), last.content))) {
          Object.assign(state, { busy: false, saved: true });
          const plain = mark !== 'unsure' && !last.doubt && !!told.answer?.after && !told.answer.replay;
          return show({ ...told, as: 'saved', plain });
        }
        // Another press of its own is still to be told of.
        if (own) state.busy = false;
        return show({ ...told, as: 'other' });
      },
      leave() {
        if (drop()) state.busy = false;
      },
      free: () => Object.assign(state, { last: null, busy: false, mark: '', saved: false }),
    };
  };
}

'use strict';
// What becomes of a save that adds a goal or moves its money, from the press until the server has said. The page has one
// such try open at a time. It is sent once, with a token of its own, and nothing else is sent before the server has
// said of that token that it is held, or has made it void, which no copy still on its way can undo.
//
// budget.goalTries({ send, settle, kept, newToken, tell }, state)
//   press(key, kind, ask)    a save asked for: key is who asks and is told, kind what it is, ask what is sent
//   check()                  settles the try that is open, here or from before the page was loaded; says if there is one
//   answered(answer, why)    an answer that names a token and its state, whenever it comes and whatever was asked
//   silent(token, why)       the time given to what was last asked about a token is up, or it failed without an answer
//   open()                   the try that is open
// The ports: send(token, ask) and settle(token) ask the server, and each ends in answered or silent. kept has read(),
// write(slot) and clear(token), what outlives the page: { token, kind }. tell(key, told) says what became of it, key
// being null for a try from before the page was loaded. told.state is
//   held     the server has it: told.stored is what it stored, told.ask what was sent
//   void     it is not stored and never will be
//   unsure   the server cannot be asked; again when that was said before
//   unsent   a press that waited for an older try was never sent
{
  budget.goalTries = ({ send, settle, kept, newToken, tell }, state = { open: null, next: null }) => {
    const same = (a, b) => a.key === b.key && JSON.stringify(a.ask) === JSON.stringify(b.ask);

    // Another tab of this person's may have kept one since.
    function open() {
      const slot = !state.open && kept.read();
      if (slot) state.open = { ...slot, key: null, ask: null, phase: 'unsure', told: false, passed: null };
      return state.open;
    }

    function check() {
      if (open()?.phase === 'unsure') {
        state.open.phase = 'settling';
        settle(state.open.token);
      }
      return !!state.open;
    }

    // Sends the press that waits, unless something is open: what settles that comes back here.
    function go() {
      if (check()) return;
      const { key, kind, ask } = state.next;
      const token = newToken();
      state.next = null;
      state.open = { token, kind, key, ask, phase: 'out', told: false, passed: null };
      kept.write({ token, kind });
      send(token, ask);
    }

    function press(key, kind, ask) {
      const asked = { key, kind, ask };
      const was = state.open;
      if (!state.next) {
        state.next = asked;
        go();
      } else if (key === was.key) {
        // Its own try may still have held.
        was.passed = asked;
        tell(key, { state: 'unsure', kind });
      } else tell(key, { state: 'unsent', kind });
    }

    function answered(answer, why) {
      const was = state.open;
      if (!was || answer.token !== was.token) return;
      const { next } = state;
      state.open = null;
      kept.clear(was.token);
      if (answer.state === 'held') {
        // The figures are other than those the press that waits was made from.
        state.next = null;
        tell(was.key, { state: 'held', kind: was.kind, ask: was.ask, stored: answer.stored, answer });
        const passed = next?.key !== was.key && was.passed;
        for (const left of [passed, next]) if (left && !same(left, was)) tell(left.key, { state: 'unsent', kind: left.kind });
        return;
      }
      // What its own sheet sends next takes its place, and is told of instead.
      if (!next || next.key !== was.key) tell(was.key, { state: 'void', kind: was.kind, why });
      if (next) go();
    }

    function silent(token, why) {
      const was = state.open;
      if (!was || token !== was.token || was.phase === 'unsure') return;
      if (was.phase === 'out') {
        was.phase = 'unsure';
        return void check();
      }
      const { next } = state;
      const again = was.told;
      Object.assign(was, { phase: 'unsure', told: true });
      state.next = null;
      if (next?.key === was.key) was.passed = next;
      tell(was.key, { state: 'unsure', kind: was.kind, why, again: again && next?.key !== was.key });
      if (next && next.key !== was.key) tell(next.key, { state: 'unsent', kind: next.kind, why });
    }

    return { press, check, answered, silent, open, state };
  };
}

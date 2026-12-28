'use strict';
// The piggy as a coach: its cap and whistle, what it holds up, and what it does about a purchase. Whatever it holds is
// part of its pose, so that a play cut short leaves nothing in its hooves.
{
  const { BITS, line, oval, shape } = PiggyArt;
  const { clamp, smooth } = Piggy;
  const { HATS, OUTFITS } = PiggyClothes;
  const TAU = Math.PI * 2;

  const part = (u, a, b) => clamp((u - a) / (b - a), 0, 1);
  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));
  const overshoot = (u) => 1 + 2.7 * (u - 1) ** 3 + 1.7 * (u - 1) ** 2;
  const n = (value) => (Math.abs(value) < 0.005 ? '0' : value.toFixed(2));

  // ---- its things

  const WHISTLE = `${line('M1.500-1.500H7.500', 3.4, '#a86f12')}${line('M1.500-1.500H7.500', 2.2, '#ffd166')}${oval(0, 0, 3.7, 3.7, '#a86f12')}${oval(0, 0, 3, 3, '#ffd166')}${oval(0.3, 0.2, 1.2, 1.2, '#7a4c08')}${line('M-1.900-1Q-1.200-2.200 0-2.300', 0.8, '#fff6d6')}`;
  HATS.coach = `
    <path d="M-13.500 1.500C-15-9-8.500-14 0-14S15-9 13.500 1.500Z" fill="#ef4b5f"/>
    <path d="M-7.800 1C-8.500-8-5.500-13.700 0-13.700S8.500-8 7.800 1Z" fill="#fff"/>
    ${line('M-11.500-4Q-10.500-9.500-7-11.700', 1.3, '#ffb0ba', 'opacity=".8"')}${oval(0, -14, 1.9, 1.1, '#c2263f')}
    ${oval(0, -6.300, 3.500, 3.500, '#d8921c')}${oval(0, -6.300, 2.800, 2.800, '#ffd166')}${line('M0-7.700V-4.900', 1, '#d8921c')}
    <path d="M-14.500 1.200Q0-5 14.500 1.200 18.500 5.200 15.500 6.200 0 1-15.500 6.200-18.500 5.200-14.500 1.200Z" fill="#c2263f"/>
    ${line('M-13.500 1.600Q0-3.600 13.500 1.600', 1, '#ff8a98', 'opacity=".9"')}`;
  OUTFITS.coach = { hat: 'coach', neck: `${line('M-10-4.500Q-5 .5 0 1Q5 .5 10-4.500', 1.500, '#2440b8')}<g transform="translate(0 2.500) scale(.720)">${WHISTLE}</g>` };

  const CARDS = { yellow: ['#ffd23f', '#a86f12'], red: ['#f0283f', '#fff'] };
  const card = `<rect x="-7.500" y="-10.500" width="15" height="21" rx="2.200" fill="#fff"/><rect data-c="fill" x="-6.500" y="-9.500" width="13" height="19" rx="1.500"/><g data-c="mark" transform="translate(-5 -5) scale(.5)" fill="none" stroke-width="2.200" stroke-linecap="round" stroke-linejoin="round"></g>`;
  // A clipboard with the bar of the page on it, and a box for each day still to come.
  const board = `<rect x="-14" y="-15" width="28" height="31" rx="3" fill="#8a5a34"/><rect x="-11.500" y="-11.500" width="23" height="25" rx="1.200" fill="#fffdf6"/>
    <rect x="-5" y="-17.500" width="10" height="5" rx="1.600" fill="#c9d0de"/>${oval(0, -15, 1.1, 1.1, '#6b7385')}
    <rect x="-9" y="-7" width="18" height="7.500" rx="2.500" fill="#dfe3ec"/><rect data-c="bar" x="-9" y="-7" width="18" height="7.500" rx="2.500" fill="#1d3fd1"/>
    <g fill="none" stroke="#5a6070" stroke-width="1.300"><rect x="-8.500" y="4.500" width="4.500" height="4.500" rx="1"/><rect x="-2.250" y="4.500" width="4.500" height="4.500" rx="1"/><rect x="4" y="4.500" width="4.500" height="4.500" rx="1"/></g>`;
  const arcs = (side) => line(`M${side * 3}-5Q${side * 6} 0 ${side * 3} 5M${side * 7.500}-8Q${side * 12} 0 ${side * 7.500} 8`, 1.8, '#fff');

  const Before = Piggy;
  window.Piggy = class CoachPiggy extends Before {
    constructor(box) {
      super(box);
      const root = this.svg.querySelector('[data-p=root]');
      const add = (art) => {
        const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
        g.innerHTML = art;
        g.style.display = 'none';
        root.append(g);
        return g;
      };
      this.kit_ = { coin: add(BITS.COIN), whistle: add(WHISTLE), card: add(card), board: add(board) };
      // The side it holds things up on, which is away from its words.
      this.hand = 1;
      this.dressed = null;
      this.paint();
    }

    // What it holds, where its hooves have it.
    paintProps(turn) {
      super.paintProps(turn);
      if (!this.kit_ || this.svg !== this.kit_.coin.ownerSVGElement) return;
      const { pose, kit_: kit, hand } = this;
      const place = (el, much, at) => {
        const display = much ? '' : 'none';
        if (el.style.display !== display) el.style.display = display;
        if (much) el.setAttribute('transform', at());
      };
      place(kit.coin, pose.coin, () => `translate(${n(pose.sway)} ${n(-37 - pose.coin * 7.500 - this.up + pose.nod)}) rotate(${n(pose.roll * 2)}) scale(${n(pose.coin * 2.3)})`);
      place(kit.whistle, pose.blow, () => `translate(${n(turn * 6 - 1)} ${n(-7 - this.up - this.stilts + pose.nod)}) rotate(${n(8 + Math.sin(this.t * 90) * 4 * pose.blow)}) scale(1.150)`);
      place(kit.card, pose.card, () => `translate(${n(hand * 28.5)} ${n(12 - pose.card * 48 - this.up)}) rotate(${n(hand * (7 + (pose.wag || 0)))}) scale(1.080)`);
      place(kit.board, pose.board, () => `translate(${n(hand * 29)} ${n(12 - pose.board * 34 - this.up)}) rotate(${n(hand * 5)}) scale(${n(1.08)})`);
      if (pose.board) {
        const bar = kit.board.querySelector('[data-c=bar]');
        bar.setAttribute('width', n(18 * pose.left));
        bar.setAttribute('fill', pose.left < 0.5 ? '#e0452a' : '#1d3fd1');
      }
    }

    paintClothes(turn) {
      super.paintClothes(turn);
      // The whistle is at its mouth, and not on its chest as well.
      if (this.pose.blow) this.parts.neck[0].style.display = 'none';
    }

    // The hoof on that side, up by so much.
    raise(much, dx = 13, dy = -21, tilt = 146) {
      const { hand } = this;
      this.pose.legs = [[0, 0], [0, 0], [0, 0], [0, 0]];
      this.pose.legs[hand > 0 ? 1 : 0] = [hand * dx * much, dy * much, -hand * tilt * much];
    }

    // Its cap drops onto its head, and after it is gone again.
    capOn() {
      return [
        this.do(() => {
          this.dressed ??= this.outfit;
          this.wear('coach');
          Object.assign(this, { hatH: 34, hatV: 0, face: 'open' });
        }),
        this.wait(0.36),
      ];
    }

    capOff() {
      return [
        this.do(() => {
          this.wear(this.dressed ?? 'bare');
          this.dressed = null;
          this.puff(1, -36);
        }),
        this.plain(),
      ];
    }

    // Standing still with something held up, it keeps its cap on.
    wear(name) {
      super.wear(this.stand ? 'coach' : name);
    }

    // Undressed too when something else takes it over.
    now(...acts) {
      if (this.dressed != null) {
        this.wear(this.dressed);
        this.dressed = null;
      }
      return super.now(...acts);
    }

    // Fits the plan: barely a nod.
    approve(say) {
      const f = (u) => (this.pose.nod = 4.200 * Math.sin(Math.PI * part(u, 0.1, 0.75)));
      return [this.do(say), this.act_(0.55, 'bliss', f), this.plain()];
    }

    whistle() {
      let blown = 0;
      const f = (u) => {
        const hard = swell(part(u, 0.18, 1), 0.12);
        this.pose.blow = Math.max(0.01, hard);
        this.pose.nod = -2.500 * smooth(part(u, 0, 0.18)) * (1 - part(u, 0.9, 1));
        this.pose.sq = 0.07 * hard;
        this.pose.shake = Math.sin(u * 120) * 0.7 * hard;
        this.pose.flush = 0.55 * hard;
        for (; blown < 4 && u > 0.2 + blown * 0.18; blown++) {
          for (const side of [-1, 1]) this.bit(arcs(side), { x: side * 25, y: -13, vx: side * 34, life: 0.42, s0: 0.6, s1: 1.15 });
        }
      };
      return this.act_(0.95, 'squint', f, () => (blown = 0));
    }

    // A card held up, with the picture of the category it is for.
    show_(colour, icon, say) {
      const [fill, ink] = CARDS[colour];
      const dress = () => {
        this.kit_.card.querySelector('[data-c=fill]').setAttribute('fill', fill);
        const mark = this.kit_.card.querySelector('[data-c=mark]');
        mark.setAttribute('stroke', ink);
        mark.innerHTML = kit.catIcon(icon).innerHTML;
        say?.();
      };
      const up = this.act_(0.24, 'cool', (u) => {
        this.pose.card = Math.max(0.01, overshoot(u));
        this.raise(overshoot(u));
        this.pose.roll = this.hand * -5 * smooth(u);
        this.pose.sq = 0.05 * smooth(u);
      }, dress);
      const holds = this.act_(1.9, 'cool', (u) => {
        this.pose.card = 1;
        const wag = Math.sin(TAU * 3 * part(u, 0.08, 0.5)) * (1 - part(u, 0.08, 0.5));
        this.pose.wag = wag * 9;
        this.raise(1);
        this.pose.roll = this.hand * -5;
        this.pose.sq = 0.05;
        this.lookAt = u > 0.55 ? [0, 3.500] : [0, 0];
      });
      const down = this.act_(0.18, 'cool', (u) => {
        this.pose.card = Math.max(0.01, 1 - u);
        this.raise(1 - u);
      });
      return [up, holds, down];
    }

    // Over a category's limit: the whistle, and a red card.
    foul(icon, say) {
      return [...this.capOn(), this.whistle(), ...this.show_('red', icon, say), ...this.capOff()];
    }

    // Set before a purchase that is huge: the coin for it does not come out by a hiccup.
    hiccup() {
      return this.huge ? this.heave() : super.hiccup();
    }

    heave() {
      const strains = this.act_(1.15, 'squint', (u) => {
        const tries = Math.abs(Math.sin(u * Math.PI * 3)) * (0.4 + 0.6 * u);
        this.pose.sq = -0.17 * tries;
        this.pose.shake = Math.sin(u * 130) * 1.3 * u;
        this.pose.flush = 0.95 * u;
        this.pose.coin = 0.12 + 0.6 * smooth(u) + 0.08 * tries;
        this.pose.legs = [[-4 * u, 0], [4 * u, 0], [-2 * u, 0], [2 * u, 0]];
      });
      const out = this.act_(0.62, 'wow', (u) => {
        const sway = Math.sin(u * TAU * 1.5) * (1 - u * 0.5);
        this.pose.coin = 0.72 + 0.28 * overshoot(Math.min(1, u * 3));
        this.pose.roll = sway * 7;
        this.pose.sway = sway * 3;
        this.pose.sq = -0.1;
        this.lookAt = [sway * 3, -4];
      }, () => {
        this.S.x = 0.2;
        this.EV.v -= 260;
        this.burst(BITS.gleam, 6, 70, { y: -48, life: 0.5 });
      });
      const throws = this.do(() => {
        this.huge = false;
        this.S.x = 0.26;
        this.face = 'wow';
      });
      return [strains, out, throws];
    }

    // Huge for what is left: the clipboard shows what it did to the bar.
    reckon([before, after], say) {
      const up = this.act_(0.28, 'open', (u) => {
        Object.assign(this.pose, { board: Math.max(0.01, overshoot(u)), left: before });
        this.raise(smooth(u), 13, -11, 96);
        this.pose.roll = this.hand * -4 * smooth(u);
      });
      const drains = this.act_(1.1, 'wow', (u) => {
        Object.assign(this.pose, { board: 1, left: before + (after - before) * smooth(part(u, 0.15, 0.85)) });
        this.raise(1, 13, -11, 96);
        this.pose.roll = this.hand * -4;
        this.pose.shake = Math.sin(u * 90) * 0.5 * swell(u);
        this.lookAt = [this.hand * 3.500, -0.5];
      });
      const looks = this.act_(1.6, 'worry', (u) => {
        Object.assign(this.pose, { board: 1, left: after });
        this.raise(1, 13, -11, 96);
        this.pose.roll = this.hand * -4;
        this.lookAt = [0, 0];
        this.pose.nod = -1.6 * swell(part(u, 0.3, 0.9), 0.3);
      }, say);
      const down = this.act_(0.2, 'open', (u) => {
        Object.assign(this.pose, { board: Math.max(0.01, 1 - u), left: after });
        this.raise(1 - u, 13, -11, 96);
      });
      return [...this.capOn(), up, drains, looks, down, ...this.capOff()];
    }

    // With motion turned down it only stands there, holding what it would have held up, for as long as that is set.
    paint() {
      if (window.kit.calm() && this.stand) this.stand();
      super.paint();
    }
  };
}

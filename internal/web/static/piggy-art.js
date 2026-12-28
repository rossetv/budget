'use strict';
// How the piggy looks: the figure with every face it can make and every prop it can hold, and the small things
// that fly about it. Nothing here moves; piggy.js does that. The ground is y 0 and its middle x 0.
{
  const { drawing } = kit;

  const INK = '#3b1a2b';

  const line = (d, width = 2, colour = INK, more = '') =>
    `<path d="${d}" fill="none" stroke="${colour}" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round" ${more}/>`;
  const oval = (cx, cy, rx, ry, fill, more = '') =>
    `<ellipse cx="${cx}" cy="${cy}" rx="${rx}" ry="${ry}" fill="${fill}" ${more}/>`;
  const shape = (d, fill, more = '') => `<path d="${d}" fill="${fill}" ${more}/>`;

  // ---- what flies about it

  const HEART = 'M0 3.600C-5.500-.4-4-4.600-1.600-4.200-.6-4 0-3 0-3S.6-4 1.600-4.200C4-4.600 5.500-.4 0 3.600Z';
  const STAR = 'M0-4.500Q.7-.7 4.500 0 .7.7 0 4.500-.7.7-4.500 0-.7-.7 0-4.500Z';
  // Five points, rounded.
  const FIVE = 'M0-4.600 1.350-1.700 4.500-1.350 2.150.75 2.800 3.900 0 2.300-2.800 3.900-2.150.75-4.500-1.350-1.350-1.700Z';
  const COIN = [
    '<g data-c="coin">',
    oval(0, 0, 5, 5, '#d8921c'),
    oval(0, -0.15, 4.65, 4.6, '#f4b93a'),
    oval(0, 0, 3.7, 3.7, '#ffdc7a'),
    oval(0, 0, 2.5, 2.5, 'none', 'stroke="#e2a02a" stroke-width=".9"'),
    line('M-2.900-1.900Q-1.500-3.600.6-3.500', 1, '#fffbe8'),
    '</g>',
  ].join('');
  const BITS = {
    COIN,
    puff: `${oval(0, 0, 2.6, 2.4, '#fff', 'opacity=".28"')}${oval(-0.3, -0.3, 1.7, 1.6, '#fff', 'opacity=".5"')}`,
    dust: `${oval(0, 0, 2.3, 2.1, '#fff', 'opacity=".25"')}${oval(0, 0, 1.4, 1.3, '#fff', 'opacity=".45"')}`,
    // Where something hits: a ring that opens.
    ring: '<circle r="5" fill="none" stroke="#fff" stroke-width="1.100" opacity=".75"/>',
    // A landing, seen from the side.
    wave: '<ellipse rx="12" ry="2.200" fill="none" stroke="#fff" stroke-width="1" opacity=".6"/>',
    heart: `${shape(HEART, '#ff4f83')}${shape('M0 3.600C-5.500-.4-4-4.600-1.600-4.200-3-2.500-2.500 1 0 3.600Z', '#ff86a9', 'opacity=".75"')}${line('M-2.300-1.900Q-2-3-1.100-2.900', 0.9, '#fff')}`,
    sparkle: `${oval(0, 0, 3.4, 3.4, '#ffe08a', 'opacity=".22"')}${shape(STAR, '#ffe08a')}${shape(STAR, '#fff', 'transform="scale(.45)"')}`,
    gleam: shape(STAR, '#fff'),
    star: `${shape(FIVE, '#ffd35c', 'stroke="#e9a92c" stroke-width=".7" stroke-linejoin="round"')}${line('M-1.600-.900-.300-2.900', 0.8, '#fff6d6')}`,
    steam: `${oval(0, 0, 2.8, 2.5, '#fff', 'opacity=".55"')}${oval(1.4, 0.7, 1.9, 1.7, '#fff', 'opacity=".45"')}`,
    crumb: `${oval(0, 0, 1.1, 0.9, '#c98a4b')}${oval(-0.3, -0.3, 0.4, 0.3, '#f0c48a')}`,
    drop: `${shape('M0-3Q2.600.6 0 2.400-2.600.6 0-3z', '#bfe3ff')}${oval(-0.5, 0.9, 0.5, 0.7, '#fff', 'opacity=".8"')}`,
    pop: line('M0-3V-5.500M2.600-1.500 4.800-2.800M2.600 1.500 4.800 2.800M0 3V5.500M-2.600 1.500-4.800 2.800M-2.600-1.500-4.800-2.800', 1.2, '#ffc1d3'),
    note: `${oval(-1.8, 3, 1.9, 1.5, '#fff', 'transform="rotate(-18 -1.800 3)"')}${line('M-.1 2.800V-4Q3.200-3.600 3.400-.8', 1.2, '#fff')}`,
    notes: `${oval(-3, 3, 1.8, 1.4, '#ffe08a')}${oval(2.6, 2.2, 1.8, 1.4, '#ffe08a')}${line('M-1.400 2.800V-3.200L4.200-4V2', 1.2, '#ffe08a')}`,
    acorn: `${shape('M-3.600-.6C-3.600 3-1.500 5 0 6 1.500 5 3.600 3 3.600-.6Z', '#cf8f4c')}${shape('M-3.600-.6C-3.600 3-1.500 5 0 6-1.600 3.500-1.900 1.500-1.700-.6Z', '#e9b57a', 'opacity=".8"')}${shape('M-4.600-.4C-4.600-3.400-2.300-4.600 0-4.600S4.600-3.400 4.600-.4Q0 1-4.600-.4Z', '#7a4a2a')}${line('M-3-2.200Q-1.800-3.400-.4-3.500', 0.8, '#a9714a')}${line('M0-4.600Q.1-6 1-6.600', 1.2, '#7a4a2a')}`,
    moth: `${shape('M0-1C-3-6-9-6-9-2.500-9 .5-4 1.500 0 1ZM0-1C3-6 9-6 9-2.500 9 .5 4 1.500 0 1Z', '#cdbfa6')}${shape('M0 .5C-4 1-6 4-4.500 5.500S-.5 4.500 0 1.500ZM0 .5C4 1 6 4 4.500 5.500S.5 4.500 0 1.500Z', '#b3a386')}${oval(-5.500, -2.700, 1.200, 1.100, '#8d7c5f')}${oval(5.500, -2.700, 1.200, 1.100, '#8d7c5f')}${line('M0-2.500V3', 1.8, '#6e5f48')}${line('M0-2.500Q-1-5-2.500-5.500M0-2.500Q1-5 2.500-5.500', 0.6, '#6e5f48')}`,
    egg: `${oval(0, 0, 4.4, 5.6, '#9ec4ff')}${line('M-4-1.600-2.600.200-1.300-1.600 0 .2 1.300-1.600 2.600.2 4-1.600', 1.2, '#fff')}${oval(-2, 3, 0.8, 0.8, '#ffd166')}${oval(0.3, 3.4, 0.8, 0.8, '#ff7fa5')}${oval(2.4, 2.8, 0.8, 0.8, '#ffd166')}${oval(0, -3.8, 0.9, 0.8, '#ff7fa5')}${line('M-2.600-3Q-1.900-4.600-.8-4.900', 0.8, '#fff', 'opacity=".8"')}`,
    // Paper: a strip, a dot and a curl.
    paper: (colour) => `<rect x="-2.200" y="-1.500" width="4.400" height="3" rx=".8" fill="${colour}"/>`,
    dot: (colour) => oval(0, 0, 1.6, 1.6, colour),
    curl: (colour) => line('M-3 1.500Q-2-2.500-.6 0T1.800-.2 3.400-1.600', 1.3, colour),
  };

  // ---- the figure

  // The outline of its body, starved, well fed and as fat as it gets: where it is widest and how wide; how far out and
  // how high it goes above that; its top, and how broad that is; the same below; and its underside.
  const BUILDS = [
    [17.8, -26, 18.400, -36, 11, -40.5, 16.400, -15.500, 6.500, -6.500],
    [22, -20, 22.500, -33, 13, -41, 21.600, -8.500, 13, -4],
    [31.500, -17.500, 32.500, -34.500, 18, -45, 31, -2.500, 20, -1],
  ];
  // build: -1 starved, 0 well fed, 1 as fat as it gets. x, down: where its belly has swung to, which takes the lower
  // half of the outline with it. curves: the same outline as four cubic curves.
  function hull(build, x = 0, down = 0) {
    const [from, to, u] = build < 0 ? [BUILDS[1], BUILDS[0], -build] : [BUILDS[1], BUILDS[2], build];
    const [w, y, uw, uy, tw, top, lw, ly, bw, low] = from.map((a, i) => Math.round((a + (to[i] - a) * u) * 100) / 100);
    const cents = (v) => Math.round(v * 100) / 100;
    const [left, right, mid] = [cents(-w + x * 0.3), cents(w + x * 0.3), cents(y + down * 0.4)];
    const [wide, bottom, under] = [lw + down * 0.7, cents(ly + down * 0.5), cents(x * 0.6)];
    const curves = [
      [[left, mid], [-uw, uy], [-tw, top], [0, top]],
      [[0, top], [tw, top], [uw, uy], [right, mid]],
      [[right, mid], [cents(wide + x), bottom], [cents(bw + x), low], [under, low]],
      [[under, low], [cents(x * 0.2 - bw), low], [cents(x - wide), bottom], [left, mid]],
    ];
    const at = (curve, point) => curves[curve][point].join(' ');
    const d = `M${at(0, 0)}C${at(0, 1)} ${at(0, 2)} ${at(0, 3)}S${at(1, 2)} ${at(1, 3)}C${at(2, 1)} ${at(2, 2)} ${at(2, 3)}S${at(3, 2)} ${at(3, 3)}Z`;
    return { d, curves, wide: w, top, low };
  }
  const BODY = hull(0).d;
  const HOOF = 'V-2.500Q5 0 2.400 0H-2.400Q-5 0-5-2.500Z';

  const leg = (name, skin, hoof) =>
    `<g data-p="${name}">
      <path d="M-5-5.500Q-5-10.500 0-10.500T5-5.500${HOOF}" fill="${skin}"/>
      <path d="M-5-3.300Q0-4.300 5-3.300${HOOF}" fill="${hoof}"/>
      ${line('M0-3.500V-1.200', 0.7, '#8c2a48', 'opacity=".45"')}
      ${line('M-3.200-6.200Q-3-8.300-1.600-8.900', 1, '#fff', 'opacity=".45"')}
      <g data-p="sleeve"><path d="M-5.500-4V-5.500Q-5.500-11 0-11T5.500-5.500V-4Q0-5.200-5.500-4Z" data-p="cuff"/>${line('M-5-4Q0-5.200 5-4', 1.1, '#fff', 'opacity=".55"')}${line('M-3.400-6.200Q-3.200-8.500-1.700-9.200', 1, '#fff', 'opacity=".3"')}</g>
    </g>`;

  // Two lights in each eye, and a glow low in it, are what make it look alive.
  const ball = (rx, ry, eye, cy = 0) =>
    `${oval(0, cy, rx, ry, eye)}${oval(0, cy + ry * 0.52, rx * 0.66, ry * 0.36, '#c4668c', 'opacity=".55"')}`;
  // The lower part of an eye, under a lid that comes down to a on its left and b on its right.
  const half = (rx, ry, eye, a, b) =>
    `<path d="M${-rx} ${a}L${rx} ${b}C${rx} ${ry * 0.75} ${rx * 0.6} ${ry} 0 ${ry}S${-rx} ${ry * 0.75}${-rx} ${a}Z" fill="${eye}"/>${oval(0, ry * 0.6, rx * 0.6, ry * 0.28, '#c4668c', 'opacity=".6"')}`;
  const lights = (x, y, r, more = '') =>
    `${oval(x, y, r, r * 1.12, '#fff', more)}${oval(-x * 1.05, -y * 0.95, r * 0.5, r * 0.5, '#fff', 'opacity=".8"')}`;

  // Every face it can make, one group each; paint shows the one it wears.
  const eye = (side, ink) => {
    const left = side < 0;
    const lash = line(left ? 'M-2.500-2.800Q-3.300-3.300-3.900-3.200' : 'M2.500-2.800Q3.300-3.300 3.900-3.200', 0.9);
    return `<g data-p="eye" data-s="${side}">
      <g data-f="open"><g data-p="lid">${ball(3.2, 4.05, ink)}${lash}<g data-p="light">${lights(1, -1.5, 1.3)}</g></g></g>
      <g data-f="happy">${line('M-3.200 1.300Q0-3.300 3.200 1.300', 2.2)}</g>
      <g data-f="shut">${line('M-3.200-.2Q0 2.700 3.200-.2')}</g>
      <g data-f="squint">${line(left ? 'M-2.600-2.400 2 0-2.600 2.400' : 'M2.600-2.400-2 0 2.600 2.400', 2.1)}</g>
      <g data-f="wow">${ball(3.8, 4.8, ink)}${lash}${lights(1.2, -1.8, 1.6)}</g>
      <g data-f="star">${ball(3.9, 4.7, ink)}${shape(STAR, '#ffe08a', 'transform="scale(.74)"')}${oval(-1.5, 2.2, 0.6, 0.6, '#fff', 'opacity=".9"')}</g>
      <g data-f="love">${shape(HEART, '#ff3f78', 'transform="translate(0 .4) scale(1.080 1.120)"')}${line('M-2.600-1.700Q-2.300-3-1.300-2.900', 1.1, '#fff')}</g>
      <g data-f="dizzy">${line('M0 0A.95.95 0 0 1 1.900 0 1.900 1.900 0 0 1-1.900 0 2.850 2.850 0 0 1 3.800 0 3.800 3.800 0 0 1-3.800 0', 1.15, INK, 'transform="scale(.95)"')}</g>
      <g data-f="cross">
        ${half(3.3, 4.1, ink, left ? -2.6 : -0.6, left ? -0.6 : -2.6)}
        ${line(left ? 'M-4-3.500 3.700-.6' : 'M4-3.500-3.700-.6', 1.8)}${oval(left ? 0.4 : -0.2, 0.7, 0.95, 1.05, '#fff')}
      </g>
      <g data-f="cool">
        ${half(3.2, 4, ink, -0.5, -0.5)}${line('M-3.800-.6H3.800', 1.7)}${oval(1, 1, 0.95, 0.9, '#fff')}
      </g>
      <g data-f="sleepy">
        ${half(3.1, 3.7, ink, 0.2, 0.2)}${line('M-3.600.2Q0 .8 3.600.2', 1.6)}${oval(0.9, 1.7, 0.8, 0.7, '#fff')}
      </g>
      <g data-f="plead">
        ${ball(3.8, 4.6, ink)}${lights(1.1, -1.7, 1.7)}
        ${oval(1, 2.3, 0.6, 0.6, '#fff', 'opacity=".8"')}${line(left ? 'M-3-5.600 1.800-7.100' : 'M3-5.600-1.800-7.100', 1.5)}
      </g>
      <g data-f="worry">
        ${ball(3.1, 3.8, ink, 0.3)}${lights(0.9, -1.1, 1.3)}
        ${line(left ? 'M-2.700-5.400 2.300-7.200' : 'M2.700-5.400-2.300-7.200', 1.6)}
      </g>
    </g>`;
  };

  const ear = (side, fill, inner) =>
    `<g data-p="ear" data-s="${side}"><g transform="scale(${side} 1)">
      <path d="M-7 3.500C-6-2-3-9 3.500-11.500 6-12.400 8.300-11.400 8.600-8.500 9.200-3 8 2 5.500 6Z" fill="${fill}"/>
      <path d="M-2.500 1.500C-1.500-2.500 1-6.500 4.700-8 6-8.500 6.500-7.800 6.500-6.500 6.500-3 5.800 0 4.300 2.800Z" fill="${inner}"/>
      ${line('M-3.900-2.800C-2.300-6.600.5-9.300 3.700-10.600', 1, '#fff', 'opacity=".55"')}
    </g></g>`;

  const mouth = () =>
    `<g data-p="mouth">
      <g data-m="calm">${line('M-3.200-.6Q0 2.300 3.200-.6', 1.7)}</g>
      <g data-m="open"><path d="M-3.900-1H3.900Q3.900 5.200 0 5.200T-3.900-1Z" fill="#8c2a48"/><path d="M-2.700-1H2.700V-.1Q0 .7-2.700-.1Z" fill="#fff"/>${oval(0, 3.4, 2.2, 1.5, '#ff8fa9')}</g>
      <g data-m="yawn">${oval(0, 1.4, 3, 3.5, '#8c2a48')}${oval(0, 3.2, 1.9, 1.4, '#ff8fa9')}</g>
      <g data-m="sad">${line('M-2.800 1.400Q0-1.200 2.800 1.400', 1.7)}</g>
      <g data-m="o">${oval(0, 1.1, 2.2, 2.5, '#8c2a48')}${oval(0, 2.4, 1.4, 1, '#ff8fa9')}</g>
      <g data-m="smirk">${line('M-2.900.3Q.8 2.500 3.500-1.200', 1.7)}</g>
      <g data-m="blep">${line('M-3.200-.6Q0 2.300 3.200-.6', 1.7)}<path d="M-1.900.8Q0 1.500 1.900.8V3.300A1.900 2.100 0 0 1-1.900 3.300Z" fill="#ff5f8a"/>${line('M0 1.500V3.300', 0.7, '#c93a68')}</g>
      <g data-m="wobble">${line('M-3.600.8Q-2.400-.9-1.200.6T1.200.6 3.600.4', 1.6)}</g>
      <g data-m="chew"><path d="M-2.700-.6Q0 .4 2.700-.6 3 2.800 0 2.900T-2.700-.6Z" fill="#8c2a48"/></g>
    </g>`;

  const snout = (fill, shine) =>
    `<g data-p="snout">
      ${oval(0, 1.1, 9, 6.2, '#c9517a', 'opacity=".4"')}${oval(0, 0, 8.7, 5.9, fill)}
      ${oval(0, 0, 8.2, 5.4, 'none', 'stroke="#ffd3df" stroke-width=".7" opacity=".5"')}
      ${oval(-1.8, -3, 5, 1.7, shine)}
      <g data-p="nose">
        ${oval(-2.9, 0.4, 1.4, 2.1, '#a93860')}${oval(2.9, 0.4, 1.4, 2.1, '#a93860')}
        ${oval(-2.7, 1, 0.8, 1.2, '#7d2145')}${oval(3.1, 1, 0.8, 1.2, '#7d2145')}
      </g>
      <g data-p="bubble"><circle r="5" fill="#cfe6ff" opacity=".6"/><circle r="4.700" fill="none" stroke="#fff" stroke-width=".6" opacity=".7"/>${line('M-2.600-1.800Q-1.800-3.400 0-3.600', 1.1, '#fff')}</g>
    </g>`;

  const nightcap = (fill) =>
    `<g data-p="cap">
      <path d="M-14.500 1C-13-10-6-17 3-17 12-17 20-12 24-2 25 1 22 3 20 1 17-3.500 14-5 13.500-3.500L14.500 1Z" fill="${fill}"/>
      <path d="M-8-11Q-4-6-4.500 1M2-17Q6.500-8 5 1M13-14.500Q12.500-9 14.500-5" fill="none" stroke="#fff" stroke-width="2" opacity=".85"/>
      <path d="M-14.500 1.500Q0-3 14.500 1.500" fill="none" stroke="#fff" stroke-width="5.500" stroke-linecap="round"/>
      <g data-p="pom">${oval(0, 0, 4.2, 4.2, '#fff')}${oval(1, 1.2, 2.6, 2.6, '#ffeec2')}</g>
    </g>`;

  // The front paws over the edge, while it hangs from it.
  const paw = (x) =>
    `<g transform="translate(${x} 4)">
      <path d="M-4.800-8.500Q-4.800-10.500-2.500-10.500H2.500Q4.800-10.500 4.800-8.500V-2.500Q4.800 0 2.300 0H-2.300Q-4.800 0-4.800-2.500Z" fill="#fb9dba"/>
      <path d="M-4.800-3.600h9.600v1.100Q4.800 0 2.300 0H-2.300Q-4.800 0-4.800-2.500Z" fill="#cf5a80"/>
      ${line('M-3-6.500V-8.300', 1, '#fff', 'opacity=".5"')}
    </g>`;

  // What it can put on or hold, each drawn where it is held. Only the one in use is on show.
  const shades = () =>
    `<g data-p="shades">
      ${line('M-17-3.200-9-2M17-3.200 9-2', 1.4, '#15101c')}
      <path d="M-16.800-4.300Q-9-5.700-1.700-3.900L-2.300.9Q-3.300 5.200-8.900 5.200-15 5.200-16 .7ZM16.800-4.300Q9-5.700 1.700-3.900L2.300.9Q3.300 5.200 8.900 5.200 15 5.200 16 .7Z" fill="#15101c"/>
      ${line('M-2-3.300Q0-4.400 2-3.300', 1.6, '#15101c')}
      <path d="M-14.500-3.100-10-3.500-13.300 2.600Q-14.300 1.600-14.500-3.100ZM3.700-3.300 8.200-3.600 4.900 2.700Q3.700 1.600 3.700-3.300Z" fill="#8fa8ff" opacity=".55"/>
      <g data-p="glint">${shape(STAR, '#fff', 'transform="scale(1.250)"')}</g>
    </g>`;
  const butterfly = () =>
    `<g data-p="butterfly">
      <g data-p="wing">${shape('M0 0C-2-6-8-7-8.500-3.500-8.800-.5-4 1 0 0Z', '#8fb0ff')}${shape('M0 0C-5 .3-7 3-5.500 5S-.8 4 0 0Z', '#c3a6ff')}${oval(-5.6, -3, 1.3, 1.1, '#fff', 'opacity=".75"')}</g>
      <g data-p="wing">${shape('M0 0C2-6 8-7 8.500-3.500 8.800-.5 4 1 0 0Z', '#8fb0ff')}${shape('M0 0C5 .3 7 3 5.500 5S.8 4 0 0Z', '#c3a6ff')}${oval(5.6, -3, 1.3, 1.1, '#fff', 'opacity=".75"')}</g>
      ${line('M0-2V3.200', 1.5, '#2b2350')}${line('M0-2Q-.6-4.200-2-4.800M0-2Q.6-4.200 2-4.800', 0.6, '#2b2350')}
    </g>`;

  let drawn = 0;
  function figure() {
    const id = `pg${++drawn}`;
    const url = (name) => `url(#${id}${name})`;
    const stops = (all) => all.map(([at, colour, solid = 1]) => `<stop offset="${at}" stop-color="${colour}" stop-opacity="${solid}"/>`).join('');
    const shade = (name, ...all) => `<linearGradient id="${id}${name}" x1="0" y1="0" x2="0" y2="1">${stops(all)}</linearGradient>`;
    const glow = (name, cx, cy, r, ...all) => `<radialGradient id="${id}${name}" cx="${cx}" cy="${cy}" r="${r}">${stops(all)}</radialGradient>`;
    return drawing(`<svg class="piggy" data-id="${id}" viewBox="-32 -56 64 62" width="64" height="62" aria-hidden="true">
      <defs>
        ${glow('b', 0.34, 0.2, 0.95, [0, '#ffe3ea'], [0.28, '#ffc4d4'], [0.64, '#fb9ab8'], [1, '#e2668f'])}
        ${shade('e', [0, '#ffd0dc'], [1, '#f58cac'])}${shade('i', [0, '#e8608a'], [1, '#f58cac', 0.4])}
        ${shade('s', [0, '#ffb0c7'], [0.55, '#fa8bad'], [1, '#e4648e'])}${shade('h', [0, '#ffe08a'], [1, '#ffc64d'])}
        ${shade('l', [0, '#ffb3c8'], [1, '#f58cad'])}${shade('d', [0, '#ec84a4'], [1, '#d8648a'])}
        ${shade('f', [0, '#d9628a'], [1, '#b03d64'])}${shade('v', [0, '#c04e76'], [1, '#933053'])}
        ${shade('n', [0, '#fff', 0.75], [1, '#fff', 0])}${shade('y', [0, '#2a0f20'], [1, '#5f2744'])}
        ${glow('g', 0.5, 0.5, 0.5, [0, '#fff', 0.85], [0.55, '#fff', 0.35], [1, '#fff', 0])}
        ${glow('c', 0.5, 0.5, 0.5, [0, '#ff4d84', 0.75], [0.5, '#ff5c8d', 0.45], [1, '#ff6f98', 0])}
        ${glow('o', 0.5, 0.5, 0.5, [0, '#080c1e', 0.9], [0.55, '#080c1e', 0.55], [1, '#080c1e', 0])}
        ${glow('a', 0.5, 0.5, 0.5, [0, '#fff3c4', 0.95], [0.45, '#ffd76a', 0.5], [1, '#ffd166', 0])}
        ${glow('m', 0.36, 0.3, 0.75, [0, '#ffe1ec', 0.95], [0.5, '#ff9dbf', 0.85], [1, '#f0628f', 0.9])}
        <clipPath id="${id}q"><rect x="-70" y="-120" width="140" height="120"/></clipPath>
        <clipPath id="${id}w"><path d="${BODY}" data-p="hull"/></clipPath>
        <g data-p="tile"></g>${shade('k', [0, '#fff', 0.28], [0.35, '#fff', 0], [0.62, '#1a0b2e', 0.04], [1, '#1a0b2e', 0.36])}
      </defs>
      <g data-p="shadow">${oval(0, 0.6, 22, 3, url('o'))}</g>
      <g data-p="aura">${oval(0, -21, 40, 38, url('a'))}</g>
      <g data-p="behind" data-clip="${url('q')}"><g data-p="root">
        <g data-p="tailbox"><g data-p="tail">
          ${line('M-2 1C3 3.500 9.500 2 9.500-3.200 9.500-7.600 3.600-7.600 3.600-3.400 3.600.4 9.500 1.200 13-2.200', 2.7, '#e2668f')}
          ${line('M-1.500.3C3 2.600 8.800 1.400 8.800-3.200 8.800-6.800 4.300-6.800 4.300-3.400 4.300-.2 9.500.4 12.700-2.500', 1, '#ffb7ca')}
        </g></g>
        ${leg('hl', url('d'), url('v'))}${leg('hr', url('d'), url('v'))}
        <g data-p="squash">
          <g data-p="cape"></g>
          <path d="${BODY}" fill="${url('b')}" data-p="hull"/>
          <g clip-path="${url('w')}"><g data-p="under">
            <path d="M-23-14C-17-6.500-9-4.600 0-4.600S17-6.500 23-14V0H-23Z" fill="#d9557f" opacity=".3"/>
            <path d="M22.500-30C24-14 14-5.500-2-4.600 11-6 19.500-12 20-26Z" fill="#ffe9c9" opacity=".5"/>
          </g></g>
          <g data-p="flush"><path d="${BODY}" fill="#ff2f55" data-p="hull"/></g>
          <path d="${BODY}" fill="none" stroke="#c9446f" stroke-width=".7" opacity=".35" data-p="hull"/>
          <g clip-path="${url('w')}"><g data-p="gloss">
          ${oval(-9.5, -33.5, 8.5, 4.3, url('g'), 'transform="rotate(-28 -9.500 -33.500)"')}
          ${oval(0, -31, 9, 3.2, url('g'), 'opacity=".75"')}
          ${line('M-19.700-22.500Q-19.600-28.500-16.300-32.500', 1.7, '#fff', 'opacity=".6"')}${oval(-19.3, -18.6, 0.85, 1.1, '#fff', 'opacity=".6"')}
          </g></g>
          <g clip-path="${url('w')}"><g data-p="ribs">
            ${line('M-15.800-18.500Q-13.500-17-11-17.300M-14.600-14.800Q-12.300-13.300-10-13.700M-12.700-11.400Q-10.800-10.100-9-10.500M15.800-18.500Q13.500-17 11-17.300M14.600-14.800Q12.300-13.300 10-13.700M12.700-11.400Q10.800-10.100 9-10.500', 1.3, '#c64f78', 'opacity=".75"')}
            <g transform="translate(3.500 -31.700) rotate(16) scale(.850)"><rect x="-4.200" y="-1.900" width="8.400" height="3.800" rx="1.900" fill="#ffe2b8"/><rect x="-1.500" y="-1.900" width="3" height="3.800" fill="#f3c88c"/></g>
          </g>
          <g data-p="chins">${line('M-11.500-6.200Q0 1 11.500-6.200', 1.5, '#d9557f', 'opacity=".7"')}${line('M-23-13Q-25.500-9-23-5.500M23-13Q25.500-9 23-5.500', 1.4, '#d9557f', 'opacity=".45"')}</g></g>
          <g data-p="wrap" clip-path="${url('w')}">
            <path data-p="cloth" fill="${url('t')}"/><path data-p="cloth" fill="${url('k')}"/>
            <path data-p="rim" fill="none"/><path data-p="rim" fill="none" stroke="#1a0b2e" stroke-opacity=".12" stroke-width="1"/>
          </g>
          <g data-p="slot">
            ${line('M-6.800-37.200Q0-39.600 6.800-37.200', 4.8, '#ffe0e9')}${line('M-6.300-36.900Q0-39.200 6.300-36.900', 3.4, '#d9628a')}${line('M-5.900-37.200Q0-39.400 5.900-37.200', 2.3, '#5f1631')}
          </g>
          ${ear(-1, url('e'), url('i'))}${ear(1, url('e'), url('i'))}
          <g data-p="back"><g data-p="curl">
            ${line('M0 0C4 1.500 6.500-1.500 5-5 3.500-8-1.500-7-1-3.300-.6-.6 3.500-.6 6.500-3.500', 2.7, '#e2668f')}${line('M.2-.7C3.600.5 5.700-1.800 4.400-4.800 3.200-7-.8-6.200-.4-3.300', 1, '#ffb7ca')}
          </g></g>
          <g data-p="cheek" data-s="-1">${oval(0, 0, 5, 3.4, url('c'))}</g><g data-p="cheek" data-s="1">${oval(0, 0, 5, 3.4, url('c'))}</g>
          ${eye(-1, url('y'))}${eye(1, url('y'))}
          ${mouth()}
          <g clip-path="${url('w')}"><g data-p="specs"></g></g>
          ${snout(url('s'), url('n'))}
          ${shades()}
          <g data-p="hat"></g>
          ${nightcap(url('h'))}
        </g>
        ${leg('fl', url('l'), url('f'))}${leg('fr', url('l'), url('f'))}
        <g data-p="neck"></g>
        <g data-p="held" data-h="acorn">${BITS.acorn}</g><g data-p="held" data-h="egg">${BITS.egg}</g>
        <g data-p="gum"><circle r="6" fill="${url('m')}"/><circle r="5.700" fill="none" stroke="#fff" stroke-width=".5" opacity=".6"/>${line('M-3.300-1.800Q-2.600-3.900-.6-4.300', 1, '#fff')}</g>
      </g></g>
      <g data-p="paws">${paw(-13)}${paw(13)}</g>
      ${butterfly()}
      ${`<g data-p="orbit">${BITS.star}</g>`.repeat(4)}
      <g data-p="sweat"><path d="M0-4Q4 1 0 3.500-4 1 0-4z" fill="#a9dbff"/>${oval(-0.7, 1.3, 0.6, 0.9, '#fff', 'opacity=".8"')}</g>
      <text data-p="z" fill="currentColor">z</text><text data-p="z" fill="currentColor">z</text><text data-p="z" fill="currentColor">z</text>
      <g data-p="fx"></g>
    </svg>`)();
  }

  window.PiggyArt = { figure, hull, BITS, line, oval, shape };
}

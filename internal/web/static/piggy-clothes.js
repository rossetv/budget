'use strict';
// What the piggy wears, and when: hats, glasses, scarves, capes and whole suits, and which of them go with the time,
// the day and the page it is on. Hats are drawn from the top of its head, glasses from between its eyes, what goes
// round its neck from under its mouth.
{
  const { line, oval, shape } = PiggyArt;

  const FIVE = 'M0-4.600 1.350-1.700 4.500-1.350 2.150.75 2.800 3.900 0 2.300-2.800 3.900-2.150.75-4.500-1.350-1.350-1.700Z';
  const star = (x, y, size, colour) => shape(FIVE, colour, `transform="translate(${x} ${y}) scale(${size})"`);
  const flower = (x, y, size, colour, heart = '#ffd166') =>
    `<g transform="translate(${x} ${y}) scale(${size})">${[0, 72, 144, 216, 288].map((a) => oval(0, -2.3, 1.7, 2.1, colour, `transform="rotate(${a})"`)).join('')}${oval(0, 0, 1.3, 1.3, heart)}</g>`;
  const shamrock = (x, y, size, colour, tilt = 0) =>
    `<g transform="translate(${x} ${y}) rotate(${tilt}) scale(${size})">${oval(-1.8, 0, 1.8, 1.7, colour)}${oval(1.8, 0, 1.8, 1.7, colour)}${oval(0, -2.2, 1.8, 1.8, colour)}${line('M0 0Q.4 2.200 1.300 3.300', 0.9, colour)}</g>`;
  // An ear of wheat, from its foot up.
  const wheat = (x, y, tilt) =>
    `<g transform="translate(${x} ${y}) rotate(${tilt})">${line('M0 2V-9', 1, '#d99a2b')}${[-3.500, -6, -8.500].map((at) => oval(-1.4, at, 1.1, 1.8, '#ffd257', `transform="rotate(-24 -1.400 ${at})"`) + oval(1.4, at, 1.1, 1.8, '#f0b93a', `transform="rotate(24 1.400 ${at})"`)).join('')}${oval(0, -11, 1.2, 2, '#ffd257')}</g>`;
  const snowdrop = (x, y, tilt) =>
    `<g transform="translate(${x} ${y}) rotate(${tilt})">${line('M0-3Q.3-1 0 .5', 1, '#4aa564')}${shape('M0 0C-4.200 1-4 5.500-2.600 7-1 6 0 3 0 0ZM0 0C4.200 1 4 5.500 2.600 7 1 6 0 3 0 0Z', '#fff')}${shape('M0 0C-1.900 2-1.800 6 0 7.500 1.800 6 1.900 2 0 0Z', '#e6f3ff')}${oval(0, 0.4, 1.4, 1.1, '#7cc48f')}</g>`;
  const brim = (rx, ry, fill, edge) => oval(0, 1.4, rx, ry, edge) + oval(0, 0.5, rx, ry, fill);

  const HATS = {
    helmet: `
      <path d="M-16.500 5.500C-18-8-10-14.500 0-14.500S18-8 16.500 5.500C10 1.500-10 1.500-16.500 5.500Z" fill="#ef4b5f"/>
      <path d="M-3.600-14.200Q0-15 3.600-14.200L4.200 2.700Q0 2.200-4.200 2.700Z" fill="#fff"/>
      ${line('M-16.500 5.500C-10 1.500 10 1.500 16.500 5.500', 2.2, '#a82438')}
      ${line('M-12.500-4Q-10.500-10-5.800-11.700', 1.7, '#fff', 'opacity=".6"')}${line('M-15.500 6-13 15M15.500 6 13 15', 1.2, '#a82438')}`,
    santa: `
      <path d="M-13.500 0C-12-10-4-17 5-16 13-15 18-9 20.500-1 19-3 15-5.500 12.500-4.500L13.500 0Z" fill="#e8364f"/>
      ${line('M-9-7Q-3-14 5-13.500', 1.3, '#ff8a98', 'opacity=".8"')}${line('M-13.500.8Q0-3.600 13.500.8', 5.8, '#fff')}
      ${oval(20.6, 0.6, 3.9, 3.9, '#fff')}${oval(21.5, 1.6, 2.4, 2.4, '#e6ecff')}`,
    party: `
      ${shape('M-9 1.500 0-18 9 1.500Q0-1.600-9 1.500Z', '#ffd166')}
      ${shape('M-7-2.800 6.100-4.800 7.200-2.400-7.900-.6ZM-4.900-7.400 3.900-9.500 5-7.200-5.900-5.200ZM-2.700-12.200 1.900-13.800 2.900-11.700-3.700-10Z', '#4f73ff')}
      ${line('M0-18-3-21M0-18 0-22.300M0-18 3-21', 1.3, '#ff7fa5')}${line('M-6.500-1.500-1.500-12.500', 1, '#fff', 'opacity=".6"')}`,
    bobble: `
      <path d="M-14.500 1C-15.500-9-8-14.500 0-14.500S15.500-9 14.500 1Z" fill="#2fae9b"/>
      ${line('M-8.500-1Q-8-9-4-13.500M0-1.500V-14M8.500-1Q8-9 4-13.500', 1.5, '#1c8878', 'opacity=".7"')}
      ${line('M-13.600.6Q0-3.400 13.600.6', 5.8, '#f4fffb')}${line('M-9.500-1V.8M-4.700-1.900V0M0-2.100V-.2M4.700-1.900V0M9.500-1V.8', 1, '#bfe6de')}
      ${oval(0, -16, 4.6, 4.4, '#f4fffb')}${oval(1, -14.9, 3, 2.7, '#cfeee7')}`,
    straw: `
      ${brim(22, 4.4, '#f6d78b', '#d3a650')}
      <path d="M-11 .5C-11.500-9-7-12.500 0-12.500S11.500-9 11 .5Q0 3.300-11 .5Z" fill="#fbe3a4"/>
      ${line('M-11-.9Q0 2.100 11-.9', 3.3, '#ef5d6c')}${line('M-8-7Q0-5 8-7M-5.500-10.300Q0-9 5.500-10.300M-18 .8Q-15 2.500-12 3', 0.8, '#d3a650', 'opacity=".75"')}`,
    flowers: `
      ${line('M-14.500 3.500Q-8-3.500 0-3.800T14.500 3.500', 1.8, '#4aa564')}${shape('M-10-1Q-12.500-5-9-5.500-7.500-3-10-1ZM10.500-.5Q13.500-4 10-5.300 8-3 10.500-.5Z', '#5fbf7a')}
      ${flower(-12.3, 1.7, 1.05, '#a9bcff')}${flower(-6.4, -2.6, 1.2, '#fff')}${flower(0, -4, 1.4, '#ffb347', '#fff3c4')}${flower(6.4, -2.6, 1.2, '#c3a6ff')}${flower(12.3, 1.7, 1.05, '#fff')}`,
    beret: `
      <path d="M-15 .5C-20-8-7-12.500 2-11.500S21-7 15 .8Q0-3.600-15 .5Z" fill="#c2503f"/>
      ${line('M1-11.300Q1.200-14 3-14.600', 1.7, '#c2503f')}${line('M-13.500.3Q0-3.700 13.800.6', 2.2, '#8f3528')}${line('M-12-5Q-8-9-1-9.300', 1.4, '#f2a093', 'opacity=".7"')}`,
    bunny: `
      <path d="M-8.500 0C-15-9-13.500-20-10-20.500S-3.500-10-3.500-1ZM8.500 0C15-9 13.500-20 10-20.500S3.500-10 3.500-1Z" fill="#fff"/>
      <path d="M-8-2.500C-11.500-9-11.300-16-9.900-16.300S-5.500-9-5.500-2.500ZM8-2.500C11.500-9 11.300-16 9.900-16.300S5.500-9 5.500-2.500Z" fill="#ffc2d3"/>
      ${line('M-14.500 3Q0-5.500 14.500 3', 2.6, '#fff')}`,
    witch: `
      ${brim(21, 4.2, '#4a3580', '#2f2157')}
      <path d="M-10.500 0C-8-6-4-14.500 3-19.500 6-21.300 10-20 9-17.500 7-18 6-16.500 6.500-14 7.500-8 9-4 10.500 0Q0 3-10.500 0Z" fill="#5a4299"/>
      ${line('M-10-.8Q0 2 10-.8', 3.4, '#ff9f43')}<rect x="-2.700" y="-1.400" width="5.400" height="4.200" rx=".8" fill="none" stroke="#ffe08a" stroke-width="1.300"/>
      ${line('M-6-4.500Q-3-11 1.500-15', 1.1, '#9d86dd', 'opacity=".7"')}`,
    topper: `
      ${brim(16.500, 3.600, '#2c2838', '#17141f')}
      <path d="M-10.500.6-11-14.500Q0-17.500 11-14.500L10.500.6Q0 3.300-10.500.6Z" fill="#2c2838"/>${oval(0, -14.8, 11, 2, '#46405a')}
      ${line('M-10.500-1.200Q0 1.500 10.500-1.200', 3.2, '#e8364f')}${line('M-7.500-12V-4', 1.6, '#fff', 'opacity=".28"')}`,
    clover: `
      ${brim(17, 3.700, '#2f9e5b', '#1d6f3e')}
      <path d="M-10 .6-9-13Q0-15.500 9-13L10 .6Q0 3.300-10 .6Z" fill="#3cb56b"/>${oval(0, -13.2, 9, 1.8, '#63cf8c')}
      ${line('M-9.900-1.200Q0 1.500 9.900-1.200', 3.4, '#1d5f38')}<rect x="-2.900" y="-1.900" width="5.800" height="4.600" rx=".9" fill="none" stroke="#ffd166" stroke-width="1.400"/>
      ${shamrock(6.5, -8.500, 0.95, '#c9f5d7', 14)}`,
    flatcap: `
      <path d="M-15.500 1.500C-18-6-9-11.500 1-11.500 12-11.500 18.500-6 16 1.200Q0-3.200-15.500 1.500Z" fill="#8f8468"/>
      ${line('M-11-6-7.500-9 -4-5.500 -.5-9 3-5.500 6.500-9 10-5.500 12.500-7.500M-13-2 -9.500-4.500 -6-2 -2.500-5 1-2.300 4.500-5 8-2 11.500-4.500 14-2.500', 0.9, '#6d634b', 'opacity=".6"')}
      <path d="M-15 1Q0-4.500 15 1 12.500 5.500 0 4.900-12.500 5.500-15 1Z" fill="#746a50"/>${line('M-15 1Q0-4.500 15 1', 1.1, '#554d38')}${oval(1, -11.4, 1.7, 0.9, '#6d634b')}
      ${shamrock(9.500, -4.200, 1.15, '#3cb56b', 10)}`,
    snowdrops: `
      ${line('M-14.500 2.500Q-8-4.500 0-4.800T14.500 2.500', 1.8, '#4aa564')}${shape('M-9-3Q-12-9-7.500-10.500-6-6-9-3ZM9-3Q12-9 7.500-10.500 6-6 9-3ZM-2.500-5Q-4.500-11 0-12.500 4.500-11 2.500-5Z', '#5fbf7a')}
      ${snowdrop(-12.3, 0.5, 14)}${snowdrop(-6.3, -4, 8)}${snowdrop(0, -5.400, 0)}${snowdrop(6.3, -4, -8)}${snowdrop(12.3, 0.5, -14)}`,
    gorse: `
      ${line('M-14.500 3Q-8-4 0-4.300T14.500 3', 1.8, '#3f8f52')}${shape('M-9-2Q-13-6.500-9.500-8-6.500-5-9-2ZM9-2Q13-6.500 9.500-8 6.500-5 9-2Z', '#57ad6b')}
      ${line('M-14.500 3Q-20 6-19 12M-14.500 3Q-17 6-16 10.500', 1.8, '#ff9f43')}${line('M14.500 3Q20 6 19 12M14.500 3Q17 6 16 10.500', 1.8, '#ffd23f')}
      ${flower(-12.5, 1.2, 1.15, '#ffd23f', '#f08c1a')}${flower(-7.3, -2.8, 0.95, '#fff', '#ffc2d3')}${flower(-1.8, -5, 1.35, '#ffe066', '#f08c1a')}${flower(4.3, -4.3, 0.95, '#fff', '#ffc2d3')}${flower(8.6, -1.8, 1.2, '#ffd23f', '#f08c1a')}${flower(13.2, 2, 0.9, '#fff', '#ffc2d3')}`,
    boater: `
      ${brim(19, 3.900, '#f8e3ab', '#cfa14f')}
      <path d="M-10.500 .4-10.200-9Q0-11.300 10.200-9L10.500 .4Q0 3.200-10.500 .4Z" fill="#fbeabc"/>${oval(0, -9.1, 10.2, 1.8, '#fff4d6')}
      ${line('M-10.300-1.700Q0 1.100 10.300-1.700', 4, '#2440b8')}${line('M-10.300-1.700Q0 1.100 10.300-1.700', 1.1, '#fff')}${line('M-9.500-6Q0-3.800 9.500-6M-15 1Q-13 2.400-10 2.900M15 1Q13 2.400 10 2.900', 0.7, '#d9b468', 'opacity=".8"')}`,
    harvest: `
      ${wheat(-11.500, 0, -40)}${wheat(-6.5, -2, -21)}${wheat(6.5, -2, 21)}${wheat(11.500, 0, 40)}${wheat(0, -3, 0)}
      ${line('M-14.500 3Q0-6 14.500 3', 2.4, '#b9782a')}${flower(-7.5, -1, 1.1, '#ef4b5f', '#3a1420')}${flower(7.5, -1, 1.1, '#ef4b5f', '#3a1420')}
      ${oval(-2.6, -2.3, 1.7, 1.7, '#3b4fa8')}${oval(2.6, -2.3, 1.7, 1.7, '#3b4fa8')}${oval(0, -4.2, 1.8, 1.8, '#4f66c9')}${oval(-0.5, -4.8, 0.5, 0.5, '#fff', 'opacity=".7"')}`,
    antlers: `
      ${line('M-6.500-.5C-7-7-9.500-11-14.500-16M-7.300-6.500Q-12-7.500-16-5.500M-10-11.500Q-9.500-15.500-7-18', 2.7, '#8a5a34')}${line('M6.500-.5C7-7 9.500-11 14.500-16M7.300-6.500Q12-7.500 16-5.500M10-11.500Q9.500-15.500 7-18', 2.7, '#8a5a34')}
      ${line('M-7.200-3Q-8-8-11.500-12.300M7.200-3Q6.800-8 10-12.300', 0.8, '#c79467', 'opacity=".9"')}${line('M-14.500 3Q0-5.500 14.500 3', 2.8, '#c2263f')}
      ${shape('M-1-1.500Q-3-6-9-4.500-7.500 .5-1-1.500ZM1-1.500Q3-6 9-4.500 7.500 .5 1-1.500Z', '#3c9a62')}${oval(-1.6, -1.6, 1.7, 1.7, '#ef4b5f')}${oval(1.6, -1.6, 1.7, 1.7, '#ef4b5f')}${oval(0, -4, 1.7, 1.7, '#ff6b7d')}`,
    shell: `
      <path d="M-14.500 1.500C-16-10-7.500-17 0-17S16-10 14.500 1.500L11-2.300 7.300 2.200 3.600-2.600 0 1.900-3.600-2.600-7.300 2.200-11-2.300Z" fill="#fffaf0"/>
      <path d="M9.500-12.700C13.500-9 15.300-4 14.500 1.500L11-2.300 8.600.6Q12-6 9.500-12.700Z" fill="#f0dfc4"/>${line('M-9.500-7Q-7.500-12.500-2.500-14', 1.5, '#fff')}
      ${oval(-4, -7, 0.9, 0.8, '#e6cfa8')}${oval(3.5, -11, 0.8, 0.7, '#e6cfa8')}${oval(5.5, -5, 1, 0.9, '#e6cfa8')}${oval(-8.5, -4, 0.7, 0.6, '#e6cfa8')}`,
    crown: `
      <path d="M-12 2-14-10-7-4.500 0-13 7-4.500 14-10 12 2Q0-1.500-12 2Z" fill="#ffd257"/>
      <path d="M-12 2-12.600-1.500Q0-5 12.600-1.500L12 2Q0-1.500-12 2Z" fill="#e8a92e"/>
      ${oval(-14, -10.4, 1.7, 1.7, '#ff7fa5')}${oval(0, -13.6, 1.9, 1.9, '#7fd3ff')}${oval(14, -10.4, 1.7, 1.7, '#ff7fa5')}
      ${oval(-6.5, -1.1, 1.2, 1.2, '#ef4b5f')}${oval(0, -1.8, 1.4, 1.4, '#4f73ff')}${oval(6.5, -1.1, 1.2, 1.2, '#3cb56b')}${line('M-11.300-6-10.300-2.500', 1, '#fff', 'opacity=".7"')}`,
    cowboy: `
      <path d="M-22-3C-17 4-9 4.500 0 4.500S17 4 22-3C19-1.500 14-1 10-1H-10C-14-1-19-1.500-22-3Z" fill="#a8683a"/>
      <path d="M-11 0C-11-8-9-13-5-12.500-2.500-12-1.500-10.500 0-10.500S2.500-12 5-12.500C9-13 11-8 11 0Q0 3-11 0Z" fill="#c07f4a"/>
      ${line('M-10.900-1.300Q0 1.600 10.900-1.300', 2.6, '#6d3d1c')}${line('M-8-8.500Q-7-11-5-10.800', 1.1, '#f0c194', 'opacity=".7"')}${star(0, 0.4, 0.55, '#ffd166')}`,
    chef: `<g transform="translate(0 2.200)">
      <path d="M-11-3C-19-4-18.500-14-11-13.500-9-19.500 8.500-20 11-13.500 18.500-14 19-4 11-3Z" fill="#fff"/>
      <path d="M-11.500 1.500-11-5Q0-7.500 11-5L11.500 1.500Q0-1.500-11.500 1.500Z" fill="#eef1fb"/>
      ${line('M-6-6.500Q-7-10-5.500-12.500M0-7.200V-12M6-6.500Q7-10 5.500-12.500', 1, '#cdd5ec')}</g>`,
    pirate: `<g transform="translate(0 3)">
      <path d="M-20 1.500C-15-4-13-12 0-14.500 13-12 15-4 20 1.500 12-3 6-3.500 0-3.500S-12-3-20 1.500Z" fill="#2b2735"/>
      ${line('M-19 .8C-14-5-12-11.500 0-13.700 12-11.500 14-5 19 .8', 1.4, '#ffd166')}
      ${oval(0, -8.6, 2.7, 2.4, '#fff')}<rect x="-1.500" y="-7.200" width="3" height="2" rx=".6" fill="#fff"/>${oval(-1, -8.6, 0.7, 0.8, '#2b2735')}${oval(1, -8.6, 0.7, 0.8, '#2b2735')}${line('M-4.500-5.300 4.500-6.900M-4.500-6.900 4.500-5.300', 0.9, '#fff', 'opacity=".9"')}</g>`,
    wizard: `
      ${brim(20, 4.200, '#6a3fd1', '#452596')}
      <path d="M-11 .3C-7-7-3-15-2-21.500-.5-22.500 2-22 3-20 5-13 8-6 11 .3Q0 3.200-11 .3Z" fill="#7d51e6"/>
      ${line('M-10.300-.8Q0 2.200 10.300-.8', 2.6, '#ffd166')}${star(-3, -6, 0.62, '#ffe08a')}${star(3.6, -9.5, 0.45, '#ffe08a')}${star(0, -15, 0.4, '#fff')}`,
    sleuth: `
      <path d="M-14 1C-14.500-9-8-13.500 0-13.500S14.500-9 14 1Q0-3-14 1Z" fill="#b98a5a"/>
      ${line('M-11-5Q0-9.500 11-5M-7-10.500Q0-13 7-10.500M-7 .2V-10.500M0-1V-13M7 .2V-10.500', 1, '#7f5630', 'opacity=".55"')}
      <path d="M-15 .5Q0-4.500 15 .5 11 6 0 5.800-11 6-15 .5Z" fill="#a37546"/>${line('M-15 .5Q0-4.500 15 .5', 1.2, '#7f5630')}
      ${line('M0-13.300-4.500-15.800M0-13.300 4.500-15.800', 2, '#e8364f')}${oval(0, -13.6, 1.5, 1.3, '#e8364f')}`,
    builder: `
      <path d="M-14.500 1C-15.500-9-8-14.500 0-14.500S15.500-9 14.500 1Z" fill="#ffc53d"/>
      <path d="M-3.200-14.700Q0-16.500 3.200-14.700L3.800-.8Q0-1.600-3.800-.8Z" fill="#ffd976"/>${line('M-9.500-1.500Q-10-8-7-11.500M9.500-1.500Q10-8 7-11.500', 1.2, '#d99a1e', 'opacity=".8"')}
      <path d="M-18 2.600Q-17-.6-12-1.200 0-2.600 12-1.200 17-.6 18 2.600 9-.2 0-.2T-18 2.600Z" fill="#eda928"/>${line('M-12.300-4Q-11.700-8-9.800-10', 1.2, '#fff', 'opacity=".7"')}`,
    bee: `
      ${line('M-5.500-1Q-7-8-10.500-10.500M5.500-1Q7-8 10.500-10.500', 1.5, '#2c2430')}${oval(-11, -11.5, 2.6, 2.6, '#ffd23f')}${oval(11, -11.5, 2.6, 2.6, '#ffd23f')}
      ${oval(-11.7, -12.3, 0.8, 0.8, '#fff')}${oval(10.3, -12.3, 0.8, 0.8, '#fff')}`,
    dino: `
      ${shape('M-14 1.500-11.500-7.500-6-2.500ZM14 1.500 11.500-7.500 6-2.500Z', '#ff9f43')}${shape('M-7-1.500 0-13.500 7-1.500Q0-4-7-1.500Z', '#ffb45e')}${line('M-3-4.500 0-10', 1, '#fff', 'opacity=".55"')}`,
    pumpkin: `
      ${shape('M-2.600 0Q-3-7-7-9.500-3.500-12.500 0-10.500 1-5 2.800 0Q0-1-2.600 0Z', '#4d8a45')}${line('M2-5Q8-9.500 10-5.500T6.500-3', 1.2, '#5fa556')}${shape('M-3-2Q-10-7.500-13.500-1.500-8 1.500-3-2Z', '#5fa556')}`,
    astronaut: `
      ${oval(0, 12.5, 26.5, 21.5, '#dfe9ff', 'opacity=".18"')}${oval(0, 12.5, 26.5, 21.5, 'none', 'stroke="#fff" stroke-width="1.800"')}
      ${line('M-20.500 4.500Q-16-3-8-5.500', 2.4, '#fff', 'opacity=".85"')}${line('M-22.500 10-22 7.800', 2, '#fff', 'opacity=".8"')}
      ${line('M15-5.500 18-13.500', 1.6, '#cdd8f5')}${oval(18.4, -14.6, 2.3, 2.3, '#ef4b5f')}`,
  };

  // Drawn over its eyes, a little larger than the rest of it.
  const lens = (x, more) => oval(x, 0, 6.6, 6.3, '#fff', `fill-opacity=".16" stroke="${more}" stroke-width="1.400"`);
  const SPECS = {
    round: `${lens(-8.7, '#5b3a1e')}${lens(8.7, '#5b3a1e')}${line('M-2.200-1Q0-2.600 2.200-1M-15.200-1-18-2M15.200-1 18-2', 1.4, '#5b3a1e')}`,
    hearts: [-8.7, 8.7].map((x) => `<g transform="translate(${x} .8) scale(1.750 1.650)">${shape('M0 3.600C-5.500-.4-4-4.600-1.600-4.200-.6-4 0-3 0-3S.6-4 1.600-4.200C4-4.600 5.500-.4 0 3.600Z', '#ff3f6f', 'fill-opacity=".55" stroke="#d81b4c" stroke-width=".8"')}</g>`).join('') + line('M-3-1.500Q0-3 3-1.500', 1.4, '#d81b4c'),
    patch: `${line('M-17.500-5.500Q-3-9.500 16.500-4.500', 1.4, '#1d1825')}<path d="M2.700-5.500Q8.700-7.700 14.600-5 15.500 5.500 8.700 6 2 5.500 2.700-5.500Z" fill="#1d1825"/>${line('M5-3.700Q8-4.700 11-4', 1, '#fff', 'opacity=".35"')}`,
    monocle: `${oval(8.7, 0, 6.8, 6.6, '#fff', 'fill-opacity=".2" stroke="#e8a92e" stroke-width="1.500"')}${line('M14.500 3.500Q17.500 9 14 15', 0.8, '#e8a92e')}${line('M5-2.700Q6.200-4.300 8-4.700', 1.1, '#fff', 'opacity=".85"')}`,
    mask: `<path fill-rule="evenodd" d="M-18.500-6Q-9-9.500 0-5.500 9-9.500 18.500-6 19 5 9.500 7.200 3.500 7 0 2.800-3.500 7-9.500 7.200-19 5-18.500-6ZM-13.900 0a5.200 5.200 0 1 0 10.400 0a5.200 5.200 0 1 0-10.400 0ZM3.500 0a5.200 5.200 0 1 0 10.400 0a5.200 5.200 0 1 0-10.400 0Z" fill="#2440b8"/>`,
    joyce: `${lens(-8.7, '#2c2838')}${lens(8.7, '#2c2838')}${line('M-2.200-1Q0-2.600 2.200-1M-15.200-1-18-2M15.200-1 18-2', 1, '#2c2838')}${shape('M0 9.600C-2 8.400-6 8.400-9 10.700-5 12-2 11.800 0 10.700 2 11.800 5 12 9 10.700 6 8.400 2 8.400 0 9.600Z', '#5a3a26')}`,
    tash: `${lens(-8.7, '#1d1825')}${lens(8.7, '#1d1825')}${line('M-2.200-1Q0-2.600 2.200-1', 1.6, '#1d1825')}${line('M-14.500-8.300Q-9-11.500-4-8.300M14.500-8.300Q9-11.500 4-8.300', 2.4, '#3a2417')}
      <path d="M0 9.500C-3 7.500-9 8.500-12 6-11 12-4 14 0 11.300 4 14 11 12 12 6 9 8.500 3 7.500 0 9.500Z" fill="#3a2417"/>`,
  };

  const NECKS = {
    bow: (colour, dark) => `${shape('M0 0C-3-4-8-4.500-8.500-3.500S-9 3-8.500 4-3 4 0 0ZM0 0C3-4 8-4.500 8.500-3.500S9 3 8.500 4 3 4 0 0Z', colour)}${line('M-7-1.800-3.500-.4M7-1.800 3.500-.4', 0.8, dark)}<rect x="-2" y="-2.200" width="4" height="4.400" rx="1.300" fill="${dark}"/>`,
    kerchief: `${shape('M-10.500-4Q0 .8 10.500-4 7 2.500 0 5.500-7 2.500-10.500-4Z', '#e8364f')}${oval(-4, -0.5, 0.75, 0.75, '#fff')}${oval(0, 2.7, 0.75, 0.75, '#fff')}${oval(4, -0.5, 0.75, 0.75, '#fff')}${oval(0, 0.2, 0.7, 0.7, '#fff')}`,
    tie: `${shape('M-2.500-3.500H2.500L1.500-.6 3.300 3.500 0 5.800-3.300 3.500-1.500-.6Z', '#4f73ff')}${line('M-1.700 1 1.700-.6M-2.300 3.600 2.500 1.400', 1, '#fff', 'opacity=".8"')}${line('M-2.200-.6H2.200', 0.9, '#2a49c4')}`,
    // Woven of rushes, on the eve of her day.
    cross: `<g transform="translate(0 1.600) scale(.780)">${line('M0 0V-6.800M0 0H6.800M0 0V6.800M0 0H-6.800', 3, '#a9862f')}${line('M-.700-6.500V0M.800-6.500V0M6.500-.700H0M6.500.800H0M.700 6.500V0M-.800 6.500V0M-6.500.700H0M-6.500-.800H0', 0.9, '#e6cb74')}
      <path d="M0-3.400 3.400 0 0 3.400-3.400 0Z" fill="#c9a24a"/><path d="M0-1.700 1.700 0 0 1.700-1.700 0Z" fill="#f2dd92"/>${line('M-1.800-5.500H1.800M5.500-1.800V1.800M-1.800 5.500H1.800M-5.500-1.800V1.800', 0.9, '#7d6120')}</g>`,
    bell: `${oval(0, 1, 3.3, 3.2, '#ffd166')}${oval(-1, 0, 0.9, 0.9, '#fff3c4')}${line('M-2.800 1.500H2.800', 0.8, '#b57b13')}${oval(0, 3, 0.9, 0.8, '#8a5c0c')}`,
  };

  // What hangs behind it, from its shoulders.
  const cloak = (fill, inner) =>
    `<path d="M-16-31C-25-20-29-8-27.500-.5-19 2.500 19 2.500 27.500-.5 29-8 25-20 16-31Z" fill="${fill}"/>
    ${line('M-22-19Q-25-9-24.500-1M22-19Q25-9 24.500-1', 1.5, inner, 'opacity=".7"')}`;
  const CAPES = {
    red: cloak('#e8364f', '#a81e34'),
    green: `${cloak('#2f8f5b', '#1c6b40')}${line('M-27.300-.6C-19 2.300 19 2.300 27.300-.6', 1.6, '#ffd166')}`,
    purple: cloak('#5a35b8', '#3c2087'),
    black: cloak('#2c2540', '#e8364f'),
    royal: `${cloak('#c2263f', '#8d1428')}${line('M-27.300-.8C-19 2.200 19 2.200 27.300-.8', 4, '#fff')}${[-22, -14, -6, 2, 10, 18].map((x) => oval(x + 2, 1, 0.7, 1.1, '#2c2540')).join('')}`,
    wings: `${oval(-23, -29, 9, 6.5, '#eaf4ff', 'opacity=".85" transform="rotate(32 -23 -29)"')}${oval(23, -29, 9, 6.5, '#eaf4ff', 'opacity=".85" transform="rotate(-32 23 -29)"')}${line('M-19-27-27-32M19-27 27-32', 0.8, '#a9c4ea')}`,
    pack: '<rect x="-25.500" y="-29" width="51" height="21" rx="6" fill="#c9d3ec"/><rect x="-25.500" y="-29" width="51" height="7" rx="3.500" fill="#e9eefb"/>',
  };

  // Cloth: a tile, w by h, repeated all over it.
  const tile = (w, h, ...parts) => ({ w, h, art: parts.join('') });
  const plain = (colour, w, h) => `<rect width="${w}" height="${h}" fill="${colour}"/>`;
  const moon = (x, y, size) => shape('M1.500-4A4.200 4.200 0 1 0 4 2 3.500 3.500 0 0 1 1.500-4Z', '#ffe08a', `transform="translate(${x} ${y}) scale(${size})"`);
  const CLOTH = {
    night: tile(16, 16, plain('#a893f2', 16, 16), moon(4, 5, 0.8), star(12, 12.5, 0.48, '#fff'), oval(12, 4, 0.7, 0.7, '#fff'), oval(3.5, 13, 0.6, 0.6, '#d9cfff')),
    teddy: tile(14, 12, plain('#ffe9c7', 14, 12), oval(3.5, 3.5, 1.6, 1.6, '#f0a860'), oval(10.5, 9.5, 1.6, 1.6, '#8fb0ff')),
    snow: tile(
      12, 22, plain('#d5304a', 12, 22), line('M0 5 3 2 6 5 9 2 12 5', 1.7, '#fff'), line('M0 8.700 3 5.700 6 8.700 9 5.700 12 8.700', 1, '#7fd3a0'),
      shape('M6 11 9.500 17.500H2.500Z', '#3c9a62'), oval(0, 14.5, 0.9, 0.9, '#fff'), oval(12, 14.5, 0.9, 0.9, '#fff'), oval(6, 20, 0.8, 0.8, '#fff'), oval(6, 10.9, 0.8, 0.8, '#ffe08a'),
    ),
    fir: tile(
      14, 20, plain('#23744a', 14, 20), line('M0 3H14M0 17H14', 1.2, '#fff'), line('M0 10 3.500 6.500 7 10 10.500 6.500 14 10 10.500 13.500 7 10 3.500 13.500Z', 1.1, '#ffd9de'),
      oval(3.5, 10, 1, 1, '#ef4b5f'), oval(10.5, 10, 1, 1, '#ef4b5f'),
    ),
    aran: tile(
      14, 9, plain('#f7efdb', 14, 9), line('M1.500 0Q5.500 2.250 1.500 4.500T1.500 9M5 0Q1 2.250 5 4.500T5 9', 1.2, '#d9c9a0'), line('M8 0V9M13 0V9', 0.8, '#e6d9b8'),
      line('M10.500 0 12 2.250 10.500 4.500 9 2.250ZM10.500 4.500 12 6.750 10.500 9 9 6.750Z', 0.8, '#d9c9a0'),
    ),
    shamrock: tile(14, 14, plain('#2f9e5b', 14, 14), shamrock(4, 5, 0.95, '#a5ebbd', -8), shamrock(11, 12, 0.8, '#6fd394', 12)),
    chick: tile(11, 10, plain('#ffd93f', 11, 10), line('M2 2.500Q3.500 4.500 5 2.500M7.500 7.500Q9 9.500 10.500 7.500', 1, '#f0b324')),
    beach: tile(18, 16, plain('#12a594', 18, 16), flower(4.5, 4.5, 1.05, '#fff'), flower(13.5, 12, 1.05, '#ffb347', '#fff3c4'), shape('M11 4Q14 1 16 3.500 13.500 6 11 4ZM1.500 12Q4 9 6.500 11.500 4 14 1.500 12Z', '#7fe0b8')),
    stripes: tile(8, 7, plain('#fff', 8, 7), '<rect width="8" height="3.200" fill="#2b3f86"/>'),
    bee: tile(10, 11, plain('#ffd23f', 10, 11), '<rect width="10" height="5" fill="#33293a"/>'),
    dino: tile(15, 14, plain('#58c27d', 15, 14), oval(4, 4, 2, 1.7, '#3fa364'), oval(11.5, 10.5, 1.6, 1.4, '#3fa364'), oval(11, 3, 0.8, 0.8, '#8fe0ab')),
    pumpkin: tile(13, 40, plain('#ff8b2e', 13, 40), '<rect width="2" height="40" fill="#e06d14"/><rect x="2" width="1.500" height="40" fill="#ffab5e"/>'),
    space: tile(20, 40, plain('#f1f4fd', 20, 40), line('M0 26H20', 1.6, '#4f73ff'), line('M0 29H20', 0.9, '#ef4b5f')),
    suit: tile(6, 6, plain('#2c2838', 6, 6)),
    hero: tile(6, 6, plain('#2f55e0', 6, 6)),
  };
  // How it is cut: round the face alone, or low, with the whole head out. rim: the colour and width of its edge.
  const suit = (cloth, rim, wide = 3) => ({ cloth: CLOTH[cloth], cut: 'hood', rim, wide });
  const jumper = (cloth, rim, wide = 3.4) => ({ cloth: CLOTH[cloth], cut: 'neck', rim, wide });
  const scarf = (rim, tail) => ({ cut: 'neck', rim, wide: 5.5, tail });
  const ends = (colour, dark) =>
    `<path d="M5-4 11.300-3 12.300 2.900 6.200 3.700Z" fill="${colour}"/>${line('M6 .6 11.800-.2', 1.6, dark)}${line('M6.800 3.600V5M9 3.300 9.200 4.800M11.300 3 11.700 4.400', 1, colour)}`;

  // Whole outfits. sleeves: the colour of its legs.
  const OUTFITS = {
    bare: {},
    helmet: { hat: 'helmet' },
    pyjamas: { hat: 'nightcap', wrap: suit('night', '#fff'), sleeves: '#a893f2' },
    teddies: { hat: 'nightcap', wrap: suit('teddy', '#ffb95e'), sleeves: '#ffe9c7' },
    christmas: { hat: 'santa', wrap: jumper('snow', '#fff'), sleeves: '#d5304a' },
    reindeer: { hat: 'antlers', wrap: jumper('fir', '#fff'), sleeves: '#23744a', neck: NECKS.bell },
    newyear: { hat: 'party', neck: NECKS.bow('#ffd166', '#e09a1c') },
    brigid: { hat: 'snowdrops', cape: 'green', neck: NECKS.cross },
    valentine: { specs: 'hearts', neck: NECKS.bow('#ff3f6f', '#c2184a') },
    pigday: { hat: 'crown', cape: 'royal' },
    // Green, white and orange.
    clover: { hat: 'clover', wrap: jumper('shamrock', '#fff', 2.6), sleeves: '#2f9e5b', neck: NECKS.bow('#ff9430', '#d96c0c') },
    aran: { hat: 'flatcap', wrap: jumper('aran', '#fffaf0', 3.6), sleeves: '#f7efdb' },
    fool: { specs: 'tash' },
    easter: { hat: 'bunny', neck: NECKS.bow('#8fb0ff', '#4f73ff') },
    chick: { hat: 'shell', wrap: suit('chick', '#fff3b8', 2.4), sleeves: '#ffd93f' },
    bealtaine: { hat: 'gorse', neck: NECKS.bow('#ffd23f', '#e09a1c') },
    bloomsday: { hat: 'boater', specs: 'joyce', neck: NECKS.bow('#2440b8', '#152a80') },
    lughnasa: { hat: 'harvest', neck: NECKS.kerchief },
    halloween: { hat: 'pumpkin', wrap: suit('pumpkin', '#c9590c', 1.6), sleeves: '#ff8b2e' },
    witch: { hat: 'witch', cape: 'black' },
    winter: { hat: 'bobble', wrap: scarf('#2fae9b', ends('#2fae9b', '#f4fffb')) },
    spring: { hat: 'flowers' },
    summer: { hat: 'straw', wrap: jumper('beach', '#7fe0b8', 2), sleeves: '#12a594' },
    autumn: { hat: 'beret', wrap: scarf('#e59a3c', ends('#e59a3c', '#c2503f')) },
    monday: { specs: 'round', neck: NECKS.tie },
    builder: { hat: 'builder' },
    sleuth: { hat: 'sleuth', specs: 'monocle' },
    reader: { specs: 'round' },
    grand: { hat: 'topper', specs: 'monocle', neck: NECKS.bow('#e8364f', '#a81e34'), wrap: jumper('suit', '#fff', 2.2), sleeves: '#2c2838' },
    chef: { hat: 'chef', neck: NECKS.kerchief },
    pirate: { hat: 'pirate', specs: 'patch', wrap: jumper('stripes', '#e8364f'), sleeves: '#fff' },
    cowboy: { hat: 'cowboy', neck: NECKS.kerchief },
    wizard: { hat: 'wizard', cape: 'purple' },
    hero: { specs: 'mask', cape: 'red', wrap: jumper('hero', '#ffd166', 2), sleeves: '#2f55e0' },
    bee: { hat: 'bee', cape: 'wings', wrap: suit('bee', '#33293a', 1.8), sleeves: '#33293a' },
    dino: { hat: 'dino', wrap: suit('dino', '#8fe0ab', 2.2), sleeves: '#58c27d' },
    astronaut: { hat: 'astronaut', cape: 'pack', wrap: jumper('space', '#9db1e6', 2.6), sleeves: '#f1f4fd' },
  };
  // What it dresses up as for fun, one after the other.
  const COSTUMES = ['pirate', 'dino', 'wizard', 'cowboy', 'bee', 'astronaut', 'chef', 'hero', 'grand', 'witch'];

  // Easter Sunday of a year, by the Gregorian reckoning.
  function easter(year) {
    const a = year % 19;
    const b = Math.floor(year / 100);
    const c = year % 100;
    const d = (19 * a + b - Math.floor(b / 4) - Math.floor((b - Math.floor((b + 8) / 25) + 1) / 3) + 15) % 30;
    const e = (32 + 2 * (b % 4) + 2 * Math.floor(c / 4) - d - (c % 4)) % 7;
    const m = Math.floor((a + 11 * d + 22 * e) / 451);
    const n = d + e - 7 * m + 114;
    return new Date(year, Math.floor(n / 31) - 1, (n % 31) + 1);
  }
  // How many days it is after Easter Sunday, or before it if less than 0.
  const sinceEaster = (day) =>
    Math.round((new Date(day.getFullYear(), day.getMonth(), day.getDate()) - easter(day.getFullYear())) / 864e5);
  // From Palm Sunday to Easter Monday.
  const isEaster = (day) => sinceEaster(day) >= -7 && sinceEaster(day) <= 1;

  // What Ireland keeps, each for a week or longer: from its first day to its last, as month and day, and what it wears
  // for it, turn about. The first of two is worn on odd days, as the great days are: the 17th, the 31st and the 25th.
  const FEASTS = [
    // Until Nollaig na mBan, the last day of Christmas.
    [101, 106, 'newyear', 'grand'],
    // Imbolc: St Brigid's Day and the bank holiday for it.
    [201, 207, 'brigid'],
    [208, 214, 'valentine'],
    // St Patrick's Day, with the festival around it.
    [311, 318, 'clover', 'aran'],
    // Bealtaine, the first of summer, and its bank holiday.
    [501, 507, 'bealtaine'],
    // Up to Bloomsday, the 16th, and the day after it.
    [611, 617, 'bloomsday'],
    // Lughnasa, the first of the harvest, and its bank holiday.
    [801, 807, 'lughnasa'],
    // Oíche Shamhna, with the bank holiday before it and Samhain after.
    [1025, 1101, 'halloween', 'witch'],
    // From the day the tree is put up.
    [1208, 1228, 'christmas', 'reindeer'],
    [1229, 1231, 'newyear', 'grand'],
  ];
  // Two jokes, which are good for a day.
  const JOKES = { 301: 'pigday', 401: 'fool' };
  function feastOn(day) {
    const date = (day.getMonth() + 1) * 100 + day.getDate();
    const feast = FEASTS.find(([from, to]) => date >= from && date <= to);
    if (feast) {
      const [, , ...worn] = feast;
      return worn[(day.getDate() + 1) % worn.length];
    }
    if (isEaster(day)) return sinceEaster(day) % 2 ? 'chick' : 'easter';
    return JOKES[date];
  }

  // By month, at the weekend, north of the equator.
  const SEASONS = 'winter winter spring spring spring summer summer summer autumn autumn autumn winter'.split(' ');
  const isLate = (day) => day.getHours() >= 22 || day.getHours() < 7;

  // What it wears at a time, in a place: for bed at night, for a feast while it lasts, for the work of the page it is
  // on, for the weather at the weekend, and a tie on a Monday morning. On any other day it is a plain piggy.
  function outfitFor(day, place) {
    const feast = !isLate(day) && feastOn(day);
    if (feast) return feast;
    // It reads what is on the sheet, whatever the hour.
    if (place === 'sheet') return 'reader';
    if (isLate(day)) return day.getDate() % 2 ? 'pyjamas' : 'teddies';
    if (place === 'goals') return 'builder';
    if (place === 'trends') return 'sleuth';
    if (place === 'sun') return 'newyear';
    const week = day.getDay();
    if (week === 0 || week === 6) return SEASONS[day.getMonth()];
    return week === 1 && day.getHours() < 12 ? 'monday' : 'bare';
  }

  window.PiggyClothes = { HATS, SPECS, CAPES, OUTFITS, COSTUMES, outfitFor, feastOn, isEaster, isLate };
}

'use strict';
// The weather on a sheet. A sheet has no sky of its own: snow lies along its upper edge, a still picture that is
// drawn anew only when the weather, the depth, the sheet's width or the theme changes.
{
  const { $, $$ } = kit;
  const { air, sheet, skyArt: art } = budget;
  // The snow stands this far above the edge, and the canvas holds its round corners as well.
  const ABOVE = 24;
  const HIGH = 60;
  // A panel that fills the window has no edge for anything to lie on.
  const FULL = '.recap, .gl-done';
  const widths = new WeakMap(); // how wide each panel was when last drawn
  const panels = () => $$(':scope > .panel', sheet);

  // The canvas goes with the slab, so it moves with it, and lies under the grip, the title and Close.
  function lay(panel) {
    const slab = $(':scope > .slab', panel);
    let canvas = $(':scope > .wx-rim', slab);
    const W = panel.clientWidth;
    widths.set(panel, W);
    if (air.lying() !== 'snow' || !(air.level > 0) || !W || panel.matches(FULL)) return void canvas?.remove();
    canvas ||= slab.appendChild(art.layer('rim'));
    art.size(canvas, W, HIGH);
    // A slab grows out of its row, and the snow with it.
    canvas.style.width = '100%';
    const ctx = canvas.getContext('2d');
    ctx.translate(0, ABOVE);
    art.edge(ctx, W, { dark: getComputedStyle(slab).backgroundColor !== 'rgb(255, 255, 255)' });
  }
  const layAll = () => panels().forEach(lay);

  const resized = new ResizeObserver((entries) => {
    for (const { target } of entries) if (target.clientWidth !== widths.get(target)) lay(target);
  });
  // A sheet, and each step within one, is a new panel.
  new MutationObserver(() => {
    resized.disconnect();
    for (const panel of panels()) {
      lay(panel);
      resized.observe(panel);
    }
  }).observe(sheet, { childList: true });
  air.hears(layAll);
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', layAll);
}

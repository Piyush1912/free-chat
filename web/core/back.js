// Drift: the phone back button. A sheet or an open chat is a layer over
// the page. Opening one adds a single extra history entry (Drift has one
// page and one address, so one entry is enough), and back closes the top
// layer instead of leaving Drift.
//
// A layer closed some other way (its own button, Escape) leaves the entry
// in place for the next layer to reuse. Going back from it with nothing
// open goes back once more, so no press is lost. Never calling
// history.back() on a close means a reload or a new address right after
// a close is never cut short.

const layers = [];
let armed = false; // the extra history entry exists and is current
let armedAt = ''; // the address when it was added

const isAnyOpen = () => layers.some((layer) => layer.isOpen());

function arm() {
  if (armed) return;
  history.pushState({ driftLayer: true }, '');
  armed = true;
  armedAt = location.href;
}

addEventListener('popstate', () => {
  if (!armed) return;
  armed = false;
  // A new address (Control panel sets #desk) also fires popstate. That is
  // a move, not the back button; our entry never changes the address.
  if (location.href !== armedAt) return;
  // A chat can end in many ways (they leave, a block, sign-out); a layer
  // that is no longer open is dropped here, not by each of those paths.
  while (layers.length && !layers.at(-1).isOpen()) layers.pop();
  const top = layers.pop();
  if (!top) { history.back(); return; } // nothing open: a real back
  top.close();
  if (isAnyOpen()) arm();
});

// pushLayer registers something back should close. close shuts it;
// isOpen says whether it still is. The returned release is called when
// the layer closes some other way.
export function pushLayer(close, isOpen) {
  const layer = { close, isOpen };
  layers.push(layer);
  arm();
  return function release() {
    const i = layers.indexOf(layer);
    if (i >= 0) layers.splice(i, 1);
  };
}

// Shared by the two windows that ask about somebody by name (ask.css).
(function () {
  "use strict";

  function shown(selector) {
    var all = document.querySelectorAll(selector);
    for (var i = 0; i < all.length; i++) {
      if (all[i].getClientRects().length > 0) return all[i];
    }
    return null;
  }

  // The name stays where it is while it leaves room for something else,
  // and the buttons too while there is room left between the two.
  function settle() {
    var root = document.documentElement;
    root.classList.remove("liro-name-stays", "liro-actions-stay");
    var name = shown(".identity");
    var actions = shown(".actions");
    if (!name || !actions) return;
    var room = root.clientHeight;
    if (name.offsetHeight > room * 0.5) return;
    root.classList.add("liro-name-stays");
    if (name.offsetHeight + actions.offsetHeight <= room * 0.7) {
      root.classList.add("liro-actions-stay");
    }
  }

  // The name is what a window opens on. Focus alone would scroll to the
  // button that has it, which is below the name.
  window.liroAskShow = function (focused) {
    settle();
    focused.focus({ preventScroll: true });
    window.scrollTo(0, 0);
  };

  // What Go sizes the window from.
  window.liroAskSize = function () {
    var root = document.documentElement;
    return JSON.stringify({
      width: window.innerWidth,
      height: window.innerHeight,
      needed: root.scrollHeight,
      screenHeight: window.screen.availHeight
    });
  };

  window.addEventListener("resize", settle);
})();

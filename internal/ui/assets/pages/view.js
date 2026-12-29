(function () {
  "use strict";

  // One document of a request, to be read before it is approved. Go draws
  // each page into a picture and says how large the page is, in points;
  // this file asks for pages, scales the picture, and closes.

  var state = {
    page: 1,
    pageCount: 1,
    width: 595,
    height: 842,
    scale: 1,
    // "width" and "page" follow the window; "" is a size the person chose.
    fit: "width",
    zoomSteps: [0.5, 0.75, 1, 1.25, 1.5, 2, 3, 4],
    open: false
  };

  // Text a little larger than on paper is easier to read; larger than this
  // it only means more scrolling.
  var WIDEST = 1.6;

  var el = {};
  ["viewport", "canvas", "page-image", "note", "message", "page-input", "page-of",
    "first-btn", "prev-btn", "next-btn", "last-btn", "zoom-in-btn", "zoom-out-btn",
    "zoom-text", "fit-btn", "document-name", "countdown", "close-btn"].forEach(function (id) {
    el[id] = document.getElementById(id);
  });

  function room() {
    var s = getComputedStyle(el.viewport);
    return {
      w: el.viewport.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight),
      h: el.viewport.clientHeight - parseFloat(s.paddingTop) - parseFloat(s.paddingBottom)
    };
  }

  function fitScale() {
    var r = room();
    var byWidth = r.w / state.width;
    var s = state.fit === "page" ? Math.min(byWidth, r.h / state.height) : Math.min(byWidth, WIDEST);
    return s > 0 ? s : 1;
  }

  function draw() {
    if (state.fit) state.scale = fitScale();
    el.canvas.style.width = Math.round(state.width * state.scale) + "px";
    el.canvas.style.height = Math.round(state.height * state.scale) + "px";
    el["page-input"].value = String(state.page);
    el["page-input"].max = String(state.pageCount);
    window.liroSetText(el["page-of"], window.liroT("place.of") + " " + state.pageCount);
    window.liroSetText(el["zoom-text"], Math.round(state.scale * 100) + "%");
    window.liroSetText(el["fit-btn"], window.liroT(state.fit === "width" ? "view.whole_page" : "view.fit_width"));
    var off = !state.open;
    el["first-btn"].disabled = el["prev-btn"].disabled = off || state.page <= 1;
    el["next-btn"].disabled = el["last-btn"].disabled = off || state.page >= state.pageCount;
    el["page-input"].disabled = el["fit-btn"].disabled = off;
    el["zoom-in-btn"].disabled = off || state.scale >= state.zoomSteps[state.zoomSteps.length - 1];
    el["zoom-out-btn"].disabled = off || state.scale <= state.zoomSteps[0];
  }

  var timer = null;
  function ask() {
    if (timer) clearTimeout(timer);
    timer = setTimeout(function () {
      timer = null;
      // As many pixels as the screen has for it, so the text is sharp at
      // 150 % too.
      window.liroAct("page", { page: state.page, scale: state.scale * (window.devicePixelRatio || 1) });
    }, 60);
  }

  function say(text) {
    window.liroSetText(el.note, text || "");
    el.note.hidden = !text;
  }

  function goTo(n) {
    if (!state.open) return;
    if (!(n >= 1)) n = 1;
    n = Math.min(Math.floor(n), state.pageCount);
    if (n === state.page) { draw(); return; }
    state.page = n;
    // The page before must not stand under this one's number.
    el["page-image"].hidden = true;
    say("");
    el.viewport.scrollTop = 0;
    draw();
    ask();
  }

  function zoomTo(next) {
    var vp = el.viewport;
    var at = vp.scrollHeight > vp.clientHeight ? (vp.scrollTop + vp.clientHeight / 2) / vp.scrollHeight : 0.5;
    state.fit = "";
    state.scale = next;
    draw();
    vp.scrollTop = at * vp.scrollHeight - vp.clientHeight / 2;
    ask();
  }

  function step(direction) {
    if (!state.open) return;
    var steps = state.zoomSteps.filter(function (s) {
      return direction > 0 ? s > state.scale + 1e-6 : s < state.scale - 1e-6;
    });
    if (steps.length) zoomTo(direction > 0 ? steps[0] : steps[steps.length - 1]);
  }

  el["first-btn"].addEventListener("click", function () { goTo(1); });
  el["prev-btn"].addEventListener("click", function () { goTo(state.page - 1); });
  el["next-btn"].addEventListener("click", function () { goTo(state.page + 1); });
  el["last-btn"].addEventListener("click", function () { goTo(state.pageCount); });
  el["page-input"].addEventListener("change", function () { goTo(parseInt(el["page-input"].value, 10)); });
  el["zoom-in-btn"].addEventListener("click", function () { step(1); });
  el["zoom-out-btn"].addEventListener("click", function () { step(-1); });
  el["fit-btn"].addEventListener("click", function () {
    state.fit = state.fit === "width" ? "page" : "width";
    draw();
    ask();
  });
  el["close-btn"].addEventListener("click", function () { window.liroSend("cancel"); });

  el.viewport.addEventListener("wheel", function (ev) {
    if (!ev.ctrlKey) return;
    ev.preventDefault();
    step(ev.deltaY < 0 ? 1 : -1);
  }, { passive: false });

  window.addEventListener("resize", function () {
    if (!state.open || !state.fit) return;
    draw();
    ask();
  });

  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape") { window.liroSend("cancel"); return; }
    if (ev.target === el["page-input"]) {
      if (ev.key === "Enter") { goTo(parseInt(el["page-input"].value, 10)); ev.preventDefault(); }
      return;
    }
    var vp = el.viewport;
    // Down through the page first, then on to the next one.
    if (ev.key === "PageDown" && vp.scrollTop + vp.clientHeight >= vp.scrollHeight - 2) {
      goTo(state.page + 1);
      ev.preventDefault();
    } else if (ev.key === "PageUp" && vp.scrollTop <= 2) {
      goTo(state.page - 1);
      ev.preventDefault();
    }
  });

  window.__liroOnMessage = function (payload) {
    switch (payload.type) {
      case "init":
        window.liroApplyStaticStrings();
        window.liroSetText(el["document-name"], payload.name || "");
        window.liroSetText(el.message, window.liroT("view.opening"));
        if (payload.zoomSteps && payload.zoomSteps.length) state.zoomSteps = payload.zoomSteps;
        draw();
        el.viewport.focus();
        return;
      case "failed":
        state.open = false;
        el.canvas.hidden = true;
        window.liroSetText(el.message, payload.text || "");
        el.message.hidden = false;
        draw();
        return;
      case "page":
        // An answer to a page the person has already turned past.
        if (state.open && payload.page !== state.page) return;
        state.page = payload.page;
        state.pageCount = payload.pageCount;
        state.width = payload.width;
        state.height = payload.height;
        el.message.hidden = true;
        el.canvas.hidden = false;
        if (!state.open) {
          state.open = true;
          draw();
          ask();
          return;
        }
        var before = state.scale;
        draw();
        say(payload.note);
        el["page-image"].hidden = !payload.image;
        if (payload.image) el["page-image"].src = payload.image;
        // A page of another shape fits at another size.
        if (state.fit && Math.abs(before - state.scale) > 0.001 && payload.image) ask();
        return;
      case "note":
        say(payload.text);
        return;
      case "countdown":
        window.liroSetText(el.countdown, payload.text || "");
        el.countdown.hidden = !payload.text;
        return;
    }
  };
})();

(function () {
  "use strict";

  var pendingAction = "";
  var pendingAppID = "";
  var pendingOrigin = "";

  // renderPairings draws the applications that may ask this agent to
  // sign (F7 2.4). Every value in a row is caller-supplied and goes in
  // through setText, never innerHTML (SPEC 6.6): a display name is a
  // name and an origin is an origin, neither of them markup.
  function renderPairings(list) {
    var host = document.getElementById("pairings");
    host.innerHTML = "";
    document.getElementById("pairings-empty").hidden = !!(list && list.length);
    (list || []).forEach(function (p) {
      var row = document.createElement("div");
      row.className = "pairing-row";

      var text = document.createElement("div");
      text.className = "pairing-text";
      var name = document.createElement("div");
      name.className = "pairing-name";
      window.liroSetText(name, p.name);
      var origin = document.createElement("code");
      origin.className = "pairing-origin";
      window.liroSetText(origin, p.origin);
      var when = document.createElement("div");
      when.className = "pairing-when liro-text-small liro-text-secondary";
      window.liroSetText(when, p.whenText);
      text.appendChild(name);
      text.appendChild(origin);
      text.appendChild(when);

      var revoke = document.createElement("button");
      revoke.className = "liro-btn liro-btn-secondary liro-btn-compact pairing-revoke";
      revoke.setAttribute("data-app-id", p.appId);
      window.liroSetText(revoke, window.liroT("settings.pairings_revoke"));
      revoke.addEventListener("click", function () {
        pendingAppID = p.appId;
        act("revokePairing");
      });

      row.appendChild(text);
      row.appendChild(revoke);
      host.appendChild(row);
    });
  }

  // renderCloudOrigins draws the servers the person allowed (F14 2). An
  // origin is the one value in a row, caller-supplied in the sense that
  // a server's link chose it, and goes in through setText.
  function renderCloudOrigins(list) {
    var host = document.getElementById("cloud-origins");
    host.innerHTML = "";
    document.getElementById("cloud-origins-empty").hidden = !!(list && list.length);
    (list || []).forEach(function (o) {
      var row = document.createElement("div");
      row.className = "pairing-row";
      var text = document.createElement("div");
      text.className = "pairing-text";
      var origin = document.createElement("code");
      origin.className = "pairing-origin";
      window.liroSetText(origin, o.origin);
      text.appendChild(origin);
      var remove = document.createElement("button");
      remove.className = "liro-btn liro-btn-secondary liro-btn-compact pairing-revoke";
      window.liroSetText(remove, window.liroT("settings.cloud_origins_remove"));
      remove.addEventListener("click", function () {
        pendingOrigin = o.origin;
        act("removeCloudOrigin");
      });
      row.appendChild(text);
      row.appendChild(remove);
      host.appendChild(row);
    });
  }

  function chosenTimestamp() {
    var checked = document.querySelector("input[name=tsa-choice]:checked");
    return checked ? checked.value : "";
  }

  // syncTimestamp shows what the chosen item needs and nothing else: an
  // address only where one is typed, and no level where there is no
  // timestamp, because that is B-B.
  function syncTimestamp() {
    var choice = chosenTimestamp();
    document.getElementById("tsa-not-chosen").hidden = choice !== "";
    document.getElementById("tsa-fields").hidden = choice !== "qualified" && choice !== "other";
    document.getElementById("level-group").hidden = choice === "none";
  }

  function showStatus(status) {
    var el = document.getElementById("action-status");
    window.liroSetText(document.getElementById("action-status-text"), status.text);
    window.liroRenderStatusFiles(document.getElementById("action-status-files"), status.files);
    el.className = "liro-fixed-region" + (status.intent ? " liro-outcome-" + status.intent : "");
    el.hidden = !status.text;
  }

  window.__liroOnMessage = function (payload) {
    if (payload.type === "status") {
      showStatus(payload.status);
      return;
    }
    // A pairing was revoked: only the list changed, and re-rendering
    // only the list is what keeps an unsaved edit in the form from
    // being reset by an action that had nothing to do with it.
    if (payload.type === "pairings") {
      renderPairings(payload.pairings);
      return;
    }
    if (payload.type === "cloudOrigins") {
      renderCloudOrigins(payload.cloudOrigins);
      return;
    }
    if (payload.type !== "init") return;
    window.liroApplyStaticStrings();
    // A freshly opened window says nothing about what an action did:
    // the status line starts empty, so reopening Settings never shows a
    // stale "exported to ..." from a previous session.
    showStatus({ text: "", intent: "" });
    var m = payload.model;
    document.getElementById("locale").value = m.locale;
    document.getElementById("start-with-windows").checked = !!m.startWithWindows;
    document.querySelectorAll("input[name=tsa-choice]").forEach(function (r) {
      r.checked = r.value === m.timestampChoice;
    });
    document.getElementById("tsa-url").value = m.tsaURL || "";
    document.getElementById("tsa-user").value = m.tsaUser || "";
    document.getElementById("tsa-password").value = m.tsaPassword || "";
    document.getElementById("tsa-client-cert-path").value = m.tsaClientCertPath || "";
    document.getElementById("tsa-client-cert-password").value = m.tsaClientCertPassword || "";
    document.getElementById("output-suffix").value = m.outputSuffix || "";
    document.getElementById("output-folder").value = m.outputFolder || "";
    document.getElementById("explorer-menu").checked = !!m.explorerMenu;
    document.getElementById("explorer-menu-row").hidden = !m.explorerMenuOffered;
    document.getElementById("document-signing").checked = !!m.documentSigning;
    document.getElementById("certificate-listing").checked = !!m.certificateListing;
    document.getElementById("check-updates-daily").checked = !!m.checkUpdatesDaily;
    window.liroSetText(document.getElementById("version"), m.version);
    // Which of SPEC 6.4's mechanisms the device secrets landed in. The
    // sentence is built in Go, where the mechanism and the catalogue
    // both are; the page's job is to say it and to make the weaker
    // branch look like the warning it is rather than like a detail.
    var store = document.getElementById("secret-store");
    window.liroSetText(store, m.secretStoreText || "");
    store.className = m.secretStoreFallback
      ? "liro-text-small liro-outcome-warning"
      : "liro-text-small liro-text-secondary";
    renderPairings(m.pairings);
    renderCloudOrigins(m.cloudOrigins);
    // The best available, the empty value, is the default (D-476). A
    // saved "b-b" lands on it too: that is "no timestamp" in the list
    // above, which hides this group.
    var levelIDs = { "": "level-best", "b-t": "level-bt", "b-lt": "level-blt" };
    document.getElementById(levelIDs[m.signatureLevel] || "level-best").checked = true;
    syncTimestamp();
  };

  // __liroCollectState is read back by Go via Window.Eval (never a
  // page->Go message — see internal/ui's Window.Eval doc comment /
  // D-08x) after the page sends "approve" with a pendingAction set.
  window.__liroCollectState = function () {
    var checkedLevel = document.querySelector("input[name=level]:checked");
    var level = checkedLevel ? checkedLevel.value : "";
    return JSON.stringify({
      action: pendingAction,
      revokeAppId: pendingAppID,
      removeOrigin: pendingOrigin,
      locale: document.getElementById("locale").value,
      startWithWindows: document.getElementById("start-with-windows").checked,
      timestampChoice: chosenTimestamp(),
      tsaURL: document.getElementById("tsa-url").value,
      tsaUser: document.getElementById("tsa-user").value,
      tsaPassword: document.getElementById("tsa-password").value,
      tsaClientCertPath: document.getElementById("tsa-client-cert-path").value,
      tsaClientCertPassword: document.getElementById("tsa-client-cert-password").value,
      outputSuffix: document.getElementById("output-suffix").value,
      outputFolder: document.getElementById("output-folder").value,
      explorerMenu: document.getElementById("explorer-menu").checked,
      documentSigning: document.getElementById("document-signing").checked,
      certificateListing: document.getElementById("certificate-listing").checked,
      signatureLevel: level,
      checkUpdatesDaily: document.getElementById("check-updates-daily").checked,
    });
  };

  function act(action) {
    pendingAction = action;
    window.liroSend("approve");
  }

  document.querySelectorAll("input[name=tsa-choice]").forEach(function (r) {
    r.addEventListener("change", syncTimestamp);
  });

  document.getElementById("stamp-settings-btn").addEventListener("click", function () {
    act("stampSettings");
  });

  document.getElementById("save-btn").addEventListener("click", function () { act("save"); });
  document.getElementById("export-audit-btn").addEventListener("click", function () { act("exportAuditLog"); });
  document.getElementById("check-updates-btn").addEventListener("click", function () { act("checkUpdatesNow"); });
  var closeBtn = document.getElementById("close-btn");
  var closeFacts = window.liroClickFacts(closeBtn);
  closeBtn.addEventListener("click", function (ev) {
    window.liroSend("cancel", { trigger: closeFacts(ev) });
  });
  // Escape closes without saving, as Zatvori does (F5 5.6, D-532). Not
  // from the language list: there it closes the open list, and taking
  // the window with it would throw away what was typed. It sends no
  // trigger, which is how the log tells it from Zatvori.
  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape" && ev.target.tagName !== "SELECT") {
      window.liroSend("cancel");
    }
  });
  document.getElementById("copy-version-btn").addEventListener("click", function () {
    var text = document.getElementById("version").textContent;
    if (navigator.clipboard) navigator.clipboard.writeText(text);
  });
})();

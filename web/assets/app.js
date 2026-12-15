/* Buyer Social-Audit CAPA Tracker — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the status engine or the closure-state rule to drift out of step with the
 * one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a cabinet reference or a corrective-action note is whatever somebody typed,
 * and it goes into the page as text and never as markup.
 *
 * Nothing here softens a status. If the server says a document is missing, the
 * page says missing; if it says a closure has no evidence behind it, the page
 * says so in those words. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* ---------- state the page keeps ---------- */

  var state = null;   // the last /api/state payload
  var board = null;   // the last /api/board payload

  function asOf() { return byId("asof").value || undefined; }
  function asOfQuery() { var v = asOf(); return v ? "?asOf=" + encodeURIComponent(v) : ""; }

  /* ---------- labels, in one place ---------- */

  var DOC_STATUS = {
    missing: { label: "nothing recorded", colour: "red" },
    notApplicable: { label: "not applicable", colour: "grey" },
    noExpirySet: { label: "no expiry set", colour: "amber" },
    expired: { label: "expired", colour: "red" },
    expiringSoon: { label: "expiring", colour: "amber" },
    recorded: { label: "recorded, in date", colour: "green" }
  };

  var ANSWER = {
    notAssessed: { label: "not assessed", colour: "slate" },
    conforms: { label: "you say met", colour: "green" },
    observation: { label: "observation", colour: "amber" },
    nonConformance: { label: "non-conformance", colour: "red" },
    notApplicable: { label: "not applicable", colour: "grey" }
  };

  var KIND_LABEL = {
    raised: "raised",
    note: "note",
    evidence: "evidence attached",
    closureClaimed: "closure CLAIMED",
    verifiedInternally: "checked internally",
    reopened: "reopened",
    correction: "correction"
  };

  function chip(text, colour) {
    return el("span", "chip " + (colour || "slate"), text);
  }

  function countBox(n, label, colour) {
    var box = el("div", "c " + (colour || "grey"));
    box.appendChild(el("div", "n", n));
    box.appendChild(el("div", "l", label));
    return box;
  }

  /* ---------- the readiness board ---------- */

  function drawBoard() {
    if (!board) return;

    var headline = byId("headline");
    clear(headline);
    headline.className = "verdict " + headlineTone();
    headline.appendChild(el("div", "k", "Readiness board"));
    headline.appendChild(el("div", "v", board.headline));
    headline.appendChild(el("div", "sub", board.caveat));

    var d = board.docTotal;
    var docs = byId("doc-counts");
    clear(docs);
    // Red is reserved for an absence the loaded code actually calls for.
    // A board where everything is red teaches people to ignore red; slate still
    // reads as an absence and never as a pass.
    docs.appendChild(countBox(d.missing, "nothing recorded", d.requiredMissing ? "red" : (d.missing ? "slate" : "grey")));
    docs.appendChild(countBox(d.expired, "expired", d.expired ? "red" : "grey"));
    docs.appendChild(countBox(d.expiringSoon, "expiring", d.expiringSoon ? "amber" : "grey"));
    docs.appendChild(countBox(d.noExpirySet, "no expiry set", d.noExpirySet ? "amber" : "grey"));
    docs.appendChild(countBox(d.recorded, "recorded, in date", d.recorded ? "green" : "grey"));
    docs.appendChild(countBox(d.notApplicable, "not applicable", "grey"));
    docs.appendChild(countBox(d.unconfirmed, "dates unchecked", d.unconfirmed ? "amber" : "grey"));

    var q = board.reqTotal;
    var reqs = byId("req-counts");
    clear(reqs);
    reqs.appendChild(countBox(q.notAssessed, "not assessed", q.notAssessed ? "slate" : "grey"));
    reqs.appendChild(countBox(q.nonConformance, "non-conformances", q.nonConformance ? "red" : "grey"));
    reqs.appendChild(countBox(q.withoutCAPA, "with no action raised", q.withoutCAPA ? "red" : "grey"));
    reqs.appendChild(countBox(q.observation, "observations", q.observation ? "amber" : "grey"));
    reqs.appendChild(countBox(q.conforms, "you say met", q.conforms ? "green" : "grey"));
    reqs.appendChild(countBox(q.notApplicable, "not applicable", "grey"));

    var c = board.capaCounts;
    var capas = byId("capa-counts");
    clear(capas);
    capas.appendChild(countBox(c.openOverdue, "open, past due", c.openOverdue ? "red" : "grey"));
    capas.appendChild(countBox(c.open, "open", c.open ? "red" : "grey"));
    capas.appendChild(countBox(c.closedWithoutEvidence, "closed, NO evidence", c.closedWithoutEvidence ? "amber" : "grey"));
    capas.appendChild(countBox(c.closedWithEvidence, "closed with evidence", c.closedWithEvidence ? "green" : "grey"));

    var list = byId("blocking");
    clear(list);
    (board.blocking || []).forEach(function (line, i) {
      var li = el("li");
      li.appendChild(el("span", "num2", (i + 1) + "."));
      li.appendChild(el("span", "what", line));
      list.appendChild(li);
    });
    byId("blocking-empty").hidden = (board.blocking || []).length > 0;

    var unresolved = board.unresolved || [];
    byId("unresolved-note").hidden = unresolved.length === 0;
    byId("unresolved").textContent = unresolved.join(", ");
  }

  function headlineTone() {
    var c = board.capaCounts, d = board.docTotal;
    if (d.requiredMissing || d.requiredExpired || c.openOverdue) return "bad";
    if ((board.blocking || []).length) return "warn";
    if (!board.docTotal.total && !board.reqTotal.total) return "unknown";
    return "good";
  }

  /* ---------- the evidence vault ---------- */

  function drawVault() {
    var body = byId("vault-table").querySelector("tbody");
    clear(body);
    var rows = (board && board.docs) || [];
    byId("vault-empty").hidden = rows.length > 0;

    rows.forEach(function (r) {
      var d = r.document;
      var tr = el("tr");
      if (r.status === "expired") tr.className = "gone";
      else if (r.status === "missing" && d.required) tr.className = "absent";

      var statusCell = el("td");
      var meta = DOC_STATUS[r.status] || { label: r.status, colour: "slate" };
      statusCell.appendChild(chip(meta.label, r.colour || meta.colour));
      if (r.status !== "missing" && r.status !== "notApplicable" && !d.confirmed) {
        statusCell.appendChild(el("span", "unconf", "dates unchecked"));
      }
      statusCell.appendChild(el("span", "sub2", r.label));
      tr.appendChild(statusCell);

      var nameCell = el("td");
      nameCell.appendChild(el("strong", null, d.label));
      var marks = [];
      if (d.required) marks.push("required by the code you loaded");
      if (d.sensitive) marks.push("points at personal data");
      if (r.blocking) marks.push("BLOCKING");
      if (marks.length) nameCell.appendChild(el("span", "sub2", marks.join(" · ")));
      nameCell.appendChild(el("span", "sub2", r.basis));
      tr.appendChild(nameCell);

      tr.appendChild(el("td", null, d.category || "—"));

      tr.appendChild(el("td", "mono", r.effectiveExpiry || "none set"));

      // Expired reports days elapsed; it never reports "0 days left".
      var days = "—";
      if (r.status === "expired") days = "-" + r.daysElapsed;
      else if (r.status === "recorded" || r.status === "expiringSoon") days = String(r.daysLeft);
      tr.appendChild(el("td", "mono num", days));

      var whereCell = el("td");
      whereCell.appendChild(el("span", null, d.locator || "—"));
      if (d.coverage) whereCell.appendChild(el("span", "sub2", d.coverage));
      if (d.contentSha256) whereCell.appendChild(el("span", "sub2", "sha256 " + d.contentSha256.slice(0, 12) + "…"));
      tr.appendChild(whereCell);

      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { fillDocForm(d); });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () { removeDoc(d); });
      acts.appendChild(remove);
      tr.appendChild(acts);

      body.appendChild(tr);
    });
  }

  function fillDocForm(d) {
    byId("doc-key").value = d.key || "";
    byId("doc-label").value = d.label || "";
    byId("doc-category").value = d.category || "";
    byId("doc-issued").value = d.issuedOn || "";
    byId("doc-validity").value = d.validityMonths || 0;
    byId("doc-expires").value = d.expiresOn || "";
    byId("doc-locator").value = d.locator || "";
    byId("doc-coverage").value = d.coverage || "";
    byId("doc-hash").value = d.contentSha256 || "";
    byId("doc-required").checked = !!d.required;
    byId("doc-sensitive").checked = !!d.sensitive;
    byId("doc-confirmed").checked = !!d.confirmed;
    byId("doc-na").checked = !!d.notApplicable;
    byId("doc-why").value = d.why || "";
    showTab("vault");
    byId("doc-label").focus();
  }

  function resetDocForm() {
    byId("doc-form").reset();
    byId("doc-key").value = "";
    byId("doc-validity").value = 0;
  }

  function saveDoc(event) {
    event.preventDefault();
    var payload = {
      key: byId("doc-key").value,
      label: byId("doc-label").value,
      category: byId("doc-category").value,
      sensitive: byId("doc-sensitive").checked,
      required: byId("doc-required").checked,
      notApplicable: byId("doc-na").checked,
      why: byId("doc-why").value,
      locator: byId("doc-locator").value,
      coverage: byId("doc-coverage").value,
      issuedOn: byId("doc-issued").value,
      validityMonths: parseInt(byId("doc-validity").value, 10) || 0,
      expiresOn: byId("doc-expires").value,
      contentSha256: byId("doc-hash").value.trim(),
      confirmed: byId("doc-confirmed").checked,
      recordedAt: ""
    };
    api("PUT", "/api/document", payload).then(function (saved) {
      flash("Saved “" + saved.label + "”. The recording time is this tool's own clock.", "ok");
      resetDocForm();
      return refresh();
    }).catch(fail);
  }

  function removeDoc(d) {
    api("DELETE", "/api/document?key=" + encodeURIComponent(d.key)).then(function () {
      flash("Removed “" + d.label + "”. Any corrective action that referenced it keeps the reference — the ledger cannot be edited — and the board now reports it as unresolved.", "ok");
      return refresh();
    }).catch(fail);
  }

  /* ---------- the self-assessment ---------- */

  function drawAssessment() {
    var body = byId("req-table").querySelector("tbody");
    clear(body);
    var rows = (board && board.findings) || [];
    byId("req-empty").hidden = rows.length > 0;

    rows.forEach(function (f) {
      var q = f.requirement;
      var tr = el("tr");
      if (f.status === "nonConformance") tr.className = "gone";

      var statusCell = el("td");
      var meta = ANSWER[f.status] || { label: f.status, colour: "slate" };
      statusCell.appendChild(chip(meta.label, f.colour || meta.colour));
      statusCell.appendChild(el("span", "unconf", "confirmed by nobody outside"));
      if (q.severity) statusCell.appendChild(el("span", "sub2", q.severity));
      if (f.needsCAPA) statusCell.appendChild(el("span", "sub2", "NO corrective action raised"));
      tr.appendChild(statusCell);

      tr.appendChild(el("td", "mono", q.ref || "—"));

      var textCell = el("td");
      textCell.appendChild(el("span", null, q.text || "—"));
      if (q.why) textCell.appendChild(el("span", "sub2", q.why));
      tr.appendChild(textCell);

      tr.appendChild(el("td", null, q.section || "—"));
      tr.appendChild(el("td", null, f.basis));

      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { fillReqForm(q); });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "/api/requirement?id=" + encodeURIComponent(q.id)).then(function () {
          flash("Removed that requirement.", "ok");
          return refresh();
        }).catch(fail);
      });
      acts.appendChild(remove);
      tr.appendChild(acts);

      body.appendChild(tr);
    });
  }

  function fillReqForm(q) {
    byId("req-id").value = q.id || "";
    byId("req-ref").value = q.ref || "";
    byId("req-section").value = q.section || "";
    byId("req-text").value = q.text || "";
    byId("req-answer").value = q.answer || "notAssessed";
    byId("req-severity").value = q.severity || "";
    byId("req-why").value = q.why || "";
    byId("req-assessed").value = q.assessedOn || "";
    showTab("assess");
    byId("req-text").focus();
  }

  function saveReq(event) {
    event.preventDefault();
    var payload = {
      id: byId("req-id").value,
      ref: byId("req-ref").value,
      text: byId("req-text").value,
      section: byId("req-section").value,
      answer: byId("req-answer").value,
      severity: byId("req-severity").value,
      why: byId("req-why").value,
      evidenceKeys: [],
      assessedOn: byId("req-assessed").value
    };
    api("PUT", "/api/requirement", payload).then(function () {
      flash("Saved. This is your own answer against your own copy of the code, confirmed by nobody outside this factory.", "ok");
      byId("req-form").reset();
      byId("req-id").value = "";
      return refresh();
    }).catch(fail);
  }

  /* ---------- corrective actions ---------- */

  function drawCAPAs() {
    var holder = byId("capa-list");
    clear(holder);
    var rows = (board && board.capas) || [];
    byId("capa-empty").hidden = rows.length > 0;

    rows.forEach(function (c) {
      var tone = c.state === "closedWithEvidence" ? "done" : (c.state === "closedWithoutEvidence" ? "hollow" : "open");
      var card = el("div", "capa " + tone);

      var head = el("h4");
      head.appendChild(el("span", "ref", c.id));
      head.appendChild(el("span", null, c.title || "(no title)"));
      head.appendChild(chip(c.label, c.colour));
      card.appendChild(head);
      card.appendChild(el("p", "basis", c.basis));

      var dl = el("dl");
      function pair(key, value, cls) {
        var wrap = el("div");
        wrap.appendChild(el("dt", null, key));
        wrap.appendChild(el("dd", cls || null, value));
        dl.appendChild(wrap);
      }
      pair("Finding", c.finding || "—");
      pair("Owner", c.owner || "—");
      pair("Severity", c.severity || "—");
      pair("Due on", c.dueOn || "—", c.overdue ? "late" : null);
      pair("Closure you claim", c.claimedClosedOn || "—");
      pair("Recorded by this tool", c.recordedClosedAt || "—");
      pair("Evidence references", (c.evidenceKeys || []).length ? c.evidenceKeys.join(" ") : "none");
      pair("Confirmed by an auditor", "no — never, by anything in this tool");
      card.appendChild(dl);

      var trail = el("ul", "trail");
      (c.trail || []).forEach(function (t) {
        var e = t.entry;
        var li = el("li", t.superseded ? "superseded" : null);
        li.appendChild(el("span", "kindtag", KIND_LABEL[e.kind] || e.kind));
        var words = e.text || e.title || "";
        li.appendChild(el("span", "what2", words));
        var bits = ["entry " + e.index, "recorded " + e.recordedAt];
        if (e.assertedOn) bits.push("you say it happened " + e.assertedOn);
        if (e.author) bits.push("by " + e.author);
        if ((e.evidenceKeys || []).length) bits.push("evidence " + e.evidenceKeys.join(" "));
        if (e.supersedes >= 0) bits.push("supersedes entry " + e.supersedes);
        if (t.superseded) bits.push("SUPERSEDED by entry " + t.supersededBy);
        li.appendChild(el("span", "meta", bits.join(" · ")));
        li.appendChild(el("span", "hash", "hash " + (e.hash || "").slice(0, 16) + "…"));
        trail.appendChild(li);
      });
      card.appendChild(trail);

      holder.appendChild(card);
    });
  }

  function raiseCAPA(event) {
    event.preventDefault();
    api("POST", "/api/capa-entry", {
      capa: byId("raise-id").value,
      kind: "raised",
      title: byId("raise-title").value,
      finding: byId("raise-finding").value,
      owner: byId("raise-owner").value,
      severity: byId("raise-severity").value,
      dueOn: byId("raise-due").value,
      author: byId("raise-author").value,
      assertedOn: "",
      text: "",
      evidenceKeys: []
    }).then(function (saved) {
      flash("Raised " + saved.capa + " as entry " + saved.index + ". It cannot be edited or deleted; a correction is a new entry.", "ok");
      byId("raise-form").reset();
      return refresh();
    }).catch(fail);
  }

  function appendEntry(event) {
    event.preventDefault();
    var kind = byId("entry-kind").value;
    var payload = {
      capa: byId("entry-capa").value,
      kind: kind,
      assertedOn: byId("entry-asserted").value,
      author: byId("entry-author").value,
      text: byId("entry-text").value,
      evidenceKeys: selectedEvidence(),
      finding: "",
      title: "",
      owner: "",
      severity: "",
      dueOn: ""
    };
    if (kind === "correction") {
      payload.supersedes = parseInt(byId("entry-supersedes").value, 10);
      payload.title = byId("entry-title").value;
      payload.owner = byId("entry-owner").value;
      payload.finding = byId("entry-finding").value;
      payload.severity = byId("entry-severity").value;
      payload.dueOn = byId("entry-due").value;
    }
    api("POST", "/api/capa-entry", payload).then(function (saved) {
      flash("Appended entry " + saved.index + " to " + saved.capa + ".", "ok");
      byId("entry-text").value = "";
      return refresh();
    }).catch(fail);
  }

  function selectedEvidence() {
    var select = byId("entry-evidence");
    var keys = [];
    for (var i = 0; i < select.options.length; i++) {
      if (select.options[i].selected && select.options[i].value) keys.push(select.options[i].value);
    }
    return keys;
  }

  /* ---------- the chain check ---------- */

  function drawVerify(v) {
    var box = byId("verify-result");
    clear(box);
    box.className = "verdict " + (v.ok ? (v.entries ? "good" : "unknown") : "bad");
    box.appendChild(el("div", "k", v.entries + " " + (v.entries === 1 ? "entry" : "entries") + " in the ledger"));
    box.appendChild(el("div", "v", v.ok ? "The chain is whole" : "The chain is BROKEN at entry " + v.brokenAt));
    box.appendChild(el("div", "sub", v.reason));
    if (v.head) box.appendChild(el("div", "sub", "Head hash: " + v.head));
  }

  function verify() {
    return api("GET", "/api/verify").then(drawVerify).catch(fail);
  }

  /* ---------- settings ---------- */

  function fillSettings() {
    byId("set-name").value = state.factory.name || "";
    byId("set-unit").value = state.factory.unit || "";
    byId("set-workers").value = state.factory.workers || 0;
    byId("set-market").value = state.factory.market || "";
    byId("set-buyer").value = state.factory.buyer || "";

    var scheme = byId("set-scheme");
    if (!scheme.options.length) {
      state.schemes.forEach(function (s) {
        var option = document.createElement("option");
        option.value = s.code;                       // always explicit
        option.textContent = s.label + " — " + s.owner;
        scheme.appendChild(option);
      });
    }
    scheme.value = state.code.scheme || "other";
    byId("set-code-title").value = state.code.title || "";
    byId("set-code-version").value = state.code.version || "";
    byId("set-code-received").value = state.code.receivedOn || "";
    byId("set-code-source").value = state.code.source || "";
    byId("set-code-confirmed").checked = !!state.code.confirmed;

    byId("set-window-from").value = state.window.from || "";
    byId("set-window-to").value = state.window.to || "";
    byId("set-lead").value = state.leadDays;

    byId("data-file").textContent = state.dataFile;
    byId("data-file-full").textContent = state.dataFile;
    byId("caveat").textContent = state.caveat;
    byId("chain-tag").textContent = state.chainTag;

    byId("window-label").value = state.window.from && state.window.to
      ? state.window.from + " to " + state.window.to
      : "not set — set it under Settings so this tool can tell you what expires mid-audit";
  }

  function saveSettings(event) {
    event.preventDefault();
    api("PUT", "/api/settings", {
      factory: {
        name: byId("set-name").value,
        unit: byId("set-unit").value,
        market: byId("set-market").value,
        workers: parseInt(byId("set-workers").value, 10) || 0,
        buyer: byId("set-buyer").value
      },
      code: {
        scheme: byId("set-scheme").value,
        title: byId("set-code-title").value,
        version: byId("set-code-version").value,
        receivedOn: byId("set-code-received").value,
        source: byId("set-code-source").value,
        confirmed: byId("set-code-confirmed").checked
      },
      window: { from: byId("set-window-from").value, to: byId("set-window-to").value },
      leadDays: parseInt(byId("set-lead").value, 10) || 0
    }).then(function () {
      flash("Settings saved.", "ok");
      return refresh();
    }).catch(fail);
  }

  /* ---------- pickers that depend on the data ---------- */

  function fillPickers() {
    var categories = {}, sections = {}, refs = {};
    state.documents.forEach(function (d) { if (d.category) categories[d.category] = true; });
    state.requirements.forEach(function (q) {
      if (q.section) sections[q.section] = true;
      if (q.ref) refs[q.ref] = true;
    });
    fillDatalist("doc-categories", Object.keys(categories).sort());
    fillDatalist("req-sections", Object.keys(sections).sort());
    fillDatalist("finding-refs", Object.keys(refs).sort());

    // The vault references an entry can attach. Every option carries an
    // explicit value, so a placeholder label can never be submitted as data.
    var evidence = byId("entry-evidence");
    clear(evidence);
    state.documents.forEach(function (d) {
      var option = document.createElement("option");
      option.value = d.key;
      option.textContent = d.key + " · " + d.label;
      evidence.appendChild(option);
    });

    var capaSelect = byId("entry-capa");
    var chosen = capaSelect.value;
    clear(capaSelect);
    ((board && board.capas) || []).forEach(function (c) {
      var option = document.createElement("option");
      option.value = c.id;
      option.textContent = c.id + " · " + (c.title || "");
      capaSelect.appendChild(option);
    });
    if (chosen) capaSelect.value = chosen;
    fillSupersedes();
  }

  function fillDatalist(id, values) {
    var list = byId(id);
    clear(list);
    values.forEach(function (v) {
      var option = document.createElement("option");
      option.value = v;
      list.appendChild(option);
    });
  }

  // Only a "raised" or a "note" entry may be superseded, so only those are
  // offered: the server refuses the rest and the form should not invite it.
  function fillSupersedes() {
    var select = byId("entry-supersedes");
    clear(select);
    var id = byId("entry-capa").value;
    var capa = ((board && board.capas) || []).filter(function (c) { return c.id === id; })[0];
    if (!capa) return;
    capa.trail.forEach(function (t) {
      if (t.superseded) return;
      if (t.entry.kind !== "raised" && t.entry.kind !== "note") return;
      var option = document.createElement("option");
      option.value = String(t.entry.index);
      option.textContent = "entry " + t.entry.index + " · " + (KIND_LABEL[t.entry.kind] || t.entry.kind) +
        " · " + (t.entry.text || t.entry.title || "");
      select.appendChild(option);
    });
    // Pre-fill the carry-over fields from the action as it stands, so the
    // commonest correction does not accidentally blank something.
    byId("entry-title").value = capa.title || "";
    byId("entry-owner").value = capa.owner || "";
    byId("entry-finding").value = capa.finding || "";
    byId("entry-severity").value = capa.severity || "";
    byId("entry-due").value = capa.dueOn || "";
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    ["board", "vault", "assess", "capa", "chain", "data"].forEach(function (tab) {
      var panel = byId("panel-" + tab);
      if (panel) panel.hidden = tab !== name;
      var button = document.querySelector('[data-tab="' + tab + '"]');
      if (button) button.setAttribute("aria-pressed", tab === name ? "true" : "false");
    });
    if (name === "chain") verify();
  }

  /* ---------- loading ---------- */

  function refresh() {
    return Promise.all([
      api("GET", "/api/state"),
      api("GET", "/api/board" + asOfQuery())
    ]).then(function (both) {
      state = both[0];
      board = both[1];
      fillSettings();
      drawBoard();
      drawVault();
      drawAssessment();
      drawCAPAs();
      fillPickers();
      updateDownloadLinks();
    });
  }

  function updateDownloadLinks() {
    var q = asOfQuery();
    byId("dl-vault").href = "/api/evidence-vault.csv" + q;
    byId("dl-capa").href = "/api/corrective-actions.csv" + q;
    byId("dl-assess").href = "/api/self-assessment.csv" + q;
  }

  function start() {
    document.querySelectorAll("[data-tab]").forEach(function (button) {
      button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
    });
    byId("asof").addEventListener("change", function () { refresh().catch(fail); });
    byId("doc-form").addEventListener("submit", saveDoc);
    byId("doc-reset").addEventListener("click", resetDocForm);
    byId("req-form").addEventListener("submit", saveReq);
    byId("req-reset").addEventListener("click", function () {
      byId("req-form").reset();
      byId("req-id").value = "";
    });
    byId("raise-form").addEventListener("submit", raiseCAPA);
    byId("entry-form").addEventListener("submit", appendEntry);
    byId("entry-kind").addEventListener("change", function () {
      byId("correction-fields").hidden = byId("entry-kind").value !== "correction";
    });
    byId("entry-capa").addEventListener("change", fillSupersedes);
    byId("verify-again").addEventListener("click", verify);
    byId("settings-form").addEventListener("submit", saveSettings);
    byId("add-starters").addEventListener("click", function () {
      api("POST", "/api/starter-rows").then(function (out) {
        flash(out.count + " empty slots added. Every one of them reads “nothing recorded” until you fill it in.", "ok");
        return refresh();
      }).catch(fail);
    });

    refresh().catch(fail);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();

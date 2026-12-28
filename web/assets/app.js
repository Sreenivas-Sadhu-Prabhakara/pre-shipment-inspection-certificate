/* CoC Coordinator — the local interface.
 *
 * Every rule lives in the Go package behind /api: this file draws the answers
 * and works nothing out itself, so there is no second copy of the readiness
 * logic to drift. Everything is built with createElement and textContent,
 * never innerHTML, so whatever was typed goes into the page as text. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function add(parent) {
    for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]);
    return parent;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function opt(value, label) { var o = el("option", null, label); o.value = value; return o; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); window.scrollTo(0, 0); }

  function api(method, path, body, isForm) {
    var o = { method: method, headers: {} };
    if (body !== undefined) {
      if (isForm) o.body = body;
      else { o.headers["Content-Type"] = "application/json"; o.body = JSON.stringify(body); }
    }
    return fetch(path, o).then(function (res) {
      return res.json().catch(function () { throw new Error("the tool returned " + res.status); }).then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      });
    });
  }

  /* Amounts arrive in hundredths (cents or basis points) as integers. */
  function hundredths(v) {
    var neg = v < 0; v = Math.abs(v);
    var whole = String(Math.floor(v / 100)).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    var frac = String(v % 100); if (frac.length < 2) frac = "0" + frac;
    return (neg ? "-" : "") + whole + "." + frac;
  }
  function usd(c) { return "USD " + hundredths(c); }
  function settingText(s) {
    if (s.value === null || s.value === undefined) return "not set";
    if (s.unit === "bp") return hundredths(s.value) + " % of FOB";
    if (s.unit === "cents") return usd(s.value);
    return s.value + " days";
  }
  function settingInput(s) {
    if (s.value === null || s.value === undefined) return "";
    if (s.unit === "days") return String(s.value);
    return hundredths(s.value).replace(/,/g, "");
  }

  var state = null, current = null;
  var stateWords = { "ready": "Ready to sail", "not-ready": "Not ready", "unknown": "Cannot say", "exempt": "Exempt by your rule" };
  var stateClass = { "ready": "green", "not-ready": "red", "unknown": "amber", "exempt": "grey" };
  var levelWords = { block: "Blocks sailing", unknown: "Open question", note: "Note" };

  function scheme(code) { return state.schemes.filter(function (s) { return s.code === code; })[0]; }
  function route(sc, code) { return sc.routes.filter(function (r) { return r.code === code; })[0]; }
  function chip(st) { return el("span", "chip " + (stateClass[st] || ""), stateWords[st] || st); }

  /* ---------- tabs ---------- */
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false");
    });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
    if (name === "new") resetDates();
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { flash(""); showTab(b.getAttribute("data-tab")); });
  });

  /* "Today" is read when the form is used, so a page left open overnight does not offer yesterday. */
  function today() {
    var d = new Date(), m = String(d.getMonth() + 1), day = String(d.getDate());
    return d.getFullYear() + "-" + (m.length < 2 ? "0" : "") + m + "-" + (day.length < 2 ? "0" : "") + day;
  }
  function resetDates() { byId("n-etd").min = today(); }

  /* ---------- load ---------- */
  function load() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile + "  (reports: " + s.dataFile + ".files)";
      drawList(); fillSchemeSelects(); drawRef(); fillPick();
    });
  }

  /* ---------- lookup ---------- */
  byId("lookup-form").addEventListener("submit", function (e) {
    e.preventDefault(); flash("");
    var q = "destination=" + encodeURIComponent(byId("l-dest").value) + "&hs=" + encodeURIComponent(byId("l-hs").value) +
      "&fob=" + encodeURIComponent(byId("l-fob").value) + "&lab=" + encodeURIComponent(byId("l-lab").value);
    api("GET", "api/lookup?" + q).then(drawLookup).catch(function (err) { clear(byId("lookup-result")); fail(err); });
  });
  byId("l-dest").addEventListener("change", function () { clear(byId("lookup-result")); });

  function drawLookup(r) {
    var box = byId("lookup-result"); clear(box);
    if (!r.known) {
      add(box, add(el("div", "verdict unknown"), el("div", "k", "Not in this tool's data"), el("div", "v", "No scheme on file for that destination"), el("div", "sub", r.message)));
      return;
    }
    var sc = r.scheme, hs = r.hs, v = el("div", "verdict " + (hs.rule ? (hs.rule.outcome === "exempt" ? "unknown" : "info") : "unknown"));
    add(v, el("div", "k", sc.destination + " · " + sc.authority), el("div", "v", sc.name), el("div", "sub", sc.summary));
    box.appendChild(v);
    var hsBox = el("div", "hsbox");
    if (!hs.rule) {
      add(hsBox, el("p", "warnline", "HS " + hs.code + " is not in this tool's data for " + sc.name + ". That is not a finding that no certificate is needed. Check the scheme's product list with your inspection firm, then add a rule under Reference data."));
    } else {
      add(hsBox, el("p", hs.rule.outcome === "exempt" ? "warnline" : "okline",
        "Your rule for " + hs.rule.prefix + ": the scheme " + (hs.rule.outcome === "exempt" ? "EXEMPTS" : "covers") + " this code. Source: " + hs.rule.source + ", checked " + hs.rule.checkedOn + "."));
      if (hs.rule.standards) add(hsBox, el("p", null, "Test standards you listed: " + hs.rule.standards));
      if (hs.rule.pid) add(hsBox, el("p", null, "Product/Importer Declaration: " + (hs.rule.pid === "yes" ? "needed" : "not needed") + " (your rule)."));
      hs.wider.forEach(function (w) { add(hsBox, el("p", "hint", "A wider rule also matches: " + w.prefix + " (" + w.outcome + ", " + w.source + ").")); });
    }
    box.appendChild(hsBox);
    add(box, el("p", "firststep", "First step: " + sc.firstStep));
    sc.routes.forEach(function (rt) {
      var card = el("div", "routecard");
      add(card, el("h3", null, rt.name), el("p", "hint", rt.basis));
      var ul = el("ul", "itemlist");
      rt.items.forEach(function (it) {
        var li = el("li");
        add(li, el("span", "what", it.label), el("span", "basis", it.applies === "ask" ? "ask your firm" : "needed"), el("span", "why", it.why));
        ul.appendChild(li);
      });
      card.appendChild(ul);
      if (r.fees && r.fees[rt.code]) card.appendChild(feeBox(r.fees[rt.code]));
      box.appendChild(card);
    });
    if (sc.hasFee && !r.fees) add(box, el("p", "hint", "Type a FOB value to estimate the PVoC fee for each route."));
    if (!sc.hasFee) add(box, el("p", "hint", "This tool holds no fee figures for " + sc.name + ". Ask your inspection firm for a quote."));
    var bodies = el("div", "bodies");
    add(bodies, el("h3", "sub", "Inspection firms on your list"));
    if (!r.bodies.length) add(bodies, el("p", "warnline", "No firm is on your list for this scheme. Add one under Reference data from the authority's current list."));
    r.bodies.forEach(function (b) { bodies.appendChild(bodyLine(b)); });
    box.appendChild(bodies);
    box.appendChild(sources(sc));
  }

  function sources(sc) {
    var d = el("details", "assumptions"); add(d, el("summary", null, "Where this comes from"));
    var ul = el("ul");
    sc.sources.forEach(function (s) {
      var li = el("li"), a = el("a", null, s.url); a.href = s.url; a.rel = "noreferrer";
      add(li, el("span", null, s.note + " (checked " + s.checked + "). "), a); ul.appendChild(li);
    });
    return add(d, ul);
  }

  function bodyLine(b) {
    var p = el("div", "bodyline");
    add(p, el("span", "what", b.name), el("span", "chip " + (b.status === "withdrawn" ? "red" : "green"), b.status), el("span", "hint", "checked " + b.checkedOn + (b.note ? " · " + b.note : "")));
    return p;
  }

  function feeBox(f) {
    var box = el("div", "feebox");
    if (!f.available) { add(box, el("p", "warnline", "No fee estimate: " + f.reason + ".")); return box; }
    if (f.draft) add(box, el("p", "draft", "DRAFT: uses figures you have not confirmed (" + f.unconfirmed.join(", ") + "). Check current rules."));
    var t = el("table", "breakdown");
    var rows = [
      ["Declared FOB value", usd(f.fobCents)],
      ["Rate", hundredths(f.rateBp) + " %"],
      ["Rate × FOB, rounded half up to the cent", usd(f.rawCents)],
      ["Held between", usd(f.minCents) + " and " + usd(f.maxCents)],
      ["Estimated PVoC fee" + ({ minimum: " (raised to the minimum)", maximum: " (cut to the maximum)" }[f.bound] || ""), usd(f.feeCents)]
    ];
    if (f.labCents) { rows.push(["Lab tests you typed (outside the fee)", usd(f.labCents)]); rows.push(["Fee plus lab tests", usd(f.totalCents)]); }
    rows.forEach(function (r, i) {
      var tr = el("tr", i === 4 ? "total" : null); add(tr, el("td", null, r[0]), el("td", "num", r[1])); t.appendChild(tr);
    });
    box.appendChild(t);
    add(box, el("p", "hint", "Licensing and registration charges are not in this estimate."));
    return box;
  }

  /* ---------- list ---------- */
  function drawList() {
    var counts = byId("list-counts"), body = byId("list-body"); clear(counts); clear(body);
    var n = { "ready": 0, "not-ready": 0, "unknown": 0, "exempt": 0 };
    state.shipments.forEach(function (s) { n[s.state]++; });
    [["not-ready", "red"], ["unknown", "amber"], ["ready", "green"], ["exempt", "grey"]].forEach(function (k) {
      add(counts, add(el("div", "c " + k[1]), el("div", "n", n[k[0]]), el("div", "l", stateWords[k[0]])));
    });
    if (!state.shipments.length) {
      add(body, el("p", "empty", "No shipments yet. Open one under 'Open a shipment' once you have a buyer's order, the HS code and a sailing date."));
      return;
    }
    state.shipments.forEach(function (s) {
      var sc = scheme(s.scheme), card = el("div", "shipcard " + (stateClass[s.state] || ""));
      var head = el("div", "head"); add(head, chip(s.state), el("span", "name", (s.ref ? s.ref + " · " : "") + s.product));
      var days = s.daysToEtd < 0 ? "sailed " + (-s.daysToEtd) + " days ago" : s.daysToEtd + " days to sailing";
      add(card, head, el("p", "meta", sc.destination + " · " + sc.name.split(" — ")[0] + " · route " + s.route + " · HS " + s.hs + " · sails " + s.etd + " (" + days + ")"), el("p", "headline", s.headline));
      var b = el("button", "btn ghost small", "Open the file"); b.type = "button";
      b.addEventListener("click", function () { openFile(s.id); });
      body.appendChild(add(card, b));
    });
  }

  /* ---------- one file ---------- */
  function fillPick() {
    var pick = byId("f-pick"), keep = pick.value; clear(pick);
    pick.appendChild(opt("", state.shipments.length ? "Choose a shipment" : "No shipments yet"));
    state.shipments.forEach(function (s) { pick.appendChild(opt(s.id, (s.ref ? s.ref + " · " : "") + s.product + " · sails " + s.etd)); });
    pick.value = keep;
    if (!pick.value) drawFileEmpty();
  }
  byId("f-pick").addEventListener("change", function () { if (this.value) openFile(this.value); else drawFileEmpty(); });

  function drawFileEmpty() {
    current = null; var b = byId("file-body"); clear(b);
    add(b, el("p", "empty", "Choose a shipment above, or open one under 'Open a shipment'. A file lists every item the destination's scheme needs for the route you chose, and says whether the consignment can sail."));
  }

  function openFile(id) {
    api("GET", "api/shipment?id=" + encodeURIComponent(id)).then(function (v) { showTab("file"); byId("f-pick").value = id; drawFile(v); }).catch(fail);
  }

  function refresh(v) { drawFile(v); return load().then(function () { byId("f-pick").value = v.shipment.id; }); }

  function drawFile(v) {
    current = v;
    var s = v.shipment, ver = v.verdict, box = byId("file-body"); clear(box);
    var vb = el("div", "verdict " + ({ "ready": "yes", "not-ready": "no" }[ver.state] || "unknown"));
    add(vb, el("div", "k", stateWords[ver.state] + " · checked against " + ver.checkDates.join(" (sailing) and ") + (ver.checkDates.length > 1 ? " (arrival)" : " (sailing)")),
      el("div", "v", ver.headline),
      el("div", "sub", (s.ref ? s.ref + " · " : "") + s.product + " · sails " + s.etd + (s.eta ? ", arrives " + s.eta : "") + " · FOB " + usd(s.fobCents)),
      el("div", "sub", v.scheme.name + " · " + v.route.name + " · HS " + s.hs + (v.body ? " · firm: " + v.body.name : "")));
    var ul = el("ul", "reasons");
    ver.reasons.forEach(function (r) {
      var li = el("li", "lvl-" + r.level); add(li, el("span", "what", levelWords[r.level] + ": "), el("span", null, r.text)); ul.appendChild(li);
    });
    if (ver.reasons.length) vb.appendChild(ul);
    add(vb, el("p", "hint", "This answer uses only what is on this file and your reference data. A certificate counts as valid through its expiry day."));
    box.appendChild(vb);

    box.appendChild(detailsForm(v));
    if (v.fee) { add(box, el("h3", "sub", "PVoC fee estimate")); box.appendChild(feeBox(v.fee)); }
    add(box, el("h3", "sub", "Items, in the order they are usually done"));
    ver.items.forEach(function (iv) { box.appendChild(itemCard(s, iv)); });
    box.appendChild(reportsBlock(s));

    var row = el("div", "btnrow");
    var pr = el("button", "btn ghost", "Print this file"); pr.type = "button"; pr.addEventListener("click", function () { window.print(); });
    var del = el("button", "btn ghost danger", "Delete this file"); del.type = "button";
    del.addEventListener("click", function () {
      if (!window.confirm("Delete the file for " + (s.ref || s.product) + " and its uploaded reports? This cannot be undone.")) return;
      api("DELETE", "api/shipment?id=" + encodeURIComponent(s.id)).then(function () { flash("File deleted.", "ok"); return load(); }).then(function () { byId("f-pick").value = ""; drawFileEmpty(); }).catch(fail);
    });
    box.appendChild(add(row, pr, del));
  }

  function field(label, input, hint) {
    var f = el("div", "field"), l = el("label", null, label);
    if (!input.id) input.id = "x" + Math.random().toString(36).slice(2);
    l.htmlFor = input.id; if (hint) add(l, el("span", "hint", " " + hint));
    var wrap = input.tagName === "SELECT" ? input : add(el("div", "inp"), input);
    return add(f, l, wrap);
  }
  function input(type, value) { var i = el("input"); i.type = type; i.value = value || ""; return i; }

  function detailsForm(v) {
    var s = v.shipment, form = el("form", "subform"); form.autocomplete = "off";
    add(form, el("h4", null, "Consignment details"));
    var ref = input("text", s.ref), product = input("text", s.product), fob = input("text", hundredths(s.fobCents).replace(/,/g, "")),
      lab = input("text", s.labCents ? hundredths(s.labCents).replace(/,/g, "") : ""), etd = input("date", s.etd), eta = input("date", s.eta);
    var body = el("select"); body.appendChild(opt("", "No firm chosen"));
    state.bodies.filter(function (b) { return b.scheme === s.scheme && (b.status === "listed" || b.id === s.bodyId); })
      .forEach(function (b) { body.appendChild(opt(b.id, b.name + (b.status === "withdrawn" ? " (withdrawn)" : ""))); });
    body.value = s.bodyId;
    add(form, add(el("div", "row2"), field("Your reference", ref), field("Product", product)),
      add(el("div", "row2"), field("FOB value", fob, "US dollars"), field("Lab test cost", lab, "US dollars")),
      add(el("div", "row3"), field("Sails (ETD)", etd), field("Arrives (ETA)", eta, "optional"), field("Inspection firm", body)));
    var b = el("button", "btn ghost", "Save details"); b.type = "submit";
    form.appendChild(add(el("div", "btnrow"), b));
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      api("PUT", "api/shipment", { id: s.id, ref: ref.value, product: product.value, fob: fob.value, lab: lab.value, etd: etd.value, eta: eta.value, bodyId: body.value })
        .then(function (nv) { flash("Details saved.", "ok"); return refresh(nv); }).catch(fail);
    });
    return form;
  }

  function itemCard(s, iv) {
    var t = iv.template, st = iv.state, card = el("form", "step " + ({ block: "late", unknown: "open", note: "" }[iv.level] || "okstep"));
    card.autocomplete = "off";
    var head = el("div", "head");
    add(head, el("span", "name", t.label), el("span", "basis", t.kind), iv.level ? el("span", "chip " + ({ block: "red", unknown: "amber", note: "" }[iv.level]), levelWords[iv.level]) : el("span", "chip green", "in place"));
    add(card, head, el("p", "auth", t.why));
    var applies = null, basis = null;
    if (t.applies === "ask") {
      applies = el("select");
      [["", "Not answered yet"], ["yes", "Needed"], ["no", "Not needed"]].forEach(function (o) { applies.appendChild(opt(o[0], o[1])); });
      applies.value = st.applies || "";
      basis = input("text", st.basis); basis.placeholder = "Who said so, and when";
      add(card, add(el("div", "row2"), field("Needed for this consignment?", applies), field("If not needed: on whose word", basis)));
    }
    if (iv.applies === "no" && !applies) return card;
    var status = null, booked = null, done = null, refIn = null, expiry = null, none = null;
    if (t.kind === "reports") {
      add(card, el("p", "hint", s.reports.length ? s.reports.length + " report(s) uploaded below." : "Met by the test reports you upload below."));
    } else {
      status = el("select");
      var choices = [["todo", "To do"]];
      if (t.kind === "inspection") choices.push(["booked", "Booked"]);
      choices.push(["done", t.kind === "certificate" ? "Issued" : "Done"]);
      choices.forEach(function (o) { status.appendChild(opt(o[0], o[1])); });
      status.value = st.status || "todo";
      var row = add(el("div", "row3"), field("Status", status));
      if (t.kind === "inspection") { booked = input("date", st.booked); row.appendChild(field("Booked for", booked)); }
      done = input("date", st.done); done.max = today();
      row.appendChild(field(t.kind === "certificate" ? "Issue date" : "Done on", done, "not after today"));
      card.appendChild(row);
      if (t.kind === "certificate" || t.kind === "inspection") {
        refIn = input("text", st.reference);
        var r2 = add(el("div", "row3"), field(t.kind === "certificate" ? "Certificate number" : "Booking reference", refIn));
        if (t.kind === "certificate") {
          expiry = input("date", st.estimated ? "" : st.expiry);
          none = input("checkbox"); none.checked = !!st.noExpiry;
          var noneLabel = el("label", "tick"); add(noneLabel, none, el("span", null, " The certificate prints no expiry"));
          add(r2, field("Expiry printed on it", expiry, t.validity ? "leave empty to estimate" : ""), add(el("div", "field tickfield"), noneLabel));
        }
        card.appendChild(r2);
      }
      if (st.estimated) add(card, el("p", "warnline", "Expiry " + st.expiry + " is estimated from " + st.estimatedDays + " days, not read off the certificate. Type the printed expiry to replace it."));
    }
    var summaryBits = [iv.applies === "no" ? "not needed: " + st.basis : t.kind === "reports" ? s.reports.length + " report(s) uploaded" : (st.status || "todo")];
    if (st.booked) summaryBits.push("booked for " + st.booked);
    if (st.done) summaryBits.push((t.kind === "certificate" ? "issued " : "done ") + st.done);
    if (st.reference) summaryBits.push("ref. " + st.reference);
    if (st.expiry) summaryBits.push("expires " + st.expiry + (st.estimated ? " (estimated)" : ""));
    if (st.noExpiry) summaryBits.push("prints no expiry");
    add(card, el("p", "printonly", summaryBits.join(" · ")));
    if (st.recordedAt) add(card, el("p", "hint", "Last recorded " + st.recordedAt.replace("T", " ").replace("Z", " UTC")));
    var save = el("button", "btn ghost small", "Save this item"); save.type = "submit";
    card.appendChild(add(el("div", "btnrow"), save));
    card.addEventListener("submit", function (e) {
      e.preventDefault();
      var body = { shipment: s.id, key: t.key, applies: applies ? applies.value : "", basis: basis ? basis.value : "",
        status: status ? status.value : "todo", booked: booked ? booked.value : "", done: done ? done.value : "",
        reference: refIn ? refIn.value : "", expiry: expiry ? expiry.value : "", noExpiry: none ? none.checked : false };
      api("PUT", "api/item", body).then(function (nv) { flash(t.label + " saved.", "ok"); return refresh(nv); }).catch(fail);
    });
    return card;
  }

  function reportsBlock(s) {
    var wrap = el("div", "reportsblock");
    add(wrap, el("h3", "sub", "Test reports on this file"));
    if (!s.reports.length) add(wrap, el("p", "empty", "None uploaded."));
    s.reports.forEach(function (r) {
      var line = el("div", "reportline");
      var a = el("a", null, r.fileName); a.href = "api/report?shipment=" + encodeURIComponent(s.id) + "&id=" + encodeURIComponent(r.id);
      add(line, el("span", "what", r.standard), el("span", null, " · "), a,
        el("span", "hint", " · " + (r.lab || "lab not given") + (r.number ? " · no. " + r.number : "") + " · dated " + r.reportDate + " · " + Math.ceil(r.size / 1024) + " KB · SHA-256 " + r.sha256.slice(0, 12) + "…"));
      var rm = el("button", "btn ghost small", "Remove"); rm.type = "button";
      rm.setAttribute("aria-label", "Remove report " + r.fileName);
      rm.addEventListener("click", function () {
        if (!window.confirm("Remove " + r.fileName + " from this file?")) return;
        api("DELETE", "api/report?shipment=" + encodeURIComponent(s.id) + "&id=" + encodeURIComponent(r.id)).then(function (nv) { flash("Report removed.", "ok"); return refresh(nv); }).catch(fail);
      });
      wrap.appendChild(add(line, rm));
    });
    var form = el("form", "subform"); form.autocomplete = "off";
    var file = input("file"), std = input("text"), lab = input("text"), num = input("text"), date = input("date");
    std.placeholder = "Standard tested against"; date.max = today();
    add(form, el("h4", null, "Upload a test report"), field("Report file", file, "PDF or image, up to 20 MB; kept on this machine"),
      add(el("div", "row2"), field("Standard", std), field("Report date", date, "as printed")),
      add(el("div", "row2"), field("Laboratory", lab), field("Report number", num)));
    var b = el("button", "btn ghost", "Upload"); b.type = "submit";
    form.appendChild(add(el("div", "btnrow"), b));
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      if (!file.files.length) { fail("Choose the report file to upload."); return; }
      var fd = new FormData();
      fd.append("file", file.files[0]); fd.append("standard", std.value); fd.append("lab", lab.value); fd.append("number", num.value); fd.append("reportDate", date.value);
      api("POST", "api/report?shipment=" + encodeURIComponent(s.id), fd, true).then(function (nv) { flash("Report uploaded.", "ok"); return refresh(nv); }).catch(fail);
    });
    return add(wrap, form);
  }

  /* ---------- new ---------- */
  function fillSchemeSelects() {
    ["n-scheme", "r-scheme"].forEach(function (id) {
      var sel = byId(id), keep = sel.value; clear(sel);
      if (id === "n-scheme") sel.appendChild(opt("", "Choose a scheme"));
      state.schemes.forEach(function (s) { sel.appendChild(opt(s.code, s.destination + " · " + s.name.split(" — ")[0])); });
      sel.value = keep || (id === "r-scheme" ? state.schemes[0].code : "");
    });
    fillRoutes();
  }
  /* The route and firm depend on the scheme: changing the scheme clears both. */
  function fillRoutes() {
    var sc = byId("n-scheme").value ? scheme(byId("n-scheme").value) : null, r = byId("n-route"), b = byId("n-body");
    clear(r); clear(b);
    r.appendChild(opt("", sc ? "Choose a route" : "Choose a scheme first"));
    b.appendChild(opt("", "Not chosen yet"));
    byId("n-route-basis").textContent = "";
    if (!sc) return;
    sc.routes.forEach(function (rt) { r.appendChild(opt(rt.code, rt.name)); });
    if (sc.routes.length === 1) r.value = sc.routes[0].code;
    state.bodies.filter(function (x) { return x.scheme === sc.code && x.status === "listed"; }).forEach(function (x) { b.appendChild(opt(x.id, x.name)); });
    showBasis();
  }
  function showBasis() {
    var sc = byId("n-scheme").value ? scheme(byId("n-scheme").value) : null, rt = sc && route(sc, byId("n-route").value);
    byId("n-route-basis").textContent = rt ? rt.basis : "";
  }
  byId("n-scheme").addEventListener("change", fillRoutes);
  byId("n-route").addEventListener("change", showBasis);

  byId("new-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = { scheme: byId("n-scheme").value, route: byId("n-route").value, origin: byId("n-origin").value, bodyId: byId("n-body").value,
      ref: byId("n-ref").value, product: byId("n-product").value, hs: byId("n-hs").value, fob: byId("n-fob").value,
      lab: byId("n-lab").value, etd: byId("n-etd").value, eta: byId("n-eta").value };
    api("POST", "api/shipment", body).then(function (v) {
      byId("new-form").reset(); fillRoutes(); flash("File opened. Work down the items below.", "ok");
      return load().then(function () { showTab("file"); byId("f-pick").value = v.shipment.id; drawFile(v); });
    }).catch(fail);
  });

  /* ---------- reference data ---------- */
  byId("r-scheme").addEventListener("change", drawRef);

  function drawRef() {
    var code = byId("r-scheme").value, sc = scheme(code);
    var head = byId("ref-scheme"); clear(head);
    add(head, el("p", "hint", sc.authority + ". " + sc.summary), sources(sc));
    byId("h-pid-field").hidden = code !== "saudi-saber";
    if (code !== "saudi-saber") byId("h-pid").value = "";

    var sBox = byId("ref-settings"); clear(sBox);
    state.settings.filter(function (s) { return s.scheme === code || s.scheme === ""; }).forEach(function (s) { sBox.appendChild(settingCard(s)); });

    var bBox = byId("ref-bodies"); clear(bBox);
    var bodies = state.bodies.filter(function (b) { return b.scheme === code; });
    if (!bodies.length) add(bBox, el("p", "warnline", "No firms on your list for this scheme. Add them from the authority's current list."));
    bodies.forEach(function (b) {
      var row = bodyLine(b), sel = el("select"), d = input("date", b.checkedOn);
      sel.appendChild(opt("listed", "listed")); sel.appendChild(opt("withdrawn", "withdrawn")); sel.value = b.status;
      sel.setAttribute("aria-label", "Status of " + b.name); d.setAttribute("aria-label", "Checked on, " + b.name);
      var save = el("button", "btn ghost small", "Save"); save.type = "button";
      save.addEventListener("click", function () {
        api("PUT", "api/body", { id: b.id, scheme: b.scheme, name: b.name, status: sel.value, source: b.source, checkedOn: d.value, note: b.note }).then(function (r) {
          flash(r.using.length ? b.name + " saved. Files that still name this firm: " + r.using.join(", ") + "." : b.name + " saved.", r.using.length ? "bad" : "ok");
          return load();
        }).catch(fail);
      });
      bBox.appendChild(add(row, add(el("span", "inline"), sel, d, save)));
    });

    var hBox = byId("ref-rules"); clear(hBox);
    var rules = state.hsRules.filter(function (h) { return h.scheme === code; });
    if (!rules.length) add(hBox, el("p", "warnline", "No HS rules for this scheme. Every code looks up as 'not in this tool's data' until you add the ones you have checked."));
    rules.sort(function (a, b) { return a.prefix < b.prefix ? -1 : 1; }).forEach(function (h) {
      var line = el("div", "bodyline");
      add(line, el("span", "what", h.prefix), el("span", "chip " + (h.outcome === "exempt" ? "amber" : "green"), h.outcome),
        el("span", "hint", (h.standards ? "standards: " + h.standards + " · " : "") + (h.pid ? "declaration " + (h.pid === "yes" ? "needed" : "not needed") + " · " : "") + h.source + " · checked " + h.checkedOn));
      var rm = el("button", "btn ghost small", "Remove"); rm.type = "button"; rm.setAttribute("aria-label", "Remove rule " + h.prefix);
      rm.addEventListener("click", function () {
        if (!window.confirm("Remove the rule for " + h.prefix + "?")) return;
        api("DELETE", "api/hsrule?id=" + encodeURIComponent(h.id)).then(function () { flash("Rule removed.", "ok"); return load(); }).catch(fail);
      });
      hBox.appendChild(add(line, rm));
    });
  }

  function settingCard(s) {
    var card = el("form", "setting"); card.autocomplete = "off";
    var conf = s.confirmedOn ? el("span", "chip green", "confirmed by you " + s.confirmedOn) : el("span", "chip amber", s.value === null ? "not set" : "unconfirmed: check current rules");
    add(card, add(el("div", "head"), el("span", "name", s.label), conf), el("p", "big", settingText(s)));
    var src = el("p", "hint");
    if (s.source) { var a = el("a", null, "source"); a.href = s.source; a.rel = "noreferrer"; add(src, a, el("span", null, " · " + (s.sourceDate ? "effective " + s.sourceDate + " · " : ""))); }
    add(src, el("span", null, s.note)); card.appendChild(src);
    var inp = input("text", settingInput(s)); inp.inputMode = "decimal";
    var unit = { bp: "percent of FOB, e.g. 0.6", cents: "US dollars", days: "whole days" }[s.unit];
    var save = el("button", "btn ghost small", "Save"); save.type = "submit";
    var confirmB = el("button", "btn primary small", "Save and confirm"); confirmB.type = "button";
    add(card, field("New value", inp, unit + "; leave empty to unset"), add(el("div", "btnrow"), save, confirmB));
    function send(confirm) {
      api("PUT", "api/setting", { key: s.key, value: inp.value, confirm: confirm }).then(function (r) {
        flash(r.stale.length ? s.label + " saved. Files whose expiry was estimated from the old value, and now read 'cannot say': " + r.stale.join(", ") + "." : s.label + " saved.", r.stale.length ? "bad" : "ok");
        return load();
      }).catch(fail);
    }
    card.addEventListener("submit", function (e) { e.preventDefault(); send(false); });
    confirmB.addEventListener("click", function () { send(true); });
    return card;
  }

  byId("body-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/body", { scheme: byId("r-scheme").value, name: byId("b-name").value, status: "listed", source: byId("b-source").value, checkedOn: byId("b-checked").value, note: "" })
      .then(function () { byId("body-form").reset(); flash("Firm added.", "ok"); return load(); }).catch(fail);
  });
  byId("rule-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/hsrule", { scheme: byId("r-scheme").value, prefix: byId("h-prefix").value, outcome: byId("h-outcome").value, standards: byId("h-standards").value,
      pid: byId("h-pid").value, source: byId("h-source").value, checkedOn: byId("h-checked").value })
      .then(function (r) { byId("rule-form").reset(); flash("Rule saved for " + r.prefix + ".", "ok"); return load(); }).catch(fail);
  });

  load().then(function () { drawFileEmpty(); }).catch(fail);
})();

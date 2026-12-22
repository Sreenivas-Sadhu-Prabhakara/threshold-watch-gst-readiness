/* Threshold Watch — interface. All money arithmetic happens on the server in
   integer paise; this file only sends what was typed and shows what comes back. */
(function () {
  "use strict";

  var state = null;
  var $ = function (id) { return document.getElementById(id); };

  // ---------- small DOM helpers ----------
  function h(tag, attrs, children) {
    var el = document.createElement(tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (k) {
        var v = attrs[k];
        if (v === null || v === undefined || v === false) return;
        if (k === "text") el.textContent = v;
        else if (k === "class") el.className = v;
        else if (k.slice(0, 2) === "on") el.addEventListener(k.slice(2), v);
        else el.setAttribute(k, v === true ? "" : v);
      });
    }
    (children || []).forEach(function (c) {
      if (c === null || c === undefined) return;
      el.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    });
    return el;
  }
  function clear(el) { while (el.firstChild) el.removeChild(el.firstChild); return el; }

  var flashTimer = null;
  function flash(msg, level) {
    var f = $("flash");
    f.textContent = msg;
    f.setAttribute("data-level", level || "ok");
    f.hidden = false;
    clearTimeout(flashTimer);
    flashTimer = setTimeout(function () { f.hidden = true; }, level === "bad" ? 9000 : 4000);
  }

  function api(method, url, body, raw) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) {
      if (raw) { opts.body = body; opts.headers["Content-Type"] = "text/csv"; }
      else { opts.body = JSON.stringify(body); opts.headers["Content-Type"] = "application/json"; }
    }
    return fetch(url, opts).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (data) {
        if (!res.ok) throw new Error(data.error || ("request failed: " + res.status));
        return data;
      });
    });
  }
  function fail(err) { flash(err.message, "bad"); }

  // ---------- tabs ----------
  var tabs = document.querySelectorAll("[data-tab]");
  tabs.forEach(function (btn) {
    btn.addEventListener("click", function () { showTab(btn.getAttribute("data-tab")); });
  });
  function showTab(name) {
    tabs.forEach(function (b) { b.setAttribute("aria-pressed", String(b.getAttribute("data-tab") === name)); });
    ["stand", "log", "eway", "settings"].forEach(function (p) { $("panel-" + p).hidden = p !== name; });
  }

  // ---------- status words ----------
  var STATUS = {
    applies: { text: "applies now", cls: "bad" },
    crossed: { text: "crossed", cls: "bad" },
    near: { text: "near", cls: "warn" },
    watch: { text: "watch", cls: "warn" },
    clear: { text: "clear", cls: "ok" },
    settled: { text: "not relevant", cls: "" }
  };
  var LINE_NAMES = { registration: "Registration", composition: "Composition", einvoice: "E-invoice" };

  // ---------- where you stand ----------
  function loadReport() {
    var asOf = $("asof").value;
    return api("GET", "/api/report" + (asOf ? "?asOf=" + encodeURIComponent(asOf) : ""))
      .then(renderReport).catch(fail);
  }

  function renderReport(r) {
    $("fy-line").textContent = "Financial year " + r.fy + " (" + r.fyStart + " to " + r.fyEnd + "), day " +
      r.daysElapsed + " of " + r.daysInFY + ".";
    $("stand-empty").hidden = r.entries > 0 || r.years.length > 1;

    var sum = clear($("summary"));
    sum.appendChild(h("div", { class: "c" }, [
      h("div", { class: "l", text: "Turnover so far, " + r.fy }),
      h("div", { class: "n", text: r.ytd.text }),
      h("div", { class: "s", text: r.entries + " log entries up to " + r.asOf })
    ]));
    if (r.projection.available) {
      sum.appendChild(h("div", { class: "c" }, [
        h("div", { class: "l", text: "Projected for the year" }),
        h("div", { class: "n", text: r.projection.projectedFY.text }),
        h("div", { class: "s", text: "about " + r.projection.perMonth.text + " a month, from " + r.projection.basis })
      ]));
    } else {
      sum.appendChild(h("div", { class: "c" }, [
        h("div", { class: "l", text: "Projected for the year" }),
        h("div", { class: "n", text: "—" }),
        h("div", { class: "s", text: "No projection: " + r.projection.basis + "." })
      ]));
    }
    var worst = STATUS[r.worst] || STATUS.clear;
    sum.appendChild(h("div", { class: "c" }, [
      h("div", { class: "l", text: "Most urgent" }),
      h("div", { class: "n" }, [h("span", { class: "chip " + worst.cls, text: worst.text })])
    ]));

    var lines = clear($("lines"));
    r.lines.forEach(function (l) { lines.appendChild(renderLine(l, r)); });

    var mt = clear($("months-table").tBodies[0]);
    r.months.forEach(function (m) {
      var crossed = m.crossed.map(function (k) { return LINE_NAMES[k]; }).join(", ");
      mt.appendChild(h("tr", { class: m.future ? "future" : (crossed ? "hit" : null) }, [
        h("td", { text: m.label }),
        h("td", { class: "num" + (m.turnover.paise < 0 ? " neg" : ""), text: m.future ? "" : m.turnover.text }),
        h("td", { class: "num", text: m.future ? "" : m.cumulative.text }),
        h("td", { text: crossed })
      ]));
    });

    var yt = clear($("years-table").tBodies[0]);
    r.years.slice().reverse().forEach(function (y) {
      yt.appendChild(h("tr", null, [
        h("td", { text: y.fy }),
        h("td", { class: "num", text: y.total.text }),
        h("td", { text: y.source }),
        h("td", { text: y.above.map(function (k) { return LINE_NAMES[k]; }).join(", ") || "—" })
      ]));
    });
  }

  function renderLine(l, r) {
    var st = STATUS[l.status] || STATUS.clear;
    var children = [
      h("div", { class: "head" }, [
        h("h3", { text: l.title }),
        h("span", { class: "chip " + st.cls, text: st.text })
      ]),
      h("div", { class: "rule", text: l.rule })
    ];
    if (l.status !== "settled") {
      var watchAt = state ? state.profile.watchPercent * 10 : 750;
      var urgentAt = state ? state.profile.urgentPercent * 10 : 900;
      children.push(h("meter", {
        min: "0", max: "1000", low: String(watchAt), high: String(urgentAt), optimum: "0",
        value: String(Math.min(l.percentTenths, 1000)),
        "aria-label": l.title + ": " + (l.percentTenths / 10) + "% of " + l.limitShort
      }));
      children.push(h("div", { class: "figs" }, [
        h("span", null, ["Limit ", h("b", { text: l.limitShort })]),
        h("span", null, ["This year ", h("b", { text: l.turnover.text })]),
        h("span", null, ["Used ", h("b", { text: (l.percentTenths / 10).toFixed(1) + "%" })]),
        h("span", null, [l.headroom.paise >= 0 ? "Headroom " : "Over by ",
          h("b", { text: l.headroom.paise >= 0 ? l.headroom.text : l.headroom.text.replace("-", "") })])
      ]));
    }
    children.push(h("p", { class: "headline", text: l.headline }));
    if (l.notice) {
      children.push(h("p", { class: "headline", text: l.notice }));
      children.push(h("div", { class: "btnrow" }, [h("button", { type: "button", class: "btn ghost",
        text: "Change my limit to " + l.noticeLimit, onclick: function () { takeLimit(l); } })]));
    }
    if (l.deadline) {
      var over = l.deadline < r.asOf;
      children.push(h("p", { class: "deadline" + (over ? " over" : ""), text: (over ? "Passed: " : "By ") + l.deadline + " — " + l.deadlineWhat }));
    }
    if (l.actions.length) {
      children.push(h("ul", null, l.actions.map(function (a) { return h("li", { text: a }); })));
    }
    return h("article", { class: "tline " + st.cls }, children);
  }

  /* Changes the composition limit and nothing else in the saved settings. */
  function takeLimit(l) {
    var body = Object.assign({}, state.profile, { composition: l.noticeLimit, preset: l.noticePreset });
    api("PUT", "/api/profile", body).then(function (s) {
      state = s;
      renderSettings();
      flash("Composition limit changed to " + l.noticeLimit + ".");
      return loadReport();
    }).catch(fail);
  }

  // ---------- log ----------
  function renderLog() {
    var body = clear($("log-table").tBodies[0]);
    $("log-empty").hidden = state.entries.length > 0;
    state.entries.forEach(function (e) {
      body.appendChild(h("tr", null, [
        h("td", { text: e.date }),
        h("td", { class: "num" + (e.amount < 0 ? " neg" : ""), text: e.amountText }),
        h("td", { text: e.note }),
        h("td", { class: "acts" }, [
          h("button", { type: "button", class: "mini", text: "Edit", "aria-label": "Edit entry of " + e.date, onclick: function () { editEntry(e); } }),
          h("button", { type: "button", class: "mini danger", text: "Delete", "aria-label": "Delete entry of " + e.date, onclick: function () { deleteEntry(e); } })
        ])
      ]));
    });
  }

  function editEntry(e) {
    $("entry-id").value = String(e.id);
    $("entry-date").value = e.date;
    $("entry-amount").value = e.amountPlain;
    $("entry-note").value = e.note;
    $("entry-save").textContent = "Save change";
    $("entry-cancel").hidden = false;
    $("entry-amount").focus();
  }
  function resetEntryForm() {
    $("entry-id").value = "0";
    $("entry-amount").value = "";
    $("entry-note").value = "";
    $("entry-save").textContent = "Add to log";
    $("entry-cancel").hidden = true;
  }
  $("entry-cancel").addEventListener("click", resetEntryForm);

  function deleteEntry(e) {
    if (!window.confirm("Delete the entry of " + e.amountText + " on " + e.date + "?")) return;
    api("DELETE", "/api/entry?id=" + e.id).then(function () {
      flash("Entry deleted.");
      return refresh();
    }).catch(fail);
  }

  $("entry-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = {
      id: parseInt($("entry-id").value, 10) || 0,
      date: $("entry-date").value,
      amount: $("entry-amount").value,
      note: $("entry-note").value
    };
    api("PUT", "/api/entry", body).then(function (saved) {
      flash((body.id ? "Changed: " : "Logged: ") + saved.date + ".");
      resetEntryForm();
      $("entry-amount").focus();
      return refresh();
    }).catch(fail);
  });

  // ---------- e-way ----------
  function addConsignment(values) {
    values = values || {};
    var n = $("cons-rows").children.length + 1;
    var id = "c" + Date.now() + n;
    var row = h("div", { class: "rowline cons" }, [
      h("input", { type: "text", class: "c-label", placeholder: "Label, e.g. invoice 112", "aria-label": "Consignment label", value: values.label || "" }),
      h("input", { type: "text", class: "c-taxable", placeholder: "Taxable value ₹", "aria-label": "Taxable value in rupees", inputmode: "decimal", value: values.taxable || "" }),
      h("input", { type: "text", class: "c-tax", placeholder: "GST + cess ₹", "aria-label": "Tax in rupees", inputmode: "decimal", value: values.tax || "" }),
      h("input", { type: "text", class: "c-exempt", placeholder: "Exempt goods ₹", "aria-label": "Exempt goods value in rupees", inputmode: "decimal", value: values.exempt || "" }),
      h("label", { class: "inline", for: id }, [h("input", { type: "checkbox", class: "c-inter", id: id }), "Inter-State"]),
      h("button", { type: "button", text: "Remove", "aria-label": "Remove this consignment", onclick: function () { row.remove(); } })
    ]);
    $("cons-rows").appendChild(row);
  }
  $("cons-add").addEventListener("click", function () { addConsignment(); });

  $("cons-check").addEventListener("click", function () {
    var rows = Array.prototype.slice.call(document.querySelectorAll("#cons-rows .cons"));
    if (!rows.length) { flash("Add a consignment first.", "bad"); return; }
    var body = { consignments: rows.map(function (r) {
      return {
        label: r.querySelector(".c-label").value,
        taxable: r.querySelector(".c-taxable").value,
        tax: r.querySelector(".c-tax").value,
        exempt: r.querySelector(".c-exempt").value,
        interState: r.querySelector(".c-inter").checked
      };
    }) };
    api("POST", "/api/eway", body).then(function (out) {
      var box = clear($("eway-results"));
      box.appendChild(h("p", { class: "fyline", text: out.required + " of " + out.results.length + " consignment(s) need an e-way bill." }));
      var tb = h("tbody");
      out.results.forEach(function (res) {
        var chip = res.required ? h("span", { class: "chip bad", text: "e-way bill" }) :
          (res.near ? h("span", { class: "chip warn", text: "close" }) : h("span", { class: "chip ok", text: "not needed" }));
        tb.appendChild(h("tr", null, [
          h("td", { text: res.label }),
          h("td", { class: "num", text: res.value.text }),
          h("td", { class: "num", text: res.limit.text }),
          h("td", null, [chip]),
          h("td", { text: res.explanation })
        ]));
      });
      box.appendChild(h("div", { class: "tablewrap" }, [h("table", { class: "breakdown" }, [
        h("thead", null, [h("tr", null, [h("th", { text: "Consignment" }), h("th", { class: "num", text: "Value" }),
          h("th", { class: "num", text: "Limit" }), h("th", { text: "Verdict" }), h("th", { text: "Why" })])]),
        tb
      ])]));
    }).catch(fail);
  });

  // ---------- settings ----------
  function addYearRow(label, amount) {
    var row = h("div", { class: "rowline year" }, [
      h("input", { type: "text", class: "y-label", placeholder: "2024-25", "aria-label": "Financial year", value: label || "" }),
      h("input", { type: "text", class: "y-amount", placeholder: "Turnover ₹, e.g. 3.2cr", "aria-label": "Full-year turnover in rupees", inputmode: "decimal", value: amount || "" }),
      h("button", { type: "button", text: "Remove", "aria-label": "Remove this year", onclick: function () { row.remove(); } })
    ]);
    $("years-rows").appendChild(row);
  }
  $("year-add").addEventListener("click", function () { addYearRow(); });

  function renderSettings() {
    var p = state.profile;
    $("p-name").value = p.businessName;
    var sel = clear($("p-preset"));
    state.presets.forEach(function (pr) {
      sel.appendChild(h("option", { value: pr.key, text: pr.label, selected: pr.key === p.preset }));
    });
    showPresetNote();
    $("p-reg").value = p.registration;
    $("p-comp").value = p.composition;
    $("p-einv").value = p.einvoice;
    $("p-ewayx").value = p.ewayInterState;
    $("p-eway").value = p.ewayIntraState;
    $("p-registered").checked = p.registered;
    $("p-optcomp").checked = p.optedComposition;
    $("p-interstate").checked = p.interStateGoods;
    $("p-watch").value = p.watchPercent;
    $("p-urgent").value = p.urgentPercent;
    $("p-window").value = p.projectionDays;
    $("p-expect").value = p.expectedMonthly;
    clear($("years-rows"));
    Object.keys(p.yearTotals).sort().forEach(function (k) { addYearRow(k, p.yearTotals[k]); });
    $("data-file").textContent = state.dataFile;
    $("data-file-2").textContent = state.dataFile;
  }
  function showPresetNote() {
    var key = $("p-preset").value;
    var pr = state.presets.filter(function (x) { return x.key === key; })[0];
    $("preset-note").textContent = pr ? pr.note : "";
  }
  $("p-preset").addEventListener("change", showPresetNote);

  $("preset-apply").addEventListener("click", function () {
    api("POST", "/api/preset?key=" + encodeURIComponent($("p-preset").value)).then(function (s) {
      state = s;
      renderSettings();
      flash("Preset applied. Check the figures against current rules.");
      return loadReport();
    }).catch(fail);
  });

  $("profile-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var years = {};
    document.querySelectorAll("#years-rows .year").forEach(function (r) {
      var k = r.querySelector(".y-label").value.trim();
      if (k) years[k] = r.querySelector(".y-amount").value;
    });
    var body = {
      businessName: $("p-name").value,
      preset: $("p-preset").value,
      registration: $("p-reg").value,
      composition: $("p-comp").value,
      einvoice: $("p-einv").value,
      ewayInterState: $("p-ewayx").value,
      ewayIntraState: $("p-eway").value,
      registered: $("p-registered").checked,
      optedComposition: $("p-optcomp").checked,
      interStateGoods: $("p-interstate").checked,
      watchPercent: parseInt($("p-watch").value, 10) || 0,
      urgentPercent: parseInt($("p-urgent").value, 10) || 0,
      projectionDays: parseInt($("p-window").value, 10) || 0,
      expectedMonthly: $("p-expect").value,
      yearTotals: years
    };
    api("PUT", "/api/profile", body).then(function (s) {
      state = s;
      renderSettings();
      flash("Settings saved.");
      return loadReport();
    }).catch(fail);
  });

  $("import-go").addEventListener("click", function () {
    var file = $("import-file").files[0];
    if (!file) { flash("Choose a CSV file first.", "bad"); return; }
    var mode = $("import-mode").value;
    if (mode === "replace" && !window.confirm("Replace the whole log with this file?")) return;
    file.text().then(function (text) {
      return api("POST", "/api/log.csv?mode=" + mode, text, true);
    }).then(function (out) {
      var msg = "Imported " + out.added + " of " + out.read + " rows; the log now has " + out.entries + " entries.";
      if (out.warnings.length) msg += " Skipped: " + out.warnings.join("; ");
      flash(msg, out.warnings.length ? "bad" : "ok");
      $("import-file").value = "";
      return refresh();
    }).catch(fail);
  });

  // ---------- load ----------
  function refresh() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      renderLog();
      return loadReport();
    });
  }

  $("asof").addEventListener("change", loadReport);

  api("GET", "/api/state").then(function (s) {
    state = s;
    $("asof").value = s.today;
    $("entry-date").value = s.today;
    renderSettings();
    renderLog();
    addConsignment();
    return loadReport();
  }).catch(fail);
})();

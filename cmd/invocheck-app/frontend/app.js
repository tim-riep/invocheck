// The frontend of invocheck-app. It keeps the list of open invoices, shows
// the report of the selected one and calls the Go side through the
// bindings of Wails (window.go.main.App) for everything else.
'use strict';

const T = {
  de: {
    open: 'Öffnen …', 'open-file': 'Datei öffnen …', save: 'Speichern …', print: 'Drucken …',
    'drop-title': 'Rechnung hierher ziehen', 'drop-or': 'oder',
    'drop-hint': 'E-Rechnung als XML: UBL 2.1 Invoice oder CreditNote oder UN/CEFACT CII D16B, oder als PDF mit eingebettetem XML (ZUGFeRD, Factur-X). Auch mehrere Dateien.',
    checking: 'Prüfe …', valid: 'gültig', invalid: 'ungültig', reject: 'Ablehnung empfohlen', unchecked: 'nicht geprüft', error: 'nicht lesbar',
    close: 'Schließen', 'close-file': 'Rechnung schließen', dismiss: 'Ausblenden',
    saved: (p) => `Bericht gespeichert: ${p}`,
    unexpected: (e) => `Etwas ist schiefgegangen (${e}). Versuchen Sie es erneut oder starten Sie die App neu.`,
    invoices: 'Rechnungen',
    licenses: 'Lizenzen',
    'licenses-intro': 'invocheck steht unter der Apache License 2.0. Es enthält Prüfregeln und Codelisten anderer Herausgeber und Go-Bibliotheken anderer Autoren, jeweils unter ihrer Lizenz.',
    'licenses-failed': 'Die Lizenzen konnten nicht geladen werden. Sie stehen auch in THIRD_PARTY_NOTICES.md im Download.',
    'kind-program': 'Programm', 'kind-rules': 'Prüfregeln', 'kind-code list': 'Codelisten', 'kind-library': 'Bibliothek',
    'used-in': 'Enthalten in', source: 'Quelle', 'license-text': 'Lizenztext', 'see source': 'siehe Quelle',
  },
  en: {
    open: 'Open …', 'open-file': 'Open file …', save: 'Save …', print: 'Print …',
    'drop-title': 'Drop an invoice here', 'drop-or': 'or',
    'drop-hint': 'E-invoice as XML: UBL 2.1 Invoice or CreditNote, or UN/CEFACT CII D16B, or as a PDF with embedded XML (ZUGFeRD, Factur-X). Several files are fine.',
    checking: 'Checking …', valid: 'valid', invalid: 'invalid', reject: 'rejection recommended', unchecked: 'not checked', error: 'not readable',
    close: 'Close', 'close-file': 'Close invoice', dismiss: 'Dismiss',
    saved: (p) => `Report saved: ${p}`,
    unexpected: (e) => `Something went wrong (${e}). Try again or restart the app.`,
    invoices: 'Invoices',
    licenses: 'Licences',
    'licenses-intro': 'invocheck is licensed under the Apache License 2.0. It contains rules and code lists of other publishers and Go libraries of other authors, each under its own licence.',
    'licenses-failed': 'The licences could not be loaded. They are also in THIRD_PARTY_NOTICES.md of the download.',
    'kind-program': 'program', 'kind-rules': 'rules', 'kind-code list': 'code lists', 'kind-library': 'library',
    'used-in': 'Used in', source: 'Source', 'license-text': 'Licence text', 'see source': 'see source',
  },
};

const $ = (id) => document.getElementById(id);
const backend = () => window.go.main.App;

const state = {
  lang: 'de',
  files: [], // {path, name, result}
  current: -1,
  queue: Promise.resolve(),
};

function t(key, ...args) {
  const v = T[state.lang][key];
  return typeof v === 'function' ? v(...args) : v;
}

// ----- Texts -----

function applyTexts() {
  document.documentElement.lang = state.lang;
  for (const el of document.querySelectorAll('[data-t]')) el.textContent = t(el.dataset.t);
  for (const el of document.querySelectorAll('[data-t-title]')) el.title = t(el.dataset.tTitle);
  $('tabs').setAttribute('aria-label', t('invoices'));
  for (const b of $('lang').querySelectorAll('button')) b.setAttribute('aria-pressed', String(b.dataset.lang === state.lang));
}

// ----- Messages -----

let toastTimer;
function notify(text, kind = 'error') {
  $('toast-text').textContent = text;
  $('toast').className = 'ui toast ' + kind;
  $('toast').hidden = false;
  clearTimeout(toastTimer);
  if (kind === 'info') toastTimer = setTimeout(() => ($('toast').hidden = true), 5000);
}

function failed(e) {
  // Errors of the Go side are complete sentences already.
  notify(typeof e === 'string' ? e : t('unexpected', e && e.message ? e.message : e));
}

// ----- Files -----

// open adds the files and checks them one after the other. The last one is
// shown.
function open(paths) {
  for (const path of paths || []) {
    let i = state.files.findIndex((f) => f.path === path);
    if (i < 0) {
      state.files.push({ path, name: path.split(/[\\/]/).pop(), result: null });
      i = state.files.length - 1;
    } else {
      state.files[i].result = null; // check again, the file may have changed
    }
    const file = state.files[i];
    state.queue = state.queue.then(() => check(file)).then(() => select(state.files.indexOf(file)));
  }
  render();
}

async function check(file) {
  $('busy').hidden = false;
  try {
    file.result = await backend().Check(file.path);
  } catch (e) {
    file.result = { error: t('unexpected', e), language: state.lang };
  } finally {
    $('busy').hidden = true;
  }
}

async function select(i) {
  if (i < 0 || i >= state.files.length) return;
  state.current = i;
  const file = state.files[i];
  if (!file.result || file.result.language !== state.lang) {
    render();
    await check(file);
  }
  render();
  window.scrollTo(0, 0);
}

function closeFile(i) {
  if (i < 0 || i >= state.files.length) return;
  state.files.splice(i, 1);
  if (state.current >= state.files.length) state.current = state.files.length - 1;
  else if (i < state.current) state.current--;
  render();
  window.scrollTo(0, 0);
}

function current() {
  return state.files[state.current];
}

// ----- Rendering -----

function stateOf(r) {
  if (!r) return ['checking', t('checking')];
  if (r.error) return ['error', t('error')];
  if (!r.checked) return ['error', t('unchecked')];
  if (r.verdict === 'reject') return ['reject', t('reject')];
  if (r.valid) return ['valid', r.warnings ? `${t('valid')} (${r.warnings} ⚠)` : t('valid')];
  return ['invalid', `${t('invalid')} (${r.fatal})`];
}

function render() {
  const has = state.files.length > 0;
  $('bar').hidden = !has;
  $('empty').hidden = has;

  const tabs = $('tabs');
  tabs.replaceChildren();
  state.files.forEach((f, i) => {
    const tab = document.createElement('div');
    tab.className = 'tab';
    tab.setAttribute('aria-current', String(i === state.current));
    tab.title = f.path;
    tab.tabIndex = 0;
    const [cls, label] = stateOf(f.result);
    const name = document.createElement('span');
    name.className = 'tab-name';
    name.textContent = f.name;
    const st = document.createElement('span');
    st.className = 'tab-state ' + cls;
    st.textContent = label;
    const x = document.createElement('button');
    x.type = 'button';
    x.className = 'tab-close';
    x.textContent = '×';
    x.title = t('close-file');
    x.addEventListener('click', (e) => { e.stopPropagation(); closeFile(i); });
    tab.append(name, st, x);
    tab.addEventListener('click', () => select(i));
    tab.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') select(i); });
    tabs.append(tab);
  });

  const file = current();
  const r = file && file.result;
  $('save').disabled = $('print').disabled = !(r && r.html);
  showReport(r && r.html ? r.html : '');
  if (r && r.error && r.language === state.lang && !file.notified) {
    file.notified = true;
    notify(r.error);
  }
}

let shownHTML = null;
function showReport(html) {
  if (html === shownHTML) return;
  shownHTML = html;
  const report = $('report');
  if (!html) {
    $('report-style').textContent = '';
    report.replaceChildren();
    document.body.classList.remove('has-report');
    document.title = 'invocheck';
    return;
  }
  $('tip').hidden = true;
  const doc = new DOMParser().parseFromString(html, 'text/html');
  $('report-style').textContent = [...doc.querySelectorAll('style')].map((s) => s.textContent).join('\n');
  report.replaceChildren(...[...doc.body.childNodes].map((n) => document.importNode(n, true)));
  document.body.classList.add('has-report');
  document.title = doc.title ? `${doc.title} – invocheck` : 'invocheck';
}

// ----- Licences -----

// licenses.json is written by tools/licenses: one entry per licensed part.
let licenses = null;

async function showLicenses() {
  try {
    if (!licenses) licenses = await (await fetch('licenses.json')).json();
  } catch (e) {
    notify(t('licenses-failed'));
    return;
  }
  const list = $('licenses-list');
  list.replaceChildren();
  for (const l of licenses) {
    const d = document.createElement('details');
    const s = document.createElement('summary');
    const name = document.createElement('span');
    name.className = 'lic-name';
    name.textContent = l.version ? `${l.name} ${l.version}` : l.name;
    const meta = document.createElement('span');
    meta.className = 'lic-meta';
    meta.textContent = `${t('kind-' + l.kind) || l.kind} · ${t(l.license) || l.license}`;
    s.append(name, meta);
    d.append(s);
    const facts = document.createElement('p');
    facts.className = 'lic-facts';
    facts.append(`${t('used-in')}: ${l.usedIn}`);
    if (l.source) {
      const a = document.createElement('a');
      a.href = l.source;
      a.textContent = l.source;
      facts.append(document.createElement('br'), `${t('source')}: `, a);
    }
    d.append(facts);
    if (l.note) {
      const p = document.createElement('p');
      p.className = 'lic-note';
      p.textContent = l.note;
      d.append(p);
    }
    if (l.text) {
      const pre = document.createElement('pre');
      pre.textContent = l.text;
      pre.setAttribute('aria-label', t('license-text'));
      d.append(pre);
    }
    if (l.notice) {
      const pre = document.createElement('pre');
      pre.textContent = l.notice;
      pre.setAttribute('aria-label', 'NOTICE');
      d.append(pre);
    }
    list.append(d);
  }
  $('tip').hidden = true;
  $('licenses').hidden = false;
  document.body.classList.add('modal');
  $('licenses-close').focus();
}

function hideLicenses() {
  $('licenses').hidden = true;
  document.body.classList.remove('modal');
}

// ----- Actions -----

async function choose() {
  try {
    open(await backend().Choose());
  } catch (e) {
    failed(e);
  }
}

async function save() {
  const file = current();
  if (!file || !file.result || !file.result.html) return;
  try {
    const out = await backend().Save(file.path);
    if (out) notify(t('saved', out), 'info');
  } catch (e) {
    failed(e);
  }
}

function print() {
  if (!$('print').disabled) backend().Print();
}

async function setLanguage(lang) {
  if (lang === state.lang) return;
  state.lang = lang;
  applyTexts();
  if (!$('licenses').hidden) showLicenses();
  try {
    await backend().SetLanguage(lang);
  } catch (e) {
    failed(e);
  }
  for (const f of state.files) f.notified = false;
  if (current()) select(state.current);
  else render();
}

// ----- Wiring -----

function wire() {
  $('open').addEventListener('click', choose);
  $('open-empty').addEventListener('click', choose);
  $('save').addEventListener('click', save);
  $('print').addEventListener('click', print);
  $('toast-close').addEventListener('click', () => ($('toast').hidden = true));
  $('show-licenses').addEventListener('click', showLicenses);
  $('show-licenses-empty').addEventListener('click', showLicenses);
  $('licenses-close').addEventListener('click', hideLicenses);
  $('licenses').addEventListener('click', (e) => {
    if (e.target === $('licenses')) hideLicenses();
    const a = e.target.closest('a[href]');
    if (a) {
      e.preventDefault();
      window.runtime.BrowserOpenURL(a.href);
    }
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !$('licenses').hidden) hideLicenses();
  });
  for (const b of $('lang').querySelectorAll('button')) b.addEventListener('click', () => setLanguage(b.dataset.lang));

  // The web view shows no tooltips of title attributes: the app shows them.
  // The title moves to data-tip while the pointer is on the element, so that
  // a browser that does show it does not show it twice.
  const tip = $('tip');
  let tipped = null;
  const hideTip = () => {
    if (tipped) {
      tipped.title = tipped.dataset.tip;
      delete tipped.dataset.tip;
      tipped = null;
    }
    tip.hidden = true;
  };
  $('report').addEventListener('mouseover', (e) => {
    const el = e.target.closest('[title]');
    if (!el || el === tipped || !$('report').contains(el)) return;
    hideTip();
    if (!el.title) return;
    tipped = el;
    el.dataset.tip = el.title;
    el.removeAttribute('title');
    tip.textContent = el.dataset.tip;
    tip.hidden = false;
    const r = el.getBoundingClientRect();
    const w = tip.offsetWidth, h = tip.offsetHeight;
    const left = Math.min(Math.max(8, r.left), window.innerWidth - w - 8);
    const top = r.bottom + 6 + h < window.innerHeight ? r.bottom + 6 : r.top - h - 6;
    tip.style.left = left + 'px';
    tip.style.top = top + 'px';
  });
  $('report').addEventListener('mouseout', (e) => {
    if (tipped && !tipped.contains(e.relatedTarget)) hideTip();
  });
  window.addEventListener('scroll', hideTip, { passive: true });

  // Links of the report: anchors stay in the page, web addresses open in the
  // browser instead of replacing the app.
  $('report').addEventListener('click', (e) => {
    const a = e.target.closest('a[href]');
    if (!a) return;
    const href = a.getAttribute('href');
    if (/^https?:/i.test(href)) {
      e.preventDefault();
      window.runtime.BrowserOpenURL(href);
    } else if (!href.startsWith('#')) {
      e.preventDefault();
    }
  });

  // Dropped files arrive from the Go side with their paths.
  window.runtime.EventsOn('files', (paths) => open(paths));
  let depth = 0;
  document.addEventListener('dragenter', () => { depth++; document.body.classList.add('dragging'); });
  document.addEventListener('dragleave', () => { if (--depth <= 0) { depth = 0; document.body.classList.remove('dragging'); } });
  document.addEventListener('drop', () => { depth = 0; document.body.classList.remove('dragging'); });
  document.addEventListener('dragover', (e) => e.preventDefault());

  window.runtime.EventsOn('menu', (what) => {
    switch (what) {
      case 'open': choose(); break;
      case 'save': save(); break;
      case 'print': print(); break;
      case 'close': closeFile(state.current); break;
      case 'de': case 'en': setLanguage(what); break;
      case 'licenses': showLicenses(); break;
    }
  });
}

async function start() {
  wire();
  try {
    const s = await backend().Settings();
    state.lang = s.language === 'en' ? 'en' : 'de';
    applyTexts();
    render();
    if (s.problem) notify(s.problem);
  } catch (e) {
    applyTexts();
    render();
    failed(e);
  }
}

applyTexts();
// The bindings of Wails are there once the page has loaded.
window.addEventListener('load', start);

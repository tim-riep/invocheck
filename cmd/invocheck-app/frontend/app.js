// The frontend of invocheck-app. It keeps the list of open invoices, shows
// the report of the selected one and calls the Go side through the
// bindings of Wails (window.go.main.App) for everything else.
'use strict';

const T = {
  de: {
    open: 'Öffnen …', 'open-file': 'Datei öffnen …', save: 'Speichern …', print: 'Drucken …', settings: 'Einstellungen',
    'drop-title': 'Rechnung hierher ziehen', 'drop-or': 'oder',
    'drop-hint': 'E-Rechnung als XML: UBL 2.1 Invoice oder CreditNote, UN/CEFACT CII D16B oder BillingDocument. Auch mehrere Dateien.',
    checking: 'Prüfe …', valid: 'gültig', invalid: 'ungültig', unchecked: 'nicht geprüft', error: 'nicht lesbar',
    close: 'Schließen', 'close-file': 'Rechnung schließen', dismiss: 'Ausblenden',
    language: 'Sprache', cen: 'CEN-Validierungsartefakte (optional)',
    'cen-explain': 'Zusätzlich zur Prüfung gegen EN 16931 können die Schematron-Artefakte des CEN (EN16931-UBL-validation.xslt, EN16931-CII-validation.xslt, Lizenz EUPL) laufen. Sie gehören nicht zu invocheck. Wählen Sie den Ordner, der sie enthält, oder das Wurzelverzeichnis des Repositorys eInvoicing-EN16931.',
    'cen-none': 'Kein Ordner gewählt, geprüft wird ohne CEN-Artefakte.',
    'cen-choose': 'Ordner wählen …', 'cen-clear': 'Entfernen',
    'cen-found': (ubl, cii) => `UBL: ${ubl ? 'gefunden' : 'nicht gefunden'} · CII: ${cii ? 'gefunden' : 'nicht gefunden'}`,
    saved: (p) => `Bericht gespeichert: ${p}`,
    'cen-set': 'Die CEN-Artefakte werden ab jetzt bei jeder Prüfung ausgeführt.',
    'cen-removed': 'Geprüft wird ab jetzt ohne CEN-Artefakte.',
    unexpected: (e) => `Etwas ist schiefgegangen (${e}). Versuchen Sie es erneut oder starten Sie die App neu.`,
    invoices: 'Rechnungen',
  },
  en: {
    open: 'Open …', 'open-file': 'Open file …', save: 'Save …', print: 'Print …', settings: 'Settings',
    'drop-title': 'Drop an invoice here', 'drop-or': 'or',
    'drop-hint': 'E-invoice as XML: UBL 2.1 Invoice or CreditNote, UN/CEFACT CII D16B or BillingDocument. Several files are fine.',
    checking: 'Checking …', valid: 'valid', invalid: 'invalid', unchecked: 'not checked', error: 'not readable',
    close: 'Close', 'close-file': 'Close invoice', dismiss: 'Dismiss',
    language: 'Language', cen: 'CEN validation artefacts (optional)',
    'cen-explain': 'Besides the check against EN 16931, the Schematron artefacts of CEN (EN16931-UBL-validation.xslt, EN16931-CII-validation.xslt, licensed under the EUPL) can run. They are not part of invocheck. Choose the folder that holds them, or the root of the repository eInvoicing-EN16931.',
    'cen-none': 'No folder chosen, invoices are checked without the CEN artefacts.',
    'cen-choose': 'Choose folder …', 'cen-clear': 'Remove',
    'cen-found': (ubl, cii) => `UBL: ${ubl ? 'found' : 'not found'} · CII: ${cii ? 'found' : 'not found'}`,
    saved: (p) => `Report saved: ${p}`,
    'cen-set': 'The CEN artefacts now run with every check.',
    'cen-removed': 'Invoices are now checked without the CEN artefacts.',
    unexpected: (e) => `Something went wrong (${e}). Try again or restart the app.`,
    invoices: 'Invoices',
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
  const doc = new DOMParser().parseFromString(html, 'text/html');
  $('report-style').textContent = [...doc.querySelectorAll('style')].map((s) => s.textContent).join('\n');
  report.replaceChildren(...[...doc.body.childNodes].map((n) => document.importNode(n, true)));
  document.body.classList.add('has-report');
  document.title = doc.title ? `${doc.title} – invocheck` : 'invocheck';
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
  try {
    await backend().SetLanguage(lang);
  } catch (e) {
    failed(e);
  }
  for (const f of state.files) f.notified = false;
  if (current()) select(state.current);
  else render();
  if ($('settings-dialog').open) fillSettings(await backend().Settings());
}

// ----- Settings -----

function fillSettings(s) {
  for (const r of document.querySelectorAll('input[name=language]')) r.checked = r.value === state.lang;
  $('cen-path').textContent = s.cenArtefacts || t('cen-none');
  $('cen-path').classList.toggle('none', !s.cenArtefacts);
  $('cen-status').textContent = s.cenArtefacts ? t('cen-found', s.cenUBL, s.cenCII) : '';
  $('cen-clear').disabled = !s.cenArtefacts;
  $('cen-problem').hidden = !s.problem;
  $('cen-problem').textContent = s.problem || '';
}

async function openSettings() {
  fillSettings(await backend().Settings());
  if (!$('settings-dialog').open) $('settings-dialog').showModal();
}

async function changeCEN(action) {
  const before = (await backend().Settings()).cenArtefacts;
  try {
    const s = await action();
    fillSettings(s);
    if (s.cenArtefacts !== before) {
      notify(t(s.cenArtefacts ? 'cen-set' : 'cen-removed'), 'info');
      // The reports change with the CEN artefacts.
      for (const f of state.files) f.result = null;
      if (current()) select(state.current);
    }
  } catch (e) {
    $('cen-problem').hidden = false;
    $('cen-problem').textContent = typeof e === 'string' ? e : String(e);
  }
}

// ----- Wiring -----

function wire() {
  $('open').addEventListener('click', choose);
  $('open-empty').addEventListener('click', choose);
  $('save').addEventListener('click', save);
  $('print').addEventListener('click', print);
  $('settings').addEventListener('click', openSettings);
  $('toast-close').addEventListener('click', () => ($('toast').hidden = true));
  for (const b of $('lang').querySelectorAll('button')) b.addEventListener('click', () => setLanguage(b.dataset.lang));
  for (const r of document.querySelectorAll('input[name=language]')) r.addEventListener('change', () => setLanguage(r.value));
  $('cen-choose').addEventListener('click', () => changeCEN(() => backend().ChooseCEN()));
  $('cen-clear').addEventListener('click', () => changeCEN(() => backend().ClearCEN()));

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
      case 'settings': openSettings(); break;
      case 'de': case 'en': setLanguage(what); break;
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

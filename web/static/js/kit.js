// Parts of this file follow Seerr (MIT), https://github.com/seerr-team/seerr: the modal, alert, badge, avatar,
// confirm button and password input behave like src/components/Common/{Modal,Alert,Badge,ConfirmButton,SensitiveInput}.
// Re-written in plain JavaScript, not copied. See THIRD_PARTY_LICENSES/seerr/NOTICE.md.
// Small DOM helpers and widgets shared by the Users pages: element builder, modal, alert, badge,
// avatar, confirm button, password input. No framework and no build step; everything is built with
// textContent / DOM nodes, never innerHTML, so user-supplied names and emails cannot inject markup.
(function () {
  'use strict';

  var PROP = { value: 1, checked: 1, disabled: 1, selected: 1, indeterminate: 1, readOnly: 1, hidden: 1 };

  function add(el, c) {
    if (c == null || c === false) return;
    if (Array.isArray(c)) { c.forEach(function (x) { add(el, x); }); return; }
    el.appendChild(c.nodeType ? c : document.createTextNode(String(c)));
  }

  // h('div', {class: 'x', onclick: fn}, child, child...)
  function h(tag, props) {
    var el = document.createElement(tag), p = props || {};
    Object.keys(p).forEach(function (k) {
      var v = p[k];
      if (v == null || (v === false && !PROP[k])) return;
      if (k === 'class') el.className = v;
      else if (k === 'text') el.textContent = v;
      else if (k.slice(0, 2) === 'on') el.addEventListener(k.slice(2), v);
      else if (PROP[k]) el[k] = v;
      else el.setAttribute(k, v === true ? '' : v);
    });
    for (var i = 2; i < arguments.length; i++) add(el, arguments[i]);
    return el;
  }

  function icon(name, cls) { return UI.icon(name, cls); }

  function badge(kind, text) { return h('span', { class: 'k-badge ' + (kind || 'default'), text: text }); }

  function alert(kind, content) {
    var ic = kind === 'error' ? 'warn' : kind === 'warning' ? 'warn' : 'info';
    return h('div', { class: 'k-alert ' + kind }, icon(ic, 'k-alert-i'), h('div', { class: 'k-alert-b' }, content));
  }

  // The first letter on a coloured disc. Avatars from the media server are shown when there is one.
  function avatar(user, size) {
    var s = size || 40, name = (user && (user.displayName || user.email)) || '?';
    var wrap = h('span', { class: 'k-avatar', style: 'width:' + s + 'px;height:' + s + 'px;font-size:' + Math.round(s * 0.45) + 'px' }, name.charAt(0).toUpperCase());
    var src = user && user.avatar;
    if (src && /^(https:\/\/|\/)/.test(src)) {
      var img = h('img', { src: src, alt: '', referrerpolicy: 'no-referrer' });
      img.addEventListener('load', function () { wrap.textContent = ''; wrap.appendChild(img); });
    }
    return wrap;
  }

  // A modal. Returns {el, close, busy(on, text), disable(on), body}. onOk may return a promise;
  // the dialog stays open unless the handler calls close() itself.
  function modal(o) {
    var okBtn = h('button', { class: 'k-btn ' + (o.okClass || 'primary'), type: 'button', text: o.okText || 'Ok', disabled: !!o.okDisabled });
    var cancelBtn = h('button', { class: 'k-btn', type: 'button', text: o.cancelText || 'Cancel' });
    var body = h('div', { class: 'k-modal-body' }, o.body);
    // As in Seerr, the confirm button comes first in the page (so it is first in the tab order and for a screen reader) and the
    // footer is laid out in reverse, so on screen Cancel is on the left and the confirm button on the right.
    var foot = h('div', { class: 'k-modal-foot' }, o.hideOk ? null : okBtn, o.hideCancel ? null : cancelBtn);
    var card = h('div', { class: 'k-modal', role: 'dialog', 'aria-modal': 'true', 'aria-label': o.title || '' },
      h('h3', { class: 'k-modal-title', text: o.title || '' }),
      o.subTitle ? h('p', { class: 'k-modal-sub', text: o.subTitle }) : null, body, foot);
    var overlay = h('div', { class: 'k-overlay' }, card);
    var m = { el: overlay, body: body, okBtn: okBtn, cancelBtn: cancelBtn };
    function onKey(e) { if (e.key === 'Escape') close(); }
    function close() {
      document.removeEventListener('keydown', onKey);
      if (overlay.parentNode) overlay.parentNode.removeChild(overlay);
      if (o.onClose) o.onClose();
    }
    m.close = close;
    m.busy = function (on, text) { okBtn.disabled = on; cancelBtn.disabled = on; if (text) okBtn.textContent = on ? text.busy : text.idle; };
    m.disable = function (on) { okBtn.disabled = !!on; };
    m.setBody = function (node) { body.textContent = ''; add(body, node); };
    cancelBtn.addEventListener('click', function () { if (o.onCancel) o.onCancel(); close(); });
    m.onOk = o.onOk;
    okBtn.addEventListener("click", function () { if (m.onOk) m.onOk(m); else close(); });
    overlay.addEventListener('mousedown', function (e) { if (e.target === overlay && !o.noBackdropClose) close(); });
    document.addEventListener('keydown', onKey);
    document.body.appendChild(overlay);
    var first = body.querySelector('input,select,textarea');
    if (first) first.focus(); else okBtn.focus();
    return m;
  }

  // A red button that asks "Are you sure?" on the first click and acts on the second.
  function confirmButton(o) {
    var b = h('button', { class: 'k-btn danger', type: 'button' });
    var armed = false;
    function paint() { b.textContent = ''; if (armed) b.textContent = o.confirmText || 'Are you sure?'; else { if (o.icon) b.appendChild(icon(o.icon)); b.appendChild(document.createTextNode(o.text || 'Delete')); } }
    function reset() { armed = false; paint(); }
    b.addEventListener('click', function (e) {
      e.stopPropagation();
      if (!armed) { armed = true; paint(); setTimeout(function () { document.addEventListener('click', reset, { once: true }); }, 0); return; }
      armed = false; paint(); o.onConfirm();
    });
    paint();
    return b;
  }

  // A password box with a show/hide button.
  function secret(o) {
    var input = h('input', { type: 'password', class: 'k-input', autocomplete: o.autocomplete || 'new-password', name: o.name || '', id: o.id || '', disabled: !!o.disabled });
    var eye = h('button', { class: 'k-eye', type: 'button', 'aria-label': 'Show or hide' }, icon('eyeoff'));
    eye.addEventListener('click', function () {
      var show = input.type === 'password';
      input.type = show ? 'text' : 'password';
      eye.textContent = ''; eye.appendChild(icon(show ? 'eye' : 'eyeoff'));
    });
    return { el: h('div', { class: 'k-input-group' }, input, eye), input: input };
  }

  // A form row: label on the left (with optional tip), control on the right, error under the control.
  function row(label, control, o) {
    o = o || {};
    var err = h('div', { class: 'k-error', hidden: true });
    var lab = h('label', { class: 'k-label', for: o.for || '' }, label, o.required ? h('span', { class: 'k-req', text: ' *' }) : null,
      o.tip ? h('span', { class: 'k-tip' }, o.tip) : null);
    var r = h('div', { class: 'k-row' }, lab, h('div', { class: 'k-control' }, control, err));
    r.setError = function (msg) { err.hidden = !msg; err.textContent = msg || ''; };
    r.label = lab;
    return r;
  }

  function spinner() { return UI.spinner(); }

  function when(iso) { return new Date(iso).toLocaleDateString(undefined, { year: 'numeric', month: 'long', day: 'numeric' }); }

  function debounce(fn, ms) { var t; return function () { var a = arguments, c = this; clearTimeout(t); t = setTimeout(function () { fn.apply(c, a); }, ms); }; }

  // Plex users are shown as "Plex User", etc. Type numbers are Seerr's: 1 Plex, 2 Local, 3 Jellyfin, 4 Emby.
  function typeBadge(u) {
    var t = u.userType;
    if (t === 1) return badge('warning', 'Plex User');
    if (t === 3) return badge('default', 'Jellyfin User');
    if (t === 4) return badge('success', 'Emby User');
    return badge('default', 'Local User');
  }
  function roleName(u) { return u.id === 1 ? 'Owner' : (u.permissions & 2) ? 'Admin' : 'User'; }

  // The tab title is "<page> - <Application Title>", as in Seerr; it follows the setting (Settings > General).
  var tabPage = "";
  function appName() { return (window.App && window.App.pub && window.App.pub.applicationTitle) || "Castrarium"; }
  function setTitle(page) {
    if (page !== undefined) tabPage = Array.isArray(page) ? page.filter(Boolean).join(" - ") : page;
    document.title = tabPage ? tabPage + " - " + appName() : appName();
  }

  window.K = { appName: appName, setTitle: setTitle, h: h, icon: icon, badge: badge, alert: alert, avatar: avatar, modal: modal, confirmButton: confirmButton,
    secret: secret, row: row, spinner: spinner, when: when, debounce: debounce, typeBadge: typeBadge, roleName: roleName };
})();

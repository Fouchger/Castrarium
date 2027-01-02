// UIFormat: the display settings of Settings > UI (issue #452) applied in the browser: dates, times, relative dates, the week,
// runtimes and the theme. load() runs once at start; every page formats through here so one setting changes them all.
// English names for now; the language picker and translations are #117.
(function () {
  'use strict';
  var DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
  var MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  var DEFAULTS = { firstDayOfWeek: 1, weekColumnHeader: 'ddd MM/dd', shortDateFormat: 'd MMM yyyy', longDateFormat: 'dddd, d MMMM yyyy', timeFormat: '24h', timeZone: '',
    showRelativeDates: true, theme: 'auto', headerColor: 'full', colorImpairedMode: false, language: 'en', runtimeFormat: 'hm', movieInfoLanguage: 'en' };
  var S = {}, k;
  for (k in DEFAULTS) S[k] = DEFAULTS[k];

  function pad(n) { return (n < 10 ? '0' : '') + n; }
  // A calendar day with its weekday: y, m (1-12), d, wd (0 = Sunday). A date-only text is a calendar day (no zone moves it).
  function dayOf(v) {
    var m = typeof v === 'string' && /^(\d{4})-(\d\d)-(\d\d)$/.exec(v);
    if (m) return { y: +m[1], m: +m[2], d: +m[3], wd: new Date(Date.UTC(+m[1], +m[2] - 1, +m[3])).getUTCDay() };
    return parts(v).day;
  }
  function parts(v) {
    var dt = v instanceof Date ? v : new Date(v), o = { year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', hourCycle: 'h23', weekday: 'short' };
    if (S.timeZone) o.timeZone = S.timeZone;
    var p = {}, wd = { Sun: 0, Mon: 1, Tue: 2, Wed: 3, Thu: 4, Fri: 5, Sat: 6 };
    try { new Intl.DateTimeFormat('en-US', o).formatToParts(dt).forEach(function (x) { p[x.type] = x.value; }); }
    catch (e) { delete o.timeZone; new Intl.DateTimeFormat('en-US', o).formatToParts(dt).forEach(function (x) { p[x.type] = x.value; }); }
    return { day: { y: +p.year, m: +p.month, d: +p.day, wd: wd[p.weekday] }, h: +p.hour % 24, mi: +p.minute };
  }
  function tokens(fmt, x) {
    return fmt.replace(/yyyy|MMMM|MMM|MM|M|dddd|ddd|dd|d/g, function (t) {
      switch (t) {
        case 'yyyy': return String(x.y);
        case 'MMMM': return MONTHS[x.m - 1];
        case 'MMM': return MONTHS[x.m - 1].slice(0, 3);
        case 'MM': return pad(x.m);
        case 'M': return String(x.m);
        case 'dddd': return DAYS[x.wd];
        case 'ddd': return DAYS[x.wd].slice(0, 3);
        case 'dd': return pad(x.d);
        default: return String(x.d);
      }
    });
  }
  function daysBetween(a, b) { return Math.round((Date.UTC(a.y, a.m - 1, a.d) - Date.UTC(b.y, b.m - 1, b.d)) / 86400000); }
  function relative(x) {
    if (!S.showRelativeDates) return '';
    var n = daysBetween(x, parts(new Date()).day);
    return n === 0 ? 'Today' : n === -1 ? 'Yesterday' : n === 1 ? 'Tomorrow' : '';
  }

  var F = {
    settings: function () { return S; },
    // date(v, 'short' | 'long'): v is a YYYY-MM-DD text, a Date or an ISO instant. Empty gives ''.
    date: function (v, kind) {
      if (!v) return '';
      var x = dayOf(v); if (!x || !x.y) return '';
      return relative(x) || tokens(kind === 'long' ? S.longDateFormat : S.shortDateFormat, x);
    },
    // time(v): 17:00 or 5:00pm, in the chosen zone. Only instants have a time.
    time: function (v) {
      if (!v) return '';
      var p = parts(v);
      if (S.timeFormat === '12h') return (p.h % 12 || 12) + (p.mi ? ':' + pad(p.mi) : ':00') + (p.h < 12 ? 'am' : 'pm');
      return pad(p.h) + ':' + pad(p.mi);
    },
    dateTime: function (v) { return v ? F.date(v, 'short') + ' ' + F.time(v) : ''; },
    weekHeader: function (v) { return tokens(S.weekColumnHeader, dayOf(v)); },
    // weekStart(v): the first day of the week that holds v, as YYYY-MM-DD.
    weekStart: function (v) {
      var x = dayOf(v), back = (x.wd - S.firstDayOfWeek + 7) % 7, t = new Date(Date.UTC(x.y, x.m - 1, x.d - back));
      return t.getUTCFullYear() + '-' + pad(t.getUTCMonth() + 1) + '-' + pad(t.getUTCDate());
    },
    runtime: function (min) {
      if (!min) return '';
      if (S.runtimeFormat === 'minutes') return min + ' minutes';
      return min < 60 ? min + 'm' : Math.floor(min / 60) + 'h ' + (min % 60) + 'm';
    },
    tokens: tokens, DAYS: DAYS, MONTHS: MONTHS, DEFAULTS: DEFAULTS,
    apply: function (s) {
      for (var key in s) S[key] = s[key];
      var r = document.documentElement, dark = S.theme === 'dark' || (S.theme === 'auto' && window.matchMedia && matchMedia('(prefers-color-scheme: dark)').matches);
      // the saved light/dark toggle of this browser wins until the setting is changed
      if (S.theme === 'auto') { try { localStorage.removeItem('castrarium.theme'); } catch (e) { /* private mode */ } }
      else { try { localStorage.setItem('castrarium.theme', S.theme); } catch (e) { /* private mode */ } }
      if (dark) r.dataset.theme = 'dark'; else delete r.dataset.theme;
      r.dataset.header = S.headerColor; r.dataset.colorImpaired = S.colorImpairedMode ? '1' : '0';
      r.lang = S.language || 'en';
    },
    load: function () {
      return window.CastrariumAPI.call('GET', '/settings/ui').then(function (r) { if (r.ok && r.data && r.data.settings) F.apply(r.data.settings); });
    }
  };
  window.UIFormat = F;
})();

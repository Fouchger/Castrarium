import { SettingsContext } from '@app/context/SettingsContext';
import { useContext, useEffect } from 'react';

// Applies the Theme/colorImpairedMode settings (ported from Prowlarr's own
// UI settings tab, see issue #75 — no Seerr/Jellyseerr upstream equivalent)
// to <html> as CSS classes Tailwind's `dark:` variant and our own
// `.color-impaired` rules key off. 'auto' follows the OS/browser's
// prefers-color-scheme and keeps listening for it to change.
//
// NOTE: only the base page chrome (see globals.css) has light-mode styling
// so far. Most components still use hardcoded dark Tailwind classes with no
// `dark:`/light counterpart, so switching to "Light" will look inconsistent
// until each component gets its own light-mode pass (tracked as follow-up
// issues, one per section, rather than attempted wholesale here).
const ThemeEffect = () => {
  const { currentSettings } = useContext(SettingsContext);

  useEffect(() => {
    const root = document.documentElement;
    root.classList.toggle('color-impaired', currentSettings.colorImpairedMode);

    // Remembered for the script in _document, which applies it before paint.
    // Skipped until the real settings have loaded.
    if (currentSettings.theme) {
      try {
        localStorage.setItem('theme', currentSettings.theme);
      } catch {
        // Private browsing: the theme is just applied after load.
      }
    }

    const applyScheme = (dark: boolean) => {
      root.classList.toggle('dark', dark);
    };

    if (currentSettings.theme === 'auto') {
      const media = window.matchMedia('(prefers-color-scheme: dark)');
      applyScheme(media.matches);
      const listener = (e: MediaQueryListEvent) => applyScheme(e.matches);
      media.addEventListener('change', listener);
      return () => media.removeEventListener('change', listener);
    }

    applyScheme(currentSettings.theme !== 'light');
  }, [currentSettings.theme, currentSettings.colorImpairedMode]);

  return null;
};

export default ThemeEffect;
